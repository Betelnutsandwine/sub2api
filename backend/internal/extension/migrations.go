package extension

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"time"
)

var migrationIdentifier = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// MigrationSource describes migrations owned by one extension. Each source
// must use a distinct version table and PostgreSQL advisory lock.
type MigrationSource struct {
	Name           string
	FS             fs.FS
	Table          string
	AdvisoryLockID int64
}

// RegisterMigrationSource is intended to be called from an extension package
// init function, before the database is initialized.
func RegisterMigrationSource(source MigrationSource) {
	if source.Name == "" || source.FS == nil || !migrationIdentifier.MatchString(source.Table) || source.AdvisoryLockID == 0 {
		panic("extension: invalid migration source")
	}
	migrationSources.Lock()
	defer migrationSources.Unlock()
	for _, existing := range migrationSources.items {
		if existing.Name == source.Name || existing.Table == source.Table || existing.AdvisoryLockID == source.AdvisoryLockID {
			panic("extension: duplicate migration source " + source.Name)
		}
	}
	migrationSources.items = append(migrationSources.items, source)
}

// ApplyRegisteredMigrations runs all extension migrations after the core
// schema has been prepared. A failure aborts service startup.
func ApplyRegisteredMigrations(ctx context.Context, db *sql.DB) error {
	migrationSources.RLock()
	sources := append([]MigrationSource(nil), migrationSources.items...)
	migrationSources.RUnlock()
	sort.Slice(sources, func(i, j int) bool { return sources[i].Name < sources[j].Name })
	for _, source := range sources {
		if err := applyMigrationSource(ctx, db, source); err != nil {
			return fmt.Errorf("apply %s extension migrations: %w", source.Name, err)
		}
	}
	return nil
}

func applyMigrationSource(ctx context.Context, db *sql.DB, source MigrationSource) (returnErr error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("open migration lock connection: %w", err)
	}
	defer conn.Close()
	if err = acquireMigrationLock(ctx, conn, source.AdvisoryLockID); err != nil {
		return err
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(unlockCtx, "SELECT pg_advisory_unlock($1)", source.AdvisoryLockID); err != nil && returnErr == nil {
			returnErr = fmt.Errorf("release migration lock: %w", err)
		}
	}()

	createTable := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
filename TEXT PRIMARY KEY,
checksum TEXT NOT NULL,
applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
)`, source.Table)
	if _, err = conn.ExecContext(ctx, createTable); err != nil {
		return fmt.Errorf("create %s: %w", source.Table, err)
	}

	entries, err := fs.ReadDir(source.FS, ".")
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		body, readErr := fs.ReadFile(source.FS, name)
		if readErr != nil {
			return fmt.Errorf("read %s: %w", name, readErr)
		}
		digest := sha256.Sum256(body)
		checksum := hex.EncodeToString(digest[:])
		var existing string
		query := fmt.Sprintf("SELECT checksum FROM %s WHERE filename = $1", source.Table)
		scanErr := conn.QueryRowContext(ctx, query, name).Scan(&existing)
		switch {
		case scanErr == nil:
			if existing != checksum {
				return fmt.Errorf("migration %s checksum mismatch", name)
			}
			continue
		case !errors.Is(scanErr, sql.ErrNoRows):
			return fmt.Errorf("read migration state for %s: %w", name, scanErr)
		}

		tx, beginErr := conn.BeginTx(ctx, nil)
		if beginErr != nil {
			return fmt.Errorf("begin %s: %w", name, beginErr)
		}
		if _, err = tx.ExecContext(ctx, string(body)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("execute %s: %w", name, err)
		}
		insert := fmt.Sprintf("INSERT INTO %s (filename, checksum) VALUES ($1, $2)", source.Table)
		if _, err = tx.ExecContext(ctx, insert, name, checksum); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record %s: %w", name, err)
		}
		if err = tx.Commit(); err != nil {
			return fmt.Errorf("commit %s: %w", name, err)
		}
	}
	return nil
}

func acquireMigrationLock(ctx context.Context, conn *sql.Conn, lockID int64) error {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		var acquired bool
		if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", lockID).Scan(&acquired); err != nil {
			return fmt.Errorf("acquire migration lock: %w", err)
		}
		if acquired {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("acquire migration lock: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
