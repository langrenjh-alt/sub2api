-- Shared rules and durable outbox: both load-balanced nodes may run the worker.
CREATE TABLE IF NOT EXISTS large_customer_balance_rules (
 id BIGSERIAL PRIMARY KEY,
 user_id BIGINT NOT NULL UNIQUE REFERENCES users(id),
 threshold NUMERIC(20,8) NOT NULL CHECK (threshold >= 0),
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 sse_enabled BOOLEAN NOT NULL DEFAULT TRUE,
 webhook_url TEXT NOT NULL DEFAULT '',
 webhook_secret TEXT NOT NULL DEFAULT '',
 low BOOLEAN NOT NULL DEFAULT FALSE,
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS large_customer_balance_events (
 id BIGSERIAL PRIMARY KEY,
 rule_id BIGINT REFERENCES large_customer_balance_rules(id) ON DELETE SET NULL,
 user_id BIGINT NOT NULL,
 email TEXT NOT NULL,
 balance NUMERIC(20,8) NOT NULL,
 threshold NUMERIC(20,8) NOT NULL,
 is_test BOOLEAN NOT NULL DEFAULT FALSE,
 sse_enabled BOOLEAN NOT NULL,
 webhook_url TEXT NOT NULL DEFAULT '',
 webhook_secret TEXT NOT NULL DEFAULT '',
 attempts INTEGER NOT NULL DEFAULT 0,
 next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 locked_until TIMESTAMPTZ,
 delivered_at TIMESTAMPTZ,
 last_error TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS large_customer_balance_pending ON large_customer_balance_events(next_attempt_at) WHERE delivered_at IS NULL AND webhook_url <> '';
CREATE TABLE IF NOT EXISTS large_customer_balance_client (
 id INTEGER PRIMARY KEY CHECK (id = 1),
 token_hash TEXT NOT NULL,
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
