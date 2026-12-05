package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestQueryLoggerReportsCountsWithoutParameterValues(t *testing.T) {
	type loggedQuery struct {
		query         string
		rows          int64
		argumentCount int
		err           error
	}
	var records []loggedQuery
	logger := func(query string, _ time.Duration, rows int64, argumentCount int, err error) {
		records = append(records, loggedQuery{query: query, rows: rows, argumentCount: argumentCount, err: err})
	}
	db, err := openWithQueryLogger(filepath.Join(t.TempDir(), "queries.db"), logger)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(context.Background(), "CREATE TABLE secrets (value TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(context.Background(), "INSERT INTO secrets (value) VALUES (?)", "sensitive-parameter"); err != nil {
		t.Fatal(err)
	}
	var value string
	if err := db.QueryRowContext(context.Background(), "SELECT value FROM secrets WHERE value = ?", "sensitive-parameter").Scan(&value); err != nil {
		t.Fatal(err)
	}
	if value != "sensitive-parameter" {
		t.Fatalf("query returned %q", value)
	}
	if len(records) != 3 {
		t.Fatalf("logged %d queries, want 3: %#v", len(records), records)
	}
	last := records[2]
	if !strings.Contains(last.query, "SELECT value") || strings.Contains(last.query, "sensitive-parameter") {
		t.Fatalf("logged query contains parameter value or is missing SQL: %#v", last)
	}
	if last.argumentCount != 1 || last.err != nil {
		t.Fatalf("logged query metadata = %#v", last)
	}
	if last.rows != 1 {
		t.Fatalf("logged rows = %d, want 1", last.rows)
	}
}
