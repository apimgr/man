package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"modernc.org/sqlite"
)

func TestSeedFromSQLiteCopiesTablesIntoSharedNamespaceOnce(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "source.db")
	source, err := sql.Open("sqlite", sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`CREATE TABLE records (id INTEGER PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`CREATE INDEX idx_records_value ON records(value)`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`PRAGMA foreign_keys=ON`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`CREATE TABLE z_parents (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`CREATE TABLE a_children (id INTEGER PRIMARY KEY, parent_id INTEGER NOT NULL REFERENCES z_parents(id))`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`INSERT INTO z_parents(id) VALUES(7)`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`INSERT INTO a_children(id, parent_id) VALUES(9, 7)`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`INSERT INTO records(id, value) VALUES(1, 'archived')`); err != nil {
		t.Fatal(err)
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	destinationPath := filepath.Join(t.TempDir(), "remote.db")
	dsn, err := sqliteDataSource(destinationPath, true)
	if err != nil {
		t.Fatal(err)
	}
	readConn := openWithDriver(&sqlite.Driver{}, dsn, nil, true)
	writeConn := openWithDriver(&sqlite.Driver{}, dsn, nil, true)
	readConn.SetMaxOpenConns(25)
	writeConn.SetMaxOpenConns(1)
	destination := &DB{conn: writeConn, readConn: readConn, writeConn: writeConn, remote: true}
	defer func() { _ = destination.Close() }()
	appSecrets := []byte(`[{"name":"installation_secret","value":"seeded","updated_at":"2026-11-30T12:00:00Z"}]`)
	seeded, err := destination.SeedFromSQLiteWithAppSecrets(context.Background(), sourcePath, appSecrets)
	if err != nil || !seeded {
		t.Fatalf("SeedFromSQLite() = (%t, %v), want (true, nil)", seeded, err)
	}
	var value string
	if err := destination.readConn.QueryRow(`SELECT value FROM records WHERE id=1`).Scan(&value); err != nil {
		t.Fatal(err)
	}
	if value != "archived" {
		t.Fatalf("seeded value = %q, want archived", value)
	}
	var secret string
	if err := destination.readConn.QueryRow(`SELECT value FROM app_secrets WHERE name='installation_secret'`).Scan(&secret); err != nil {
		t.Fatalf("read atomically seeded application secret: %v", err)
	}
	if secret != "seeded" {
		t.Fatalf("seeded secret = %q, want seeded", secret)
	}
	var parentID int
	if err := destination.readConn.QueryRow(`SELECT parent_id FROM a_children WHERE id=9`).Scan(&parentID); err != nil {
		t.Fatal(err)
	}
	if parentID != 7 {
		t.Fatalf("seeded foreign key = %d, want 7", parentID)
	}
	seeded, err = destination.SeedFromSQLiteWithAppSecrets(context.Background(), sourcePath, appSecrets)
	if err != nil || seeded {
		t.Fatalf("second SeedFromSQLite() = (%t, %v), want (false, nil)", seeded, err)
	}
}
