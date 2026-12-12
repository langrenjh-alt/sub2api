package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type largeCustomerBalanceRepository struct{ db *sql.DB }

func NewLargeCustomerBalanceRepository(db *sql.DB) service.LargeCustomerBalanceRepository {
	return &largeCustomerBalanceRepository{db}
}

func (r *largeCustomerBalanceRepository) List(ctx context.Context) ([]service.LargeCustomerBalanceRule, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT r.id,r.user_id,u.email,u.balance,r.threshold,r.enabled,r.sse_enabled,r.webhook_url,(r.webhook_secret<>''),r.low FROM large_customer_balance_rules r JOIN users u ON u.id=r.user_id WHERE u.deleted_at IS NULL ORDER BY r.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.LargeCustomerBalanceRule, 0)
	for rows.Next() {
		var v service.LargeCustomerBalanceRule
		if err := rows.Scan(&v.ID, &v.UserID, &v.Email, &v.Balance, &v.Threshold, &v.Enabled, &v.SSEEnabled, &v.WebhookURL, &v.HasWebhookSecret, &v.Low); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (r *largeCustomerBalanceRepository) Save(ctx context.Context, v service.LargeCustomerBalanceRule) (int64, error) {
	var id int64
	if v.ID == 0 {
		err := r.db.QueryRowContext(ctx, `INSERT INTO large_customer_balance_rules(user_id,threshold,enabled,sse_enabled,webhook_url,webhook_secret) SELECT id,$2,$3,$4,$5,$6 FROM users WHERE id=$1 AND deleted_at IS NULL RETURNING id`, v.UserID, v.Threshold, v.Enabled, v.SSEEnabled, v.WebhookURL, v.WebhookSecret).Scan(&id)
		return id, err
	}
	err := r.db.QueryRowContext(ctx, `UPDATE large_customer_balance_rules r SET threshold=$3,enabled=$4,sse_enabled=$5,webhook_url=$6,webhook_secret=CASE WHEN $8 THEN '' WHEN $7<>'' THEN $7 ELSE webhook_secret END,low=CASE WHEN threshold<>$3 OR (NOT enabled AND $4) THEN false ELSE low END,updated_at=NOW() WHERE id=$1 AND user_id=$2 AND EXISTS(SELECT 1 FROM users WHERE id=$2 AND deleted_at IS NULL) RETURNING id`, v.ID, v.UserID, v.Threshold, v.Enabled, v.SSEEnabled, v.WebhookURL, v.WebhookSecret, v.ClearWebhookSecret).Scan(&id)
	return id, err
}
func (r *largeCustomerBalanceRepository) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM large_customer_balance_rules WHERE id=$1`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
func (r *largeCustomerBalanceRepository) Evaluate(ctx context.Context) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var locked bool
	if err = tx.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock(725498151)`).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return nil
	}
	// A single statement atomically records transitions and captures the balance/config snapshot.
	_, err = tx.ExecContext(ctx, `WITH changed AS (
 UPDATE large_customer_balance_rules r SET low=(u.balance<r.threshold),updated_at=NOW()
 FROM users u WHERE u.id=r.user_id AND u.deleted_at IS NULL AND r.enabled AND r.low IS DISTINCT FROM (u.balance<r.threshold)
 RETURNING r.*,u.email,u.balance)
 INSERT INTO large_customer_balance_events(rule_id,user_id,email,balance,threshold,sse_enabled,webhook_url,webhook_secret)
 SELECT id,user_id,email,balance,threshold,sse_enabled,webhook_url,webhook_secret FROM changed WHERE low`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM large_customer_balance_events WHERE created_at<NOW()-INTERVAL '90 days' `)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *largeCustomerBalanceRepository) Test(ctx context.Context, id int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(725498151)`); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO large_customer_balance_events(rule_id,user_id,email,balance,threshold,is_test,sse_enabled,webhook_url,webhook_secret) SELECT r.id,u.id,u.email,u.balance,r.threshold,true,r.sse_enabled,r.webhook_url,r.webhook_secret FROM large_customer_balance_rules r JOIN users u ON u.id=r.user_id WHERE r.id=$1 AND r.enabled AND u.deleted_at IS NULL AND NOT EXISTS(SELECT 1 FROM large_customer_balance_events WHERE rule_id=$1 AND is_test AND created_at>NOW()-INTERVAL '10 seconds')`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("规则已停用、不存在或测试过于频繁")
	}
	return tx.Commit()
}

const balanceEventColumns = `id,rule_id,user_id,email,balance,threshold,is_test,sse_enabled,attempts,delivered_at,last_error,created_at`

func (r *largeCustomerBalanceRepository) Events(ctx context.Context, after int64, sse bool) ([]service.LargeCustomerBalanceEvent, error) {
	query := `SELECT ` + balanceEventColumns + ` FROM large_customer_balance_events ORDER BY id DESC LIMIT 100`
	var args []any
	if sse {
		query = `SELECT ` + balanceEventColumns + ` FROM large_customer_balance_events WHERE sse_enabled AND id>$1 ORDER BY id LIMIT 100`
		args = []any{after}
	}
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.LargeCustomerBalanceEvent, 0)
	for rows.Next() {
		var e service.LargeCustomerBalanceEvent
		if err := rows.Scan(&e.ID, &e.RuleID, &e.UserID, &e.Email, &e.Balance, &e.Threshold, &e.IsTest, &e.SSEEnabled, &e.Attempts, &e.DeliveredAt, &e.LastError, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
func (r *largeCustomerBalanceRepository) ClaimWebhook(ctx context.Context) (*service.LargeCustomerBalanceEvent, error) {
	var e service.LargeCustomerBalanceEvent
	err := r.db.QueryRowContext(ctx, `UPDATE large_customer_balance_events e SET locked_until=NOW()+INTERVAL '45 seconds',attempts=attempts+1 WHERE e.id=(SELECT e2.id FROM large_customer_balance_events e2 JOIN large_customer_balance_rules r ON r.id=e2.rule_id WHERE r.enabled AND r.webhook_url=e2.webhook_url AND r.webhook_secret=e2.webhook_secret AND e2.webhook_url<>'' AND e2.delivered_at IS NULL AND e2.next_attempt_at<=NOW() AND (e2.locked_until IS NULL OR e2.locked_until<NOW()) ORDER BY e2.id FOR UPDATE OF e2 SKIP LOCKED LIMIT 1) RETURNING e.id,e.user_id,e.email,e.balance,e.threshold,e.is_test,e.created_at,e.webhook_url,e.webhook_secret,e.attempts`).Scan(&e.ID, &e.UserID, &e.Email, &e.Balance, &e.Threshold, &e.IsTest, &e.CreatedAt, &e.WebhookURL, &e.WebhookSecret, &e.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &e, err
}
func (r *largeCustomerBalanceRepository) FinishWebhook(ctx context.Context, id int64, attempt int, message string) error {
	wait := time.Duration(1<<min(attempt, 8)) * time.Second
	_, err := r.db.ExecContext(ctx, `UPDATE large_customer_balance_events SET locked_until=NULL,delivered_at=CASE WHEN $3='' THEN NOW() ELSE NULL END,last_error=$3,next_attempt_at=NOW()+$4*INTERVAL '1 second',webhook_secret=CASE WHEN $3='' THEN '' ELSE webhook_secret END WHERE id=$1 AND attempts=$2`, id, attempt, message, int(wait.Seconds()))
	return err
}
func (r *largeCustomerBalanceRepository) TokenHash(ctx context.Context) (string, error) {
	var h string
	err := r.db.QueryRowContext(ctx, `SELECT token_hash FROM large_customer_balance_client WHERE id=1`).Scan(&h)
	return h, err
}
func (r *largeCustomerBalanceRepository) SetTokenHash(ctx context.Context, h string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO large_customer_balance_client(id,token_hash) VALUES(1,$1) ON CONFLICT(id) DO UPDATE SET token_hash=EXCLUDED.token_hash,updated_at=NOW()`, h)
	return err
}
