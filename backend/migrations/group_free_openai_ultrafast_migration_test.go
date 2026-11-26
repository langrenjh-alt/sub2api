package migrations

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGroupFreeOpenAIUltrafastMigration(t *testing.T) {
	content, err := FS.ReadFile("250_group_free_openai_ultrafast.sql")
	require.NoError(t, err)
	require.Contains(t, string(content), "ALTER TABLE groups")
	require.Contains(t, string(content), "ADD COLUMN IF NOT EXISTS free_openai_ultrafast BOOLEAN NOT NULL DEFAULT FALSE")
}
