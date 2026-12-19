package migrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNoChange = errors.New("no pending migrations")

type MigrationFile struct {
	Version string
	SQL     string
}

// LoadUpMigrations reads and sorts all *.up.sql files from the provided fs.FS.
// Down migrations are intentionally never loaded or executed automatically.
func LoadUpMigrations(migrationsFS fs.FS, dir string) ([]MigrationFile, error) {
	entries, err := fs.ReadDir(migrationsFS, dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory %q: %w", dir, err)
	}

	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".up.sql") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	files := make([]MigrationFile, 0, len(names))
	for _, name := range names {
		raw, err := fs.ReadFile(migrationsFS, path.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("read migration file %q: %w", name, err)
		}
		files = append(files, MigrationFile{
			Version: strings.TrimSuffix(name, ".up.sql"),
			SQL:     string(raw),
		})
	}
	return files, nil
}

// WaitForDB retries pinging PostgreSQL for up to maxAttempts with a fixed delay
// so startup succeeds smoothly when the Postgres container is still initializing.
func WaitForDB(ctx context.Context, pool *pgxpool.Pool, maxAttempts int, delay time.Duration, logger *slog.Logger) error {
	if maxAttempts <= 0 {
		maxAttempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		lastErr = pool.Ping(pingCtx)
		cancel()
		if lastErr == nil {
			return nil
		}
		if logger != nil {
			logger.Warn("waiting for postgres to become ready", "attempt", attempt, "max_attempts", maxAttempts, "error", lastErr)
		}
		if attempt < maxAttempts {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}
	}
	return fmt.Errorf("postgres not reachable after %d attempts: %w", maxAttempts, lastErr)
}

// RunUp applies all pending *.up.sql migrations atomically and idempotently.
// Returns ErrNoChange if the database is already up to date.
func RunUp(ctx context.Context, pool *pgxpool.Pool, migrationsFS fs.FS, dir string, logger *slog.Logger) (int, error) {
	files, err := LoadUpMigrations(migrationsFS, dir)
	if err != nil {
		return 0, err
	}

	const createTrackingTable = `
CREATE TABLE IF NOT EXISTS snow_schema_migrations (
    version VARCHAR(255) PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);`
	if _, err := pool.Exec(ctx, createTrackingTable); err != nil {
		return 0, fmt.Errorf("ensure snow_schema_migrations table: %w", err)
	}

	appliedCount := 0
	for _, m := range files {
		var alreadyApplied bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM snow_schema_migrations WHERE version = $1)`, m.Version).Scan(&alreadyApplied); err != nil {
			return appliedCount, fmt.Errorf("check migration version %s: %w", m.Version, err)
		}
		if alreadyApplied {
			continue
		}

		// Safeguard for databases migrated manually via psql before auto-migrations existed:
		// detect already-existing schema objects and record the version without destructive DDL.
		preApplied, err := isMigrationPreApplied(ctx, pool, m.Version)
		if err != nil {
			return appliedCount, fmt.Errorf("inspect pre-applied state for %s: %w", m.Version, err)
		}
		if preApplied {
			if _, err := pool.Exec(ctx, `INSERT INTO snow_schema_migrations (version) VALUES ($1) ON CONFLICT (version) DO NOTHING`, m.Version); err != nil {
				return appliedCount, fmt.Errorf("record pre-applied migration %s: %w", m.Version, err)
			}
			if logger != nil {
				logger.Info("recorded already-present migration", "version", m.Version)
			}
			continue
		}

		tx, err := pool.Begin(ctx)
		if err != nil {
			return appliedCount, fmt.Errorf("begin migration tx %s: %w", m.Version, err)
		}

		if _, execErr := tx.Exec(ctx, m.SQL); execErr != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil {
				return appliedCount, fmt.Errorf("execute migration %s: %w (rollback error: %v)", m.Version, execErr, rbErr)
			}
			return appliedCount, fmt.Errorf("execute migration %s: %w", m.Version, execErr)
		}

		if _, recErr := tx.Exec(ctx, `INSERT INTO snow_schema_migrations (version) VALUES ($1)`, m.Version); recErr != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil {
				return appliedCount, fmt.Errorf("record migration %s: %w (rollback error: %v)", m.Version, recErr, rbErr)
			}
			return appliedCount, fmt.Errorf("record migration %s: %w", m.Version, recErr)
		}

		if err := tx.Commit(ctx); err != nil {
			return appliedCount, fmt.Errorf("commit migration %s: %w", m.Version, err)
		}

		appliedCount++
		if logger != nil {
			logger.Info("applied database migration", "version", m.Version)
		}
	}

	if appliedCount == 0 {
		return 0, ErrNoChange
	}
	return appliedCount, nil
}

func isMigrationPreApplied(ctx context.Context, pool *pgxpool.Pool, version string) (bool, error) {
	switch {
	case strings.HasPrefix(version, "000001_"):
		return tableExists(ctx, pool, "currencies")
	case strings.HasPrefix(version, "000002_"):
		var exists bool
		err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM pg_constraint
				WHERE conname = 'transactions_amount_check'
				  AND pg_get_constraintdef(oid) LIKE '%ajuste_cambiario%'
			)`).Scan(&exists)
		return exists, err
	case strings.HasPrefix(version, "000003_"):
		return tableExists(ctx, pool, "cards")
	case strings.HasPrefix(version, "000004_"):
		return tableExists(ctx, pool, "investments")
	default:
		return false, nil
	}
}

func tableExists(ctx context.Context, pool *pgxpool.Pool, tableName string) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = $1
		)`, tableName).Scan(&exists)
	return exists, err
}
