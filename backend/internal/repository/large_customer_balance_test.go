package repository

import (
	"context"
	"database/sql"
	"github.com/Wei-Shaw/sub2api/internal/service"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"os"
	"sync"
	"testing"
)

// Uses an explicitly disposable database with an empty users table.
func TestLargeCustomerBalancePostgres(t *testing.T) {
	dsn := os.Getenv("BALANCE_ALERT_FIXTURE_DSN")
	if dsn == "" {
		t.Skip("disposable local database required")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	c := context.Background()
	var dbname string
	require.NoError(t, db.QueryRow("SELECT current_database()").Scan(&dbname))
	require.Equal(t, "balance_alert_fixture", dbname)
	_, err = db.Exec("CREATE TABLE users(id bigint primary key,email text,balance numeric,deleted_at timestamptz);INSERT INTO users VALUES(1,'fixture@example.invalid',10,NULL)")
	require.NoError(t, err)
	m, err := os.ReadFile("../../migrations/254_large_customer_balance_alerts.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(m))
	require.NoError(t, err)
	r := NewLargeCustomerBalanceRepository(db)
	v := service.LargeCustomerBalanceRule{UserID: 1, Enabled: true, SSEEnabled: true, Threshold: 10, WebhookURL: "https://example.org", WebhookSecret: "test"}
	id, err := r.Save(c, v)
	require.NoError(t, err)
	require.NoError(t, r.Evaluate(c))
	es, err := r.Events(c, 0, true)
	require.NoError(t, err)
	require.Empty(t, es)
	_, err = db.Exec("UPDATE users SET balance=9")
	require.NoError(t, err)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- r.Evaluate(c) }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
	es, err = r.Events(c, 0, true)
	require.NoError(t, err)
	require.Len(t, es, 1)
	require.Equal(t, 9.0, es[0].Balance)
	first := es[0].ID
	w, err := r.ClaimWebhook(c)
	require.NoError(t, err)
	require.NotNil(t, w)
	require.Equal(t, "test", w.WebhookSecret)
	w2, err := r.ClaimWebhook(c)
	require.NoError(t, err)
	require.Nil(t, w2)
	require.NoError(t, r.FinishWebhook(c, w.ID, w.Attempts, ""))
	w2, err = r.ClaimWebhook(c)
	require.NoError(t, err)
	require.Nil(t, w2)
	for _, bal := range []string{"8", "10", "7"} {
		_, err = db.Exec("UPDATE users SET balance=" + bal)
		require.NoError(t, err)
		require.NoError(t, r.Evaluate(c))
	}
	es, err = r.Events(c, first, true)
	require.NoError(t, err)
	require.Len(t, es, 1)
	require.NoError(t, r.Test(c, id))
	v.ID = id
	v.Enabled = false
	_, err = r.Save(c, v)
	require.NoError(t, err)
	require.Error(t, r.Test(c, id))
	rules, err := r.List(c)
	require.NoError(t, err)
	require.Empty(t, rules[0].WebhookSecret)
	require.True(t, rules[0].HasWebhookSecret)
	s := service.NewLargeCustomerBalanceService(r)
	token, err := s.RotateClientToken(c)
	require.NoError(t, err)
	require.True(t, s.Authenticate(c, token))
	_, err = s.RotateClientToken(c)
	require.NoError(t, err)
	require.False(t, s.Authenticate(c, token))
	require.NoError(t, r.Delete(c, id))
	t.Log("equal=silent; concurrent crossing=1; webhook claimed once; recovery rearmed; replay=1; secret redacted; token rotation revoked")
}
