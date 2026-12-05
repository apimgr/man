package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/casapps/casman/src/config"
	"github.com/casapps/casman/src/server/securityreport"
	"github.com/casapps/casman/src/server/store"
)

func (m *Manager) ConfigureRemoteDatabase(database config.DatabaseConfig) {
	if m == nil || (database.Driver != "libsql" && database.Driver != "turso") {
		return
	}
	m.remoteDatabase = true
	m.SetAppSecretsHandlers(
		func(ctx context.Context) ([]byte, error) {
			db, err := store.NewWithDatabaseConfig(remoteStoreConfig(database), nil)
			if err != nil {
				return nil, fmt.Errorf("open remote database for secret export: %w", err)
			}
			defer func() { _ = db.Close() }()
			reports, installationSecret, err := securityreport.OpenOnDatabase(db, nil)
			if err != nil {
				return nil, fmt.Errorf("initialize remote application secrets for backup: %w", err)
			}
			defer func() {
				for index := range installationSecret {
					installationSecret[index] = 0
				}
			}()
			defer func() { _ = reports.Close() }()
			rows, err := db.Query("SELECT name, value, updated_at FROM app_secrets ORDER BY name")
			if err != nil {
				return nil, fmt.Errorf("read remote application secrets: %w", err)
			}
			defer func() { _ = rows.Close() }()
			secrets := make([]appSecretRecord, 0)
			for rows.Next() {
				var secret appSecretRecord
				if err := rows.Scan(&secret.Name, &secret.Value, &secret.UpdatedAt); err != nil {
					return nil, fmt.Errorf("scan remote application secrets: %w", err)
				}
				secrets = append(secrets, secret)
			}
			if err := rows.Err(); err != nil {
				return nil, fmt.Errorf("iterate remote application secrets: %w", err)
			}
			if len(secrets) == 0 {
				return nil, fmt.Errorf("remote application secrets are empty")
			}
			contents, err := json.Marshal(secrets)
			if err != nil {
				return nil, fmt.Errorf("encode remote application secrets: %w", err)
			}
			return contents, nil
		},
		func(ctx context.Context, contents []byte) error {
			db, err := store.NewWithDatabaseConfig(remoteStoreConfig(database), nil)
			if err != nil {
				return fmt.Errorf("open remote database for secret restore: %w", err)
			}
			defer func() { _ = db.Close() }()
			return restoreRemoteAppSecrets(ctx, db, contents)
		},
	)
	m.inspectRemoteSecrets = func(ctx context.Context) (map[string]string, error) {
		db, err := store.NewWithDatabaseConfig(remoteStoreConfig(database), nil)
		if err != nil {
			return nil, fmt.Errorf("open remote database for key comparison: %w", err)
		}
		defer func() { _ = db.Close() }()
		rows, err := db.Query("SELECT name, value FROM app_secrets")
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "no such table") {
				return map[string]string{}, nil
			}
			return nil, fmt.Errorf("read remote key material: %w", err)
		}
		defer func() { _ = rows.Close() }()
		secrets := make(map[string]string)
		for rows.Next() {
			var name, value string
			if err := rows.Scan(&name, &value); err != nil {
				return nil, fmt.Errorf("scan remote key material: %w", err)
			}
			secrets[name] = value
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("iterate remote key material: %w", err)
		}
		return secrets, nil
	}
	m.seedRemoteDatabase = func(ctx context.Context, sourcePath string) error {
		db, err := store.NewWithDatabaseConfig(remoteStoreConfig(database), nil)
		if err != nil {
			return fmt.Errorf("open remote database for SQLite restore: %w", err)
		}
		defer func() { _ = db.Close() }()
		seeded, err := db.SeedFromSQLite(ctx, sourcePath)
		if err != nil {
			return err
		}
		if !seeded {
			log.Printf("INFO: remote database contains application data; SQLite backup database was left unapplied")
		}
		return nil
	}
	m.restoreRemoteDatabase = func(ctx context.Context, sourcePath string, contents []byte) error {
		if len(contents) > 0 {
			if err := validateAppSecretsData(contents); err != nil {
				return err
			}
		}
		db, err := store.NewWithDatabaseConfig(remoteStoreConfig(database), nil)
		if err != nil {
			return fmt.Errorf("open remote database for restore: %w", err)
		}
		defer func() { _ = db.Close() }()
		if sourcePath != "" {
			seeded, err := db.SeedFromSQLiteWithAppSecrets(ctx, sourcePath, contents)
			if err != nil {
				return err
			}
			if seeded {
				return nil
			}
			log.Printf("INFO: remote database contains application data; SQLite backup database was left unapplied")
		}
		return restoreRemoteAppSecrets(ctx, db, contents)
	}
}

func restoreRemoteAppSecrets(ctx context.Context, db *store.DB, contents []byte) error {
	if len(contents) == 0 {
		return nil
	}
	if err := validateAppSecretsData(contents); err != nil {
		return err
	}
	secrets := make([]appSecretRecord, 0)
	if err := json.Unmarshal(contents, &secrets); err != nil {
		return fmt.Errorf("decode application secrets: %w", err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS app_secrets (name TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TEXT NOT NULL)`); err != nil {
		return fmt.Errorf("prepare remote application secrets: %w", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM app_secrets`).Scan(&count); err != nil {
		return fmt.Errorf("check remote application secrets: %w", err)
	}
	if count > 0 {
		return nil
	}
	return db.Write(ctx, func(tx *sql.Tx) error {
		statement, err := tx.Prepare(`INSERT INTO app_secrets(name, value, updated_at) VALUES(?, ?, ?) ON CONFLICT(name) DO NOTHING`)
		if err != nil {
			return err
		}
		defer func() { _ = statement.Close() }()
		for _, secret := range secrets {
			if strings.TrimSpace(secret.Name) == "" {
				return fmt.Errorf("application secret export contains an invalid row")
			}
			if _, err := statement.Exec(secret.Name, secret.Value, secret.UpdatedAt); err != nil {
				return err
			}
		}
		return nil
	})
}

func remoteStoreConfig(database config.DatabaseConfig) store.DatabaseConfig {
	return store.DatabaseConfig{
		Driver: database.Driver, URL: database.URL, Token: database.Token, Path: database.Path,
		Pool:  store.DatabasePoolConfig{MaxOpen: database.Pool.MaxOpen, MaxIdle: database.Pool.MaxIdle, MaxLifetime: database.Pool.MaxLifetime, MaxIdleTime: database.Pool.MaxIdleTime},
		Cache: store.DatabaseCacheConfig{Path: database.Cache.Path, SyncInterval: database.Cache.SyncInterval, MaxAge: database.Cache.MaxAge},
	}
}
