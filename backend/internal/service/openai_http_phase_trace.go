package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptrace"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"go.uber.org/zap"
)

// Opt-in, expiring, metadata-only diagnostic. All three values are required;
// an invalid/missing value leaves the exact original request and body untouched.
// WroteRequest is the local transport's write completion, NOT proof that a
// proxy's origin has received the body. Keep that distinction in analysis.
func beginOpenAIHTTPPhaseTrace(req *http.Request, account *Account) (*http.Request, *openAIHTTPPhaseTrace) {
	if req == nil || account == nil {
		return req, nil
	}
	userID, _ := req.Context().Value(ctxkey.UserID).(int64)
	selectedUser, err := strconv.ParseInt(os.Getenv("SUB2API_HTTP_PHASE_USER_ID"), 10, 64)
	if err != nil || userID <= 0 || selectedUser != userID {
		return req, nil
	}
	selectedAccount, err := strconv.ParseInt(os.Getenv("SUB2API_HTTP_PHASE_ACCOUNT_ID"), 10, 64)
	if err != nil || selectedAccount <= 0 || selectedAccount != account.ID {
		return req, nil
	}
	until, err := time.Parse(time.RFC3339, os.Getenv("SUB2API_HTTP_PHASE_UNTIL"))
	if err != nil || !time.Now().Before(until) {
		return req, nil
	}
	t := &openAIHTTPPhaseTrace{start: time.Now(), ctx: req.Context(), userID: userID, accountID: account.ID, requestBytes: req.ContentLength}
	if req.URL != nil {
		t.host = req.URL.Hostname()
	}
	traced := req.WithContext(httptrace.WithClientTrace(req.Context(), t.hooks()))
	t.emit("begin")
	return traced, t
}

type openAIHTTPPhaseTrace struct {
	mu                                                                          sync.Mutex
	ctx                                                                         context.Context
	start, gotConn, wroteHeaders, wroteRequest, firstByte, headersAt, firstBody time.Time
	getConnCount, writeCount, infoCount                                         int
	reused, writeFailed, transportFailed                                        bool
	status                                                                      int
	protocol, host                                                              string
	userID, accountID, requestBytes, responseBytes                              int64
}

func (t *openAIHTTPPhaseTrace) hooks() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		GetConn: func(string) { t.mu.Lock(); t.getConnCount++; t.mu.Unlock() },
		GotConn: func(info httptrace.GotConnInfo) {
			t.mu.Lock()
			t.gotConn = time.Now()
			t.reused = info.Reused
			t.mu.Unlock()
		},
		WroteHeaders: func() { t.mu.Lock(); t.wroteHeaders = time.Now(); t.mu.Unlock() },
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			t.mu.Lock()
			t.wroteRequest = time.Now()
			t.writeCount++
			t.writeFailed = t.writeFailed || info.Err != nil
			t.mu.Unlock()
		},
		GotFirstResponseByte: func() {
			t.mu.Lock()
			if t.firstByte.IsZero() {
				t.firstByte = time.Now()
			}
			t.mu.Unlock()
		},
		Got100Continue: func() { t.mu.Lock(); t.infoCount++; t.mu.Unlock() },
	}
}

type openAIHTTPPhaseSnapshot struct {
	ElapsedMS             int64  `json:"elapsed_ms"`
	ConnectionReadyMS     int64  `json:"connection_ready_ms"`
	WroteHeadersMS        int64  `json:"wrote_headers_ms"`
	WroteRequestMS        int64  `json:"wrote_request_ms"`
	FirstResponseByteMS   int64  `json:"first_response_byte_ms"`
	ResponseHeadersMS     int64  `json:"response_headers_ms"`
	FirstBodyByteMS       int64  `json:"first_body_byte_ms"`
	UploadMS              int64  `json:"upload_ms"`
	AfterWriteFirstByteMS int64  `json:"after_write_first_byte_ms"`
	AfterWriteHeadersMS   int64  `json:"after_write_headers_ms"`
	GetConnCount          int    `json:"get_conn_count"`
	WriteCount            int    `json:"write_count"`
	ContinueCount         int    `json:"continue_count"`
	ConnectionReused      bool   `json:"connection_reused"`
	WriteFailed           bool   `json:"write_failed"`
	TransportFailed       bool   `json:"transport_failed"`
	SingleAttemptComplete bool   `json:"single_attempt_write_complete"`
	Status                int    `json:"upstream_status"`
	Protocol              string `json:"protocol"`
	ResponseBytes         int64  `json:"response_bytes"`
}

