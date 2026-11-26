-- Bound the brief table lock during the rolling upgrade.
SET LOCAL lock_timeout = '5s';

ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS free_openai_ultrafast BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN groups.free_openai_ultrafast IS
    'Whether OpenAI Ultrafast requests use Standard for billing, costs, and usage records';
