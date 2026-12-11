// Package database ships the PostgreSQL schema with the binary.
//
// Every migration lives in one directory, numbered in the order it must run.
// A cross-module dependency — one module altering another's table — is then a
// lower file number instead of something buried in a startup function, and
// database/pavo.sql remains a readable snapshot of what the numbered files
// produce.
package database

import (
	"context"
	"database/sql"
	"embed"
	"fmt"

	"github.com/liomix/pavo-server/internal/platform/postgres"
)

// migrations holds the DDL. It ships with the binary, so deploying a new
// version is enough to bring the schema along.
//
//go:embed migrations/*.sql
var migrations embed.FS

// Migrate applies every outstanding migration, in file-name order.
//
// The server, the operator CLI and the integration tests all call this rather
// than a per-module function: one ordered stream is what makes the schema's
// history readable, and a new table is a new file rather than an edit to a
// startup list.
func Migrate(ctx context.Context, db *sql.DB) error {
	if err := postgres.Migrate(ctx, db, migrations, "migrations"); err != nil {
		return fmt.Errorf("database: migrate: %w", err)
	}
	return nil
}
