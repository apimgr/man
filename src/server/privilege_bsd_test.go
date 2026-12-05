//go:build darwin || freebsd

package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivilegedPortsSelectsOnlyPortsBelow1024(t *testing.T) {
	got := privilegedPorts("80,443")
	if len(got) != 2 || got[0] != "80" || got[1] != "443" {
		t.Fatalf("privilegedPorts(80,443) = %#v, want [80 443]", got)
	}
	if got := privilegedPorts("8080"); len(got) != 0 {
		t.Fatalf("privilegedPorts(8080) = %#v, want empty", got)
	}
}

func TestRuntimePathWithin(t *testing.T) {
	for _, test := range []struct {
		path string
		base string
		want bool
	}{
		{path: "/var/lib/app/data/backup/archive", base: "/var/lib/app/data/backup", want: true},
		{path: "/var/lib/app/data", base: "/var/lib/app/data/backup", want: false},
		{path: "/var/lib/app/data-backup", base: "/var/lib/app/data", want: false},
	} {
		if got := runtimePathWithin(test.path, test.base); got != test.want {
			t.Errorf("runtimePathWithin(%q, %q) = %t, want %t", test.path, test.base, got, test.want)
		}
	}
}

func TestParseDirectoryServiceGroupID(t *testing.T) {
	if got := parseDirectoryServiceGroupID("PrimaryGroupID: 399\n"); got != "399" {
		t.Fatalf("parseDirectoryServiceGroupID() = %q, want 399", got)
	}
	if got := parseDirectoryServiceGroupID("GeneratedUID: ABC\n"); got != "" {
		t.Fatalf("parseDirectoryServiceGroupID() = %q, want empty", got)
	}
}

func TestVerifyPlatformBackupDirectoryReportsPathOwnerModeAndCause(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "not-a-directory")
	if err := os.WriteFile(path, []byte("keep"), 0o640); err != nil {
		t.Fatal(err)
	}
	err := verifyPlatformBackupDirectory(path)
	if err == nil {
		t.Fatal("verifyPlatformBackupDirectory() succeeded for a file path")
	}
	if err.path != path || err.owner == "" || err.mode.Perm() != 0o640 || err.cause == nil {
		t.Fatalf("backup diagnostic = %#v, want path, owner, mode 0640, and cause", err)
	}
}
