package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

type sqliteSeedTable struct {
	name         string
	ddl          string
	dependencies []string
}

// SeedFromSQLite copies an SQLite backup into an empty remote libSQL database.
// The app_secrets table is managed separately by the backup restore contract.
func (db *DB) SeedFromSQLite(ctx context.Context, sourcePath string) (bool, error) {
	return db.SeedFromSQLiteWithAppSecrets(ctx, sourcePath, nil)
}

// SeedFromSQLiteWithAppSecrets copies an SQLite backup and its application
// secrets into an empty remote database in one transaction.
func (db *DB) SeedFromSQLiteWithAppSecrets(ctx context.Context, sourcePath string, appSecrets []byte) (bool, error) {
	if db == nil || !db.remote {
		return false, fmt.Errorf("SQLite backup seeding requires a remote libSQL database")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	secrets, err := decodeSeedAppSecrets(appSecrets)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	sourceDSN, err := sqliteDataSource(sourcePath, false)
	if err != nil {
		return false, fmt.Errorf("resolve SQLite backup path: %w", err)
	}
	sourceURL, err := url.Parse(sourceDSN)
	if err != nil {
		return false, fmt.Errorf("parse SQLite backup path: %w", err)
	}
	query := sourceURL.Query()
	query.Set("mode", "ro")
	sourceURL.RawQuery = query.Encode()
	source, err := sql.Open("sqlite", sourceURL.String())
	if err != nil {
		return false, fmt.Errorf("open SQLite backup: %w", err)
	}
	defer func() { _ = source.Close() }()
	rows, err := source.QueryContext(ctx, `SELECT name, sql FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return false, fmt.Errorf("list SQLite backup tables: %w", err)
	}
	tables := make([]sqliteSeedTable, 0)
	for rows.Next() {
		var table sqliteSeedTable
		if err := rows.Scan(&table.name, &table.ddl); err != nil {
			_ = rows.Close()
			return false, fmt.Errorf("read SQLite backup table: %w", err)
		}
		if table.name != "app_secrets" && table.ddl != "" {
			tables = append(tables, table)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return false, fmt.Errorf("iterate SQLite backup tables: %w", err)
	}
	if err := rows.Close(); err != nil {
		return false, fmt.Errorf("close SQLite backup table list: %w", err)
	}
	hasData, err := db.remoteDatabaseHasData(ctx)
	if err != nil {
		return false, fmt.Errorf("inspect remote database before seeding: %w", err)
	}
	if hasData {
		return false, nil
	}
	if len(secrets) > 0 {
		var count int
		if err := db.readConn.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_secrets`).Scan(&count); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "no such table") {
				return false, fmt.Errorf("inspect remote application secrets before seeding: %w", redactLibSQLError(err, ""))
			}
		} else if count > 0 {
			secrets = nil
		}
	}
	tx, err := db.writeConn.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin remote SQLite seed transaction: %w", redactLibSQLError(err, ""))
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	for _, table := range tables {
		if _, err := tx.ExecContext(ctx, withIfNotExists(table.ddl, "TABLE")); err != nil {
			return false, fmt.Errorf("create remote table %q: %w", table.name, redactLibSQLError(err, ""))
		}
	}
	copyOrder, err := sqliteSeedOrder(ctx, source, tables)
	if err != nil {
		return false, fmt.Errorf("order SQLite backup tables: %w", err)
	}
	for _, table := range copyOrder {
		if err := copySQLiteTable(ctx, tx, source, table.name); err != nil {
			return false, err
		}
	}
	indexRows, err := source.QueryContext(ctx, `SELECT sql FROM sqlite_master WHERE type='index' AND sql IS NOT NULL ORDER BY name`)
	if err != nil {
		return false, fmt.Errorf("list SQLite backup indexes: %w", err)
	}
	defer func() { _ = indexRows.Close() }()
	for indexRows.Next() {
		var statement string
		if err := indexRows.Scan(&statement); err != nil {
			return false, fmt.Errorf("read SQLite backup index: %w", err)
		}
		if _, err := tx.ExecContext(ctx, withIfNotExists(statement, "INDEX")); err != nil {
			return false, fmt.Errorf("create remote index: %w", redactLibSQLError(err, ""))
		}
	}
	if err := indexRows.Err(); err != nil {
		return false, fmt.Errorf("iterate SQLite backup indexes: %w", err)
	}
	if len(secrets) > 0 {
		if _, err := tx.ExecContext(ctx, withIfNotExists(`CREATE TABLE IF NOT EXISTS app_secrets (name TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TEXT NOT NULL)`, "TABLE")); err != nil {
			return false, fmt.Errorf("create remote application secrets table: %w", redactLibSQLError(err, ""))
		}
		statement, err := tx.PrepareContext(ctx, `INSERT INTO app_secrets(name, value, updated_at) VALUES(?, ?, ?) ON CONFLICT(name) DO NOTHING`)
		if err != nil {
			return false, fmt.Errorf("prepare remote application secrets: %w", redactLibSQLError(err, ""))
		}
		for _, secret := range secrets {
			if _, err := statement.ExecContext(ctx, secret.Name, secret.Value, secret.UpdatedAt); err != nil {
				_ = statement.Close()
				return false, fmt.Errorf("restore remote application secret: %w", redactLibSQLError(err, ""))
			}
		}
		if err := statement.Close(); err != nil {
			return false, fmt.Errorf("close remote application secret statement: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit remote SQLite seed: %w", redactLibSQLError(err, ""))
	}
	committed = true
	return true, nil
}