func phaseDelta(start, end time.Time) int64 {
	if start.IsZero() || end.IsZero() || end.Before(start) {
		return -1
	}
	return end.Sub(start).Milliseconds()
}

func (t *openAIHTTPPhaseTrace) snapshot() openAIHTTPPhaseSnapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	valid := t.getConnCount == 1 && t.writeCount == 1 && !t.writeFailed
	s := openAIHTTPPhaseSnapshot{
		ElapsedMS: time.Since(t.start).Milliseconds(), ConnectionReadyMS: phaseDelta(t.start, t.gotConn),
		WroteHeadersMS: phaseDelta(t.start, t.wroteHeaders), WroteRequestMS: phaseDelta(t.start, t.wroteRequest),
		FirstResponseByteMS: phaseDelta(t.start, t.firstByte), ResponseHeadersMS: phaseDelta(t.start, t.headersAt),
		FirstBodyByteMS: phaseDelta(t.start, t.firstBody), UploadMS: -1, AfterWriteFirstByteMS: -1, AfterWriteHeadersMS: -1,
		GetConnCount: t.getConnCount, WriteCount: t.writeCount, ContinueCount: t.infoCount, ConnectionReused: t.reused,
		WriteFailed: t.writeFailed, TransportFailed: t.transportFailed, SingleAttemptComplete: valid,
		Status: t.status, Protocol: t.protocol, ResponseBytes: t.responseBytes,
	}
	if valid {
		s.UploadMS = phaseDelta(t.wroteHeaders, t.wroteRequest)
		s.AfterWriteFirstByteMS = phaseDelta(t.wroteRequest, t.firstByte)
		s.AfterWriteHeadersMS = phaseDelta(t.wroteRequest, t.headersAt)
	}
	return s
}

func (t *openAIHTTPPhaseTrace) emit(phase string) {
	requestID, _ := t.ctx.Value(ctxkey.RequestID).(string)
	clientID, _ := t.ctx.Value(ctxkey.ClientRequestID).(string)
	logger.FromContext(t.ctx).Info("openai.upstream_phase_timing", zap.String("phase", phase),
		zap.String("request_id", requestID), zap.String("client_request_id", clientID),
		zap.Int64("user_id", t.userID), zap.Int64("account_id", t.accountID),
		zap.String("upstream_host", t.host), zap.Int64("request_body_bytes", t.requestBytes),
		zap.Any("timing", t.snapshot()))
}

func (t *openAIHTTPPhaseTrace) headers(resp *http.Response, err error) {
	t.mu.Lock()
	t.transportFailed = err != nil
	if resp != nil {
		t.headersAt = time.Now()
		t.status, t.protocol = resp.StatusCode, resp.Proto
	}
	t.mu.Unlock()
	t.emit("headers")
}

type openAIHTTPPhaseBody struct {
	io.ReadCloser
	timing *openAIHTTPPhaseTrace
	once   sync.Once
}

func (b *openAIHTTPPhaseBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.timing.mu.Lock()
		if b.timing.firstBody.IsZero() {
			b.timing.firstBody = time.Now()
		}
		b.timing.responseBytes += int64(n)
		b.timing.mu.Unlock()
	}
	return n, err
}

func (b *openAIHTTPPhaseBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(func() { b.timing.emit("body_closed") })
	return err
}
