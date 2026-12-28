package database_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Victor-Novakoski/rastreia/internal/database"
	"github.com/Victor-Novakoski/rastreia/internal/testdb"
)

func TestPG_ConnectCapsThePool(t *testing.T) {
	url := testdb.New(t).Config().ConnString()
	pool, err := database.Connect(context.Background(), url, 2)
	require.NoError(t, err)
	defer pool.Close()
	assert.EqualValues(t, 2, pool.Config().MaxConns)
}