type seedAppSecret struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	UpdatedAt string `json:"updated_at"`
}

func decodeSeedAppSecrets(contents []byte) ([]seedAppSecret, error) {
	if len(contents) == 0 {
		return nil, nil
	}
	var secrets []seedAppSecret
	if err := json.Unmarshal(contents, &secrets); err != nil {
		return nil, fmt.Errorf("decode application secrets for remote seed: %w", err)
	}
	if len(secrets) == 0 {
		return nil, fmt.Errorf("remote seed application secrets are empty")
	}
	for _, secret := range secrets {
		if strings.TrimSpace(secret.Name) == "" || secret.UpdatedAt == "" {
			return nil, fmt.Errorf("remote seed application secrets contain an invalid row")
		}
		if _, err := time.Parse(time.RFC3339, secret.UpdatedAt); err != nil {
			return nil, fmt.Errorf("remote seed application secret has an invalid timestamp")
		}
	}
	return secrets, nil
}

func sqliteSeedOrder(ctx context.Context, source *sql.DB, tables []sqliteSeedTable) ([]sqliteSeedTable, error) {
	byName := make(map[string]sqliteSeedTable, len(tables))
	for _, table := range tables {
		byName[strings.ToLower(table.name)] = table
	}
	for index := range tables {
		rows, err := source.QueryContext(ctx, "PRAGMA foreign_key_list("+quoteSQLiteIdentifier(tables[index].name)+")")
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, sequence int
			var referenced, updateRule, deleteRule, match string
			var from, to sql.NullString
			if err := rows.Scan(&id, &sequence, &referenced, &from, &to, &updateRule, &deleteRule, &match); err != nil {
				_ = rows.Close()
				return nil, err
			}
			if _, included := byName[strings.ToLower(referenced)]; included {
				tables[index].dependencies = append(tables[index].dependencies, strings.ToLower(referenced))
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	ordered := make([]sqliteSeedTable, 0, len(tables))
	added := make(map[string]bool, len(tables))
	for len(ordered) < len(tables) {
		progress := false
		for _, table := range tables {
			key := strings.ToLower(table.name)
			if added[key] {
				continue
			}
			ready := true
			for _, dependency := range table.dependencies {
				if !added[dependency] {
					ready = false
					break
				}
			}
			if ready {
				ordered = append(ordered, table)
				added[key] = true
				progress = true
			}
		}
		if !progress {
			return nil, fmt.Errorf("cyclic foreign-key dependencies among SQLite backup tables")
		}
	}
	return ordered, nil
}

func (db *DB) remoteTableCount(ctx context.Context, table string) (int64, error) {
	var count int64
	query := prefixDatabaseObjects("SELECT COUNT(*) FROM " + quoteSQLiteIdentifier(table))
	err := db.readConn.QueryRowContext(ctx, query).Scan(&count)
	if err == nil {
		return count, nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "no such table") {
		return 0, nil
	}
	return 0, err
}

func withIfNotExists(statement, object string) string {
	trimmed := strings.TrimLeft(statement, " \t\r\n")
	leading := statement[:len(statement)-len(trimmed)]
	upper := strings.ToUpper(trimmed)
	keyword := "CREATE " + object + " "
	if object == "TABLE" && strings.HasPrefix(upper, "CREATE VIRTUAL TABLE ") {
		keyword = "CREATE VIRTUAL TABLE "
	} else if object == "INDEX" && strings.HasPrefix(upper, "CREATE UNIQUE INDEX ") {
		keyword = "CREATE UNIQUE INDEX "
	}
	if !strings.HasPrefix(upper, keyword) {
		return statement
	}
	rest := trimmed[len(keyword):]
	if strings.HasPrefix(strings.ToUpper(rest), "IF NOT EXISTS ") {
		return statement
	}
	return leading + trimmed[:len(keyword)] + "IF NOT EXISTS " + rest
}

func (db *DB) remoteDatabaseHasData(ctx context.Context) (bool, error) {
	rows, err := db.readConn.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND substr(name, 1, 4)='srv_' AND name <> 'srv_app_secrets' ORDER BY name`)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			return false, err
		}
		count, err := db.remoteTableCount(ctx, table)
		if err != nil {
			return false, err
		}
		if count > 0 {
			return true, nil
		}
	}
	return false, rows.Err()
}

func copySQLiteTable(ctx context.Context, tx *sql.Tx, source *sql.DB, table string) error {
	rows, err := source.QueryContext(ctx, "SELECT * FROM "+quoteSQLiteIdentifier(table))
	if err != nil {
		return fmt.Errorf("read SQLite backup table %q: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	columns, err := rows.Columns()
	if err != nil {
		return fmt.Errorf("read SQLite backup columns for %q: %w", table, err)
	}
	if len(columns) == 0 {
		return nil
	}
	columnNames := make([]string, len(columns))
	placeholders := make([]string, len(columns))
	for index, column := range columns {
		columnNames[index] = quoteSQLiteIdentifier(column)
		placeholders[index] = "?"
	}
	statement := "INSERT INTO " + quoteSQLiteIdentifier(table) + " (" + strings.Join(columnNames, ",") + ") VALUES (" + strings.Join(placeholders, ",") + ")"
	prepared, err := tx.PrepareContext(ctx, statement)
	if err != nil {
		return fmt.Errorf("prepare remote seed for %q: %w", table, redactLibSQLError(err, ""))
	}
	defer func() { _ = prepared.Close() }()
	values := make([]any, len(columns))
	destinations := make([]any, len(columns))
	for index := range values {
		destinations[index] = &values[index]
	}
	for rows.Next() {
		if err := rows.Scan(destinations...); err != nil {
			return fmt.Errorf("scan SQLite backup table %q: %w", table, err)
		}
		if _, err := prepared.ExecContext(ctx, values...); err != nil {
			return fmt.Errorf("seed remote table %q: %w", table, redactLibSQLError(err, ""))
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate SQLite backup table %q: %w", table, err)
	}
	if err := prepared.Close(); err != nil {
		return fmt.Errorf("close remote seed statement for %q: %w", table, err)
	}
	return nil
}

func quoteSQLiteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
