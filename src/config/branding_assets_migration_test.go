package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateBrandingAssetsMovesAndSecuresFiles(t *testing.T) {
	root := t.TempDir()
	configDir, dataDir := filepath.Join(root, "config"), filepath.Join(root, "data")
	oldDir := filepath.Join(configDir, "assets")
	if err := os.MkdirAll(oldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	content := []byte("branding image")
	if err := os.WriteFile(filepath.Join(oldDir, "logo.png"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := migrateBrandingAssets(configDir, dataDir); err != nil {
		t.Fatalf("migrate assets: %v", err)
	}
	newDir := filepath.Join(dataDir, "assets")
	got, err := os.ReadFile(filepath.Join(newDir, "logo.png"))
	if err != nil || string(got) != string(content) {
		t.Fatalf("migrated file = %q, %v", got, err)
	}
	info, err := os.Stat(filepath.Join(newDir, "logo.png"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("migrated file mode = %v, %v; want 0600", info, err)
	}
	info, err = os.Stat(newDir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("asset directory mode = %v, %v; want 0700", info, err)
	}
	if _, err := os.Lstat(oldDir); !os.IsNotExist(err) {
		t.Fatalf("legacy asset directory still exists: %v", err)
	}
}

func TestMigrateBrandingAssetsPreservesDestinationConflict(t *testing.T) {
	root := t.TempDir()
	configDir, dataDir := filepath.Join(root, "config"), filepath.Join(root, "data")
	oldDir, newDir := filepath.Join(configDir, "assets"), filepath.Join(dataDir, "assets")
	if err := os.MkdirAll(oldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(newDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "logo.png"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "logo.png"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := migrateBrandingAssets(configDir, dataDir); err != nil {
		t.Fatalf("migrate assets: %v", err)
	}
	for path, want := range map[string]string{
		filepath.Join(oldDir, "logo.png"): "old",
		filepath.Join(newDir, "logo.png"): "new",
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", path, got, err, want)
		}
	}
}
