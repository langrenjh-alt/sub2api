package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func phaseTraceTestEnv(t *testing.T) {
	t.Helper()
	t.Setenv("SUB2API_HTTP_PHASE_USER_ID", "966")
	t.Setenv("SUB2API_HTTP_PHASE_ACCOUNT_ID", "3362")
	t.Setenv("SUB2API_HTTP_PHASE_UNTIL", time.Now().Add(time.Hour).Format(time.RFC3339))
}

func TestOpenAIHTTPPhaseSelection(t *testing.T) {
	for _, tc := range []struct{ name, user, account, until string }{
		{"disabled", "", "3362", time.Now().Add(time.Hour).Format(time.RFC3339)},
		{"other_user", "123", "3362", time.Now().Add(time.Hour).Format(time.RFC3339)},
		{"other_account", "966", "1", time.Now().Add(time.Hour).Format(time.RFC3339)},
		{"expired", "966", "3362", time.Now().Add(-time.Hour).Format(time.RFC3339)},
		{"invalid_expiry", "966", "3362", "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SUB2API_HTTP_PHASE_USER_ID", tc.user)
			t.Setenv("SUB2API_HTTP_PHASE_ACCOUNT_ID", tc.account)
			t.Setenv("SUB2API_HTTP_PHASE_UNTIL", tc.until)
			req := httptest.NewRequest("POST", "https://example.test/v1/responses", strings.NewReader("unchanged"))
			req = req.WithContext(context.WithValue(req.Context(), ctxkey.UserID, int64(966)))
			got, trace := beginOpenAIHTTPPhaseTrace(req, &Account{ID: 3362})
			require.Same(t, req, got)
			require.Nil(t, trace)
		})
	}
}

type phaseSlowReader struct {
	io.Reader
	once sync.Once
}

func (r *phaseSlowReader) Read(p []byte) (int, error) {
	r.once.Do(func() { time.Sleep(120 * time.Millisecond) })
	return r.Reader.Read(p)
}

type phaseTestUpstream struct{ client *http.Client }

func (u *phaseTestUpstream) Do(r *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return u.client.Do(r)
}
func (u *phaseTestUpstream) DoWithTLS(r *http.Request, p string, id int64, c int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(r, p, id, c)
}

func TestOpenAIHTTPPhaseRealTransport(t *testing.T) {
	for _, h2 := range []bool{false, true} {
		t.Run(map[bool]string{false: "HTTP1", true: "HTTP2"}[h2], func(t *testing.T) {
			phaseTraceTestEnv(t)
			payload := bytes.Repeat([]byte("PRIVATE_TEST_BODY_"), 65536)
			received := make(chan []byte, 1)
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil {
					return
				}
				received <- body
				time.Sleep(180 * time.Millisecond)
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(http.StatusOK)
				if err := http.NewResponseController(w).Flush(); err != nil {
					t.Errorf("flush test response headers: %v", err)
					return
				}
				time.Sleep(60 * time.Millisecond)
				_, _ = io.WriteString(w, "data: test\n\n")
			}))
			srv.EnableHTTP2 = h2
			srv.StartTLS()
			defer srv.Close()
			core, logs := observer.New(zap.InfoLevel)
			ctx := logger.IntoContext(context.Background(), zap.New(core))
			ctx = context.WithValue(ctx, ctxkey.UserID, int64(966))
			ctx = context.WithValue(ctx, ctxkey.RequestID, "trace-test")
			var priorHook atomic.Int32
			ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteRequest: func(httptrace.WroteRequestInfo) { priorHook.Add(1) }})
			req, err := http.NewRequestWithContext(ctx, "POST", srv.URL+"/v1/responses?secret=PRIVATE_QUERY", &phaseSlowReader{Reader: bytes.NewReader(payload)})
			require.NoError(t, err)
			req.ContentLength = int64(len(payload))
			req.Header.Set("Authorization", "Bearer PRIVATE_TOKEN")
			s := &OpenAIGatewayService{httpUpstream: &phaseTestUpstream{client: srv.Client()}}
			resp, err := s.doOpenAIUpstream(req, "", &Account{ID: 3362, Concurrency: 1})
			require.NoError(t, err)
			require.Equal(t, 200, resp.StatusCode)
			b, ok := resp.Body.(*openAIHTTPPhaseBody)
			require.True(t, ok)
			data, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			require.Equal(t, "data: test\n\n", string(data))
			require.NoError(t, resp.Body.Close())
			require.Equal(t, payload, <-received)
			require.Equal(t, int32(1), priorHook.Load())
			snap := b.timing.snapshot()
			require.True(t, snap.SingleAttemptComplete)
			require.GreaterOrEqual(t, snap.UploadMS, int64(100))
			require.GreaterOrEqual(t, snap.AfterWriteHeadersMS, int64(160))
			require.GreaterOrEqual(t, snap.FirstBodyByteMS-snap.ResponseHeadersMS, int64(40))
			entries := logs.All()
			require.GreaterOrEqual(t, len(entries), 3)
			for i, phase := range []string{"begin", "headers", "body_closed"} {
				require.Equal(t, phase, entries[i].ContextMap()["phase"])
			}
			for _, e := range entries {
				raw, _ := json.Marshal(e.ContextMap())
				require.NotContains(t, string(raw), "PRIVATE_")
			}
			if h2 {
				require.Equal(t, "HTTP/2.0", snap.Protocol)
			} else {
				require.Equal(t, "HTTP/1.1", snap.Protocol)
			}
			t.Logf("protocol=%s bytes=%d upload_ms=%d after_write_headers_ms=%d response_unchanged=true prior_hook=1", snap.Protocol, len(payload), snap.UploadMS, snap.AfterWriteHeadersMS)
		})
	}
}

