package backup

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/casapps/casman/src/config"
)

func TestRemoteAppSecretsHandlersWithSqld(t *testing.T) {
	remoteURL := strings.TrimSpace(os.Getenv("CASMAN_TEST_LIBSQL_URL"))
	if remoteURL == "" {
		t.Skip("CASMAN_TEST_LIBSQL_URL is unset")
	}
	database := config.DatabaseConfig{Driver: "libsql", URL: remoteURL}
	manager := New(DefaultConfig(), "test", t.TempDir(), t.TempDir())
	manager.ConfigureRemoteDatabase(database)
	if manager.exportAppSecrets == nil || manager.restoreAppSecretsHandler == nil || manager.restoreRemoteDatabase == nil {
		t.Fatal("remote app_secrets handlers were not configured")
	}
	ctx := context.Background()
	seedValue := base64.StdEncoding.EncodeToString(make([]byte, 32))
	seed := []appSecretRecord{{Name: "installation_secret", Value: seedValue, UpdatedAt: "2025-01-01T00:00:00Z"}}
	seedData, err := json.Marshal(seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.restoreRemoteDatabase(ctx, "", seedData); err != nil {
		t.Fatalf("restore into empty remote database: %v", err)
	}
	exported, err := manager.exportAppSecrets(ctx)
	if err != nil {
		t.Fatalf("export remote application secrets: %v", err)
	}
	var secrets []appSecretRecord
	if err := json.Unmarshal(exported, &secrets); err != nil {
		t.Fatalf("decode exported secrets: %v", err)
	}
	found := false
	for _, secret := range secrets {
		if secret.Name == "installation_secret" {
			found = true
			if secret.Value != seed[0].Value || secret.UpdatedAt != seed[0].UpdatedAt {
				t.Fatalf("restored secret changed during export: %+v", secret)
			}
		}
	}
	if !found {
		t.Fatal("export omitted restored installation_secret")
	}
	seed[0].Value = "bmV3LWtleQ=="
	changedData, err := json.Marshal(seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.restoreRemoteDatabase(ctx, "", changedData); err != nil {
		t.Fatalf("restore into populated remote database: %v", err)
	}
	exported, err = manager.exportAppSecrets(ctx)
	if err != nil {
		t.Fatalf("re-export remote application secrets: %v", err)
	}
	secrets = nil
	if err := json.Unmarshal(exported, &secrets); err != nil {
		t.Fatalf("decode re-exported secrets: %v", err)
	}
	for _, secret := range secrets {
		if secret.Name == "installation_secret" && secret.Value != seedValue {
			t.Fatalf("restore overwrote existing remote secret: %+v", secret)
		}
	}
}
