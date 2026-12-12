package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
)

type LargeCustomerBalanceRule struct {
	ID                 int64   `json:"id"`
	UserID             int64   `json:"user_id"`
	Email              string  `json:"email"`
	Balance            float64 `json:"balance"`
	Threshold          float64 `json:"threshold"`
	Enabled            bool    `json:"enabled"`
	SSEEnabled         bool    `json:"sse_enabled"`
	WebhookURL         string  `json:"webhook_url"`
	WebhookSecret      string  `json:"webhook_secret,omitempty"` // write-only; repositories redact on reads
	HasWebhookSecret   bool    `json:"has_webhook_secret"`
	ClearWebhookSecret bool    `json:"clear_webhook_secret,omitempty"`
	Low                bool    `json:"low"`
}

type LargeCustomerBalanceEvent struct {
	ID            int64      `json:"id"`
	RuleID        *int64     `json:"rule_id"`
	UserID        int64      `json:"user_id"`
	Email         string     `json:"email"`
	Balance       float64    `json:"balance"`
	Threshold     float64    `json:"threshold"`
	IsTest        bool       `json:"is_test"`
	SSEEnabled    bool       `json:"-"`
	WebhookURL    string     `json:"-"`
	WebhookSecret string     `json:"-"`
	Attempts      int        `json:"attempts"`
	DeliveredAt   *time.Time `json:"delivered_at"`
	LastError     string     `json:"last_error"`
	CreatedAt     time.Time  `json:"created_at"`
}

type LargeCustomerBalanceRepository interface {
	List(context.Context) ([]LargeCustomerBalanceRule, error)
	Save(context.Context, LargeCustomerBalanceRule) (int64, error)
	Delete(context.Context, int64) error
	Evaluate(context.Context) error
	Test(context.Context, int64) error
	Events(context.Context, int64, bool) ([]LargeCustomerBalanceEvent, error)
	ClaimWebhook(context.Context) (*LargeCustomerBalanceEvent, error)
	FinishWebhook(context.Context, int64, int, string) error
	TokenHash(context.Context) (string, error)
	SetTokenHash(context.Context, string) error
}

type LargeCustomerBalanceService struct {
	repo   LargeCustomerBalanceRepository
	client *http.Client
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

func NewLargeCustomerBalanceService(repo LargeCustomerBalanceRepository) *LargeCustomerBalanceService {
	transport := &http.Transport{Proxy: nil, DialContext: largeCustomerWebhookDial, TLSHandshakeTimeout: 5 * time.Second, MaxIdleConns: 4, IdleConnTimeout: 30 * time.Second}
	return &LargeCustomerBalanceService{repo: repo, client: &http.Client{Timeout: 8 * time.Second, Transport: transport, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return fmt.Errorf("webhook redirects are disabled") }}}
}

func (s *LargeCustomerBalanceService) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.done = make(chan struct{})
	go func() {
		defer close(s.done)
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			s.tick(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
func (s *LargeCustomerBalanceService) Stop() {
	s.once.Do(func() {
		if s.cancel != nil {
			s.cancel()
			<-s.done
		}
		s.client.CloseIdleConnections()
	})
}
func (s *LargeCustomerBalanceService) tick(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	if err := s.repo.Evaluate(ctx); err != nil {
		slog.Error("large customer balance evaluation failed", "error", err)
		return
	}
	for i := 0; i < 4 && ctx.Err() == nil; i++ {
		event, err := s.repo.ClaimWebhook(ctx)
		if err != nil {
			slog.Error("balance webhook claim failed", "error", err)
			return
		}
		if event == nil {
			return
		}
		result := s.deliver(ctx, event)
		if err := s.repo.FinishWebhook(ctx, event.ID, event.Attempts, result); err != nil {
			slog.Error("balance webhook result failed", "event_id", event.ID, "error", err)
		}
	}
}

// Validation messages use the same field label as the admin form.
const balanceWebhookLabel = "Webhook"

func ValidateLargeCustomerBalanceRule(r LargeCustomerBalanceRule) error {
	if r.UserID <= 0 || r.Threshold < 0 || math.IsNaN(r.Threshold) || math.IsInf(r.Threshold, 0) || r.Threshold > 1e11 {
		return fmt.Errorf("用户和余额阈值无效")
	}
	if !r.SSEEnabled && r.WebhookURL == "" {
		return fmt.Errorf("请至少启用 SSE 或 webhook")
	}
	if len(r.WebhookSecret) > 512 {
		return fmt.Errorf("%s 密钥过长", balanceWebhookLabel)
	}
	if r.WebhookURL != "" {
		if err := validateLargeCustomerWebhookURL(r.WebhookURL); err != nil {
			return err
		}
	}
	return nil
}
func validateLargeCustomerWebhookURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 {
		return fmt.Errorf("%s URL 无效", balanceWebhookLabel)
	}
	if u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("%s 必须使用不含用户名、密码或片段的 HTTPS URL", balanceWebhookLabel)
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && !largeCustomerPublicIP(ip) {
		return fmt.Errorf("%s 目标必须为公网地址", balanceWebhookLabel)
	}
	return nil
}

var balanceReservedRanges = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
}

