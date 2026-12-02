// Package dbtest opens the test database for Go tests.
// It runs all migrations once per test binary. Each test makes its own rows
// (for example users with a random name), so tests do not clash.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"logsheet/internal/platform/config"
	"logsheet/internal/platform/db"
	"logsheet/migrations"
)

var (
	once    sync.Once
	pool    *pgxpool.Pool
	openErr error
)

// Pool returns a pool on DATABASE_URL_TEST with all migrations applied.
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	once.Do(func() {
		config.LoadDotEnv()
		url := os.Getenv("DATABASE_URL_TEST")
		if url == "" {
			openErr = errNoURL
			return
		}
		ctx := context.Background()
		pool, openErr = db.Open(ctx, url)
		if openErr != nil {
			return
		}
		openErr = db.Migrate(ctx, pool, migrations.FS, "up")
	})
	if openErr != nil {
		t.Fatalf("test database: %v", openErr)
	}
	return pool
}

// Name returns prefix plus a short random suffix, for unique test data.
func Name(prefix string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

type noURL struct{}

func (noURL) Error() string {
	return "DATABASE_URL_TEST is not set (see backend/.env.example)"
}

var errNoURL error = noURL{}
