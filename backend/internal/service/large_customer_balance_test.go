package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type balanceTestTransport func(*http.Request) (*http.Response, error)

func (f balanceTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestLargeCustomerSignedWebhook(t *testing.T) {
	s := NewLargeCustomerBalanceService(nil)
	s.client.Transport = balanceTestTransport(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		m := hmac.New(sha256.New, []byte("fixture"))
		_, _ = m.Write(b)
		if r.Header.Get("X-Sub2API-Signature") != "sha256="+hex.EncodeToString(m.Sum(nil)) || r.Header.Get("X-Sub2API-Event-ID") != "17" || !strings.Contains(string(b), "large_customer.balance_low") {
			t.Fatal("bad delivery")
		}
		rr := httptest.NewRecorder()
		rr.WriteHeader(204)
		return rr.Result(), nil
	})
	if v := s.deliver(context.Background(), &LargeCustomerBalanceEvent{ID: 17, WebhookURL: "https://example.org/test", WebhookSecret: "fixture", Balance: 8, Threshold: 10}); v != "" {
		t.Fatal(v)
	}
	for _, u := range []string{"http://example.com", "https://localhost:80@127.0.0.1", "https://[::1]/", "https://10.1.1.1", "https://100.64.0.1", "https://169.254.169.254", "https://[64:ff9b::7f00:1]"} {
		if validateLargeCustomerWebhookURL(u) == nil {
			t.Errorf("accepted %s", u)
		}
	}
}