func largeCustomerPublicIP(ip net.IP) bool {
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || (a.Is6() && !netip.MustParsePrefix("2000::/3").Contains(a)) {
		return false
	}
	for _, p := range balanceReservedRanges {
		if p.Contains(a) {
			return false
		}
	}
	return true
}
func largeCustomerWebhookDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("webhook DNS lookup failed")
	}
	for _, a := range ips {
		if !largeCustomerPublicIP(a.IP) {
			return nil, fmt.Errorf("webhook private destination rejected")
		}
	}
	for _, a := range ips {
		conn, e := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, net.JoinHostPort(a.IP.String(), port))
		if e == nil {
			return conn, nil
		}
	}
	return nil, fmt.Errorf("webhook connection failed")
}
func (s *LargeCustomerBalanceService) deliver(ctx context.Context, e *LargeCustomerBalanceEvent) string {
	if err := validateLargeCustomerWebhookURL(e.WebhookURL); err != nil {
		return "invalid webhook destination"
	}
	// Delivery metadata is deliberately omitted: every retry has an identical signed body.
	payload := struct {
		ID        int64     `json:"id"`
		Type      string    `json:"type"`
		UserID    int64     `json:"user_id"`
		Email     string    `json:"email"`
		Balance   float64   `json:"balance"`
		Threshold float64   `json:"threshold"`
		IsTest    bool      `json:"is_test"`
		CreatedAt time.Time `json:"created_at"`
	}{e.ID, "large_customer.balance_low", e.UserID, e.Email, e.Balance, e.Threshold, e.IsTest, e.CreatedAt}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.WebhookURL, strings.NewReader(string(body)))
	if err != nil {
		return "webhook request creation failed"
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Sub2API-Event-ID", fmt.Sprint(e.ID))
	if e.WebhookSecret != "" {
		m := hmac.New(sha256.New, []byte(e.WebhookSecret))
		_, _ = m.Write(body)
		req.Header.Set("X-Sub2API-Signature", "sha256="+hex.EncodeToString(m.Sum(nil)))
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return "webhook transport failed"
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Sprintf("webhook HTTP %d", resp.StatusCode)
	}
	return ""
}
func (s *LargeCustomerBalanceService) List(ctx context.Context) ([]LargeCustomerBalanceRule, error) {
	return s.repo.List(ctx)
}
func (s *LargeCustomerBalanceService) Save(ctx context.Context, r LargeCustomerBalanceRule) (int64, error) {
	if err := ValidateLargeCustomerBalanceRule(r); err != nil {
		return 0, err
	}
	return s.repo.Save(ctx, r)
}
func (s *LargeCustomerBalanceService) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}
func (s *LargeCustomerBalanceService) Test(ctx context.Context, id int64) error {
	return s.repo.Test(ctx, id)
}
func (s *LargeCustomerBalanceService) Events(ctx context.Context, after int64, sse bool) ([]LargeCustomerBalanceEvent, error) {
	return s.repo.Events(ctx, after, sse)
}
func (s *LargeCustomerBalanceService) RotateClientToken(ctx context.Context) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	h := sha256.Sum256([]byte(token))
	return token, s.repo.SetTokenHash(ctx, hex.EncodeToString(h[:]))
}
func (s *LargeCustomerBalanceService) Authenticate(ctx context.Context, token string) bool {
	if len(token) != 64 {
		return false
	}
	stored, err := s.repo.TokenHash(ctx)
	if err != nil || len(stored) != 64 {
		return false
	}
	h := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare([]byte(stored), []byte(hex.EncodeToString(h[:]))) == 1
}