func TestOpenAIHTTPPhaseIncompleteAndRetry(t *testing.T) {
	timing := &openAIHTTPPhaseTrace{start: time.Now(), ctx: context.Background()}
	h := timing.hooks()
	h.GetConn("")
	h.GotConn(httptrace.GotConnInfo{Reused: true})
	h.WroteHeaders()
	h.GotFirstResponseByte()
	s := timing.snapshot()
	require.False(t, s.SingleAttemptComplete)
	require.Equal(t, int64(-1), s.UploadMS)
	h.WroteRequest(httptrace.WroteRequestInfo{})
	// Use distinct timestamps: consecutive Windows time.Now calls may be equal.
	timing.firstByte = timing.start.Add(time.Second)
	timing.wroteRequest = timing.start.Add(2 * time.Second)
	s = timing.snapshot()
	require.True(t, s.SingleAttemptComplete)
	require.Equal(t, int64(-1), s.AfterWriteFirstByteMS)
	h.GetConn("")
	h.WroteHeaders()
	h.WroteRequest(httptrace.WroteRequestInfo{Err: errors.New("write failed")})
	s = timing.snapshot()
	require.False(t, s.SingleAttemptComplete)
	require.True(t, s.WriteFailed)
	require.Equal(t, int64(-1), s.UploadMS)
}

type phaseStartupCache struct {
	ConcurrencyCache
	cleanupPrefix string
}

func (c *phaseStartupCache) CleanupStaleProcessSlots(_ context.Context, prefix string) error {
	c.cleanupPrefix = prefix
	return nil
}

func TestOpenAIHTTPPhaseRollingStartupPreservesOtherSlots(t *testing.T) {
	cache := &phaseStartupCache{}
	t.Setenv("SUB2API_ROLLING_OVERLAP", "1")
	ProvideConcurrencyService(cache, nil, nil)
	require.Empty(t, cache.cleanupPrefix)
	t.Setenv("SUB2API_ROLLING_OVERLAP", "")
	ProvideConcurrencyService(cache, nil, nil)
	require.Equal(t, RequestIDPrefix(), cache.cleanupPrefix)
}

func TestOpenAIHTTPPhaseConcurrentHooks(t *testing.T) {
	timing := &openAIHTTPPhaseTrace{start: time.Now(), ctx: context.Background()}
	h := timing.hooks()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.GetConn("")
			h.GotConn(httptrace.GotConnInfo{})
			h.WroteHeaders()
			h.WroteRequest(httptrace.WroteRequestInfo{})
			h.GotFirstResponseByte()
			_ = timing.snapshot()
		}()
	}
	wg.Wait()
	require.Equal(t, 20, timing.snapshot().WriteCount)
	require.False(t, timing.snapshot().SingleAttemptComplete)
}
