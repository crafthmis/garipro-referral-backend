// Package testutil holds the shared helpers of the Go tests under tests/: the dev database
// connection (through the repo's own db package) and a rolled-back transaction wrapper.
package testutil

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"referral.garipro.com/db"
)

// RepoPath joins parts onto the repository root (the directory holding go.mod), so a test finds db/
// or config/ files whatever its own package directory is.
func RepoPath(parts ...string) string {
	dir, err := os.Getwd()
	if err != nil {
		return filepath.Join(parts...)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(append([]string{dir}, parts...)...)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return filepath.Join(parts...)
		}
		dir = parent
	}
}

// Env returns an environment variable, else the same key from the development block of
// config/env.json (nothing is printed).
func Env(key string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	raw, err := os.ReadFile(RepoPath("config", "env.json"))
	if err != nil {
		return ""
	}
	var cfg struct {
		Development map[string]string `json:"development"`
	}
	if json.Unmarshal(raw, &cfg) != nil {
		return ""
	}
	return cfg.Development[key]
}

// Skip skips the test, or fails it when REQUIRE_DB=1 so a CI run cannot pass without the database.
func Skip(t *testing.T, format string, args ...any) {
	t.Helper()
	if os.Getenv("REQUIRE_DB") == "1" {
		t.Fatalf("REQUIRE_DB=1 but the test cannot run: "+format, args...)
	}
	t.Skipf(format, args...)
}

// OpenDB opens the dev database: the POSTGRES_* settings come from the environment, else from the
// development block of config/env.json, and the connection string is built by the repo's db
// package. It skips the test with a clear message when the database is not configured or not
// reachable.
func OpenDB(t *testing.T) *sql.DB {
	t.Helper()
	for _, k := range []string{"POSTGRES_HOST", "POSTGRES_PORT", "POSTGRES_USER", "POSTGRES_DB", "POSTGRES_SSL_MODE"} {
		v := Env(k)
		if v == "" {
			Skip(t, "no %s in the environment or config/env.json: database tests skipped", k)
		}
		if os.Getenv(k) == "" {
			t.Setenv(k, v)
		}
	}
	if os.Getenv("POSTGRES_PASSWORD") == "" {
		t.Setenv("POSTGRES_PASSWORD", Env("POSTGRES_PASSWORD"))
	}
	if os.Getenv("POSTGRES_MAX_CONNECTIONS") == "" {
		t.Setenv("POSTGRES_MAX_CONNECTIONS", "5")
	}
	for _, k := range []string{"ENCRYPTION_KEY", "ENCRYPTION_IV"} {
		if os.Getenv(k) == "" && Env(k) != "" {
			t.Setenv(k, Env(k))
		}
	}
	db.InitializeEncryption()
	cfg := db.BuildDBConfig()
	conn, err := sql.Open("pgx", db.DbURL(cfg))
	if err != nil {
		Skip(t, "cannot open the database: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := conn.PingContext(ctx); err != nil {
		Skip(t, "dev database not reachable: %v", err)
	}
	return conn
}

// Tx is a transaction wrapper for tests; it is rolled back when the test ends.
type Tx struct {
	T   *testing.T
	Ctx context.Context
	Tx  *sql.Tx
}

// NewTx opens the database (skipping when unreachable) and begins a transaction.
func NewTx(t *testing.T) *Tx {
	t.Helper()
	conn := OpenDB(t)
	ctx := context.Background()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { tx.Rollback() })
	return &Tx{T: t, Ctx: ctx, Tx: tx}
}

// Exec runs a statement and fails the test on error.
func (f *Tx) Exec(query string, args ...any) {
	f.T.Helper()
	if _, err := f.Tx.ExecContext(f.Ctx, query, args...); err != nil {
		f.T.Fatalf("exec failed (%s): %v", query, err)
	}
}

// IntRow runs a query returning one integer.
func (f *Tx) IntRow(query string, args ...any) int {
	f.T.Helper()
	var v sql.NullInt64
	if err := f.Tx.QueryRowContext(f.Ctx, query, args...).Scan(&v); err != nil {
		f.T.Fatalf("query failed (%s): %v", query, err)
	}
	if !v.Valid {
		f.T.Fatalf("query returned NULL (%s)", query)
	}
	return int(v.Int64)
}

// BoolRow runs a query returning one boolean.
func (f *Tx) BoolRow(query string, args ...any) bool {
	f.T.Helper()
	var v sql.NullBool
	if err := f.Tx.QueryRowContext(f.Ctx, query, args...).Scan(&v); err != nil {
		f.T.Fatalf("query failed (%s): %v", query, err)
	}
	return v.Valid && v.Bool
}

// StrRow runs a query returning one string ("" for NULL).
func (f *Tx) StrRow(query string, args ...any) string {
	f.T.Helper()
	var v sql.NullString
	if err := f.Tx.QueryRowContext(f.Ctx, query, args...).Scan(&v); err != nil {
		f.T.Fatalf("query failed (%s): %v", query, err)
	}
	return v.String
}

// IsNull runs a query returning one value and reports whether it is NULL.
func (f *Tx) IsNull(query string, args ...any) bool {
	f.T.Helper()
	var v sql.NullString
	if err := f.Tx.QueryRowContext(f.Ctx, query, args...).Scan(&v); err != nil {
		f.T.Fatalf("query failed (%s): %v", query, err)
	}
	return !v.Valid
}

// ExpectCode runs the statement in a savepoint (an expected error aborts the transaction otherwise)
// and requires the given SQLSTATE and message.
func (f *Tx) ExpectCode(code, message, label, query string, args ...any) {
	f.T.Helper()
	if _, err := f.Tx.ExecContext(f.Ctx, "SAVEPOINT expect_err"); err != nil {
		f.T.Fatalf("%s: savepoint: %v", label, err)
	}
	_, err := f.Tx.ExecContext(f.Ctx, query, args...)
	if _, rbErr := f.Tx.ExecContext(f.Ctx, "ROLLBACK TO SAVEPOINT expect_err"); rbErr != nil {
		f.T.Fatalf("%s: rollback to savepoint: %v", label, rbErr)
	}
	var pgErr *pgconn.PgError
	if err == nil {
		f.T.Fatalf("%s: expected SQLSTATE %s, got success", label, code)
	}
	if !errors.As(err, &pgErr) || pgErr.Code != code || (message != "" && pgErr.Message != message) {
		f.T.Fatalf("%s: expected %s/%s, got %v", label, code, message, err)
	}
}

// NewUser inserts a throwaway user with the role (and its tbl_user_role row) and returns its id.
func (f *Tx) NewUser(role, tag string, enabled bool) int {
	f.T.Helper()
	id := f.IntRow(`INSERT INTO public.tbl_user (first_name, last_name, email, phone, role, enabled)
		VALUES ('T', 'User', $1, $2, $3, $4) RETURNING usr_id`,
		"rbac-test-"+tag+"@example.invalid", "rbac-test-"+tag, role, enabled)
	f.Exec(`INSERT INTO public.tbl_user_role (usr_id, role_id) SELECT $1, role_id FROM public.tbl_role WHERE name = $2`, id, role)
	return id
}
