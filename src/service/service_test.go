package service

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSystemdUnitUsesPrivilegedStartupAndPaths(t *testing.T) {
	service := New("casman", "casapps")
	unit := service.systemdUnit("/usr/local/bin/casman")
	for _, expected := range []string{
		"WorkingDirectory=/var/lib/casapps/casman",
		"Environment=CONFIG_DIR=/etc/casapps/casman",
		"Environment=DATA_DIR=/var/lib/casapps/casman",
		"RuntimeDirectory=casapps/casman",
		"ExecStart=/usr/local/bin/casman",
	} {
		if !strings.Contains(unit, expected) {
			t.Errorf("systemd unit missing %q:\n%s", expected, unit)
		}
	}
	if strings.Contains(unit, "User=") || strings.Contains(unit, "Group=") {
		t.Fatalf("systemd unit must start elevated so the server can bind then drop privileges:\n%s", unit)
	}
	if strings.Contains(unit, "%!") {
		t.Fatalf("systemd unit contains a formatting error:\n%s", unit)
	}
}

func TestMigrateLegacyDirectoryOwnershipRecordsCompletion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("ownership migration is Unix-only")
	}
	root := t.TempDir()
	configDir := filepath.Join(root, "config")
	dataDir := filepath.Join(root, "data")
	logDir := filepath.Join(root, "logs")
	cacheDir := filepath.Join(root, "cache")
	directories := []string{configDir, dataDir, logDir, cacheDir}
	for _, directory := range directories {
		if err := os.MkdirAll(filepath.Join(directory, "nested"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "nested", "state"), []byte("state"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !isElevated() {
		t.Skip("requires ownership-changing privileges")
	}
	legacyFile := filepath.Join(configDir, "nested", "state")
	if err := os.Chown(legacyFile, 201, os.Getegid()); err != nil {
		t.Skipf("cannot prepare legacy ownership fixture: %v", err)
	}
	marker := filepath.Join(dataDir, ".legacy-service-account-migrated")
	if err := migrateLegacyDirectoryOwnership(directories, marker, "_casman", "casman", 201, 201, os.Geteuid(), os.Getegid()); err != nil {
		t.Fatalf("migrate legacy directory ownership: %v", err)
	}
	contents, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("read migration marker: %v", err)
	}
	want := fmt.Sprintf("201:201 -> %d:%d\n", os.Geteuid(), os.Getegid())
	if string(contents) != want {
		t.Errorf("migration marker = %q, want %q", contents, want)
	}
	if owned, err := pathOwnedByUID(legacyFile, os.Geteuid()); err != nil || !owned {
		t.Errorf("legacy-owned file did not receive canonical ownership: owned=%t err=%v", owned, err)
	}
	newFile := filepath.Join(configDir, "after-migration")
	if err := os.WriteFile(newFile, []byte("canonical"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := migrateLegacyDirectoryOwnership(directories, marker, "_casman", "casman", 201, 201, os.Geteuid(), os.Getegid()); err != nil {
		t.Fatalf("repeat migration: %v", err)
	}
	if _, err := os.Stat(newFile); err != nil {
		t.Errorf("repeat migration changed files: %v", err)
	}
}

func TestOpenRCInitScriptCreatesBootPathsAndSeparatePIDFile(t *testing.T) {
	service := New("casman", "casapps")
	script := service.openRCInitScript("/usr/local/bin/casman")
	for _, expected := range []string{
		"command_args=\"\"",
		"pidfile=\"/var/run/casapps-casman.pid\"",
		"output_log=\"/var/log/casapps/casman/server.log\"",
		"error_log=\"/var/log/casapps/casman/error.log\"",
		"after firewall",
		"use dns logger",
		"checkpath -d -m 0755 \"/var/run/casapps\"",
		"checkpath -d -m 0755 \"/var/log/casapps\"",
		"checkpath -d -m 0755 -o casman:casman \"/run/casapps/casman\"",
		"checkpath -d -m 0755 -o casman:casman \"/var/log/casapps/casman\"",
	} {
		if !strings.Contains(script, expected) {
			t.Errorf("OpenRC script missing %q:\n%s", expected, script)
		}
	}
	if strings.Contains(script, "pidfile=\"/run/casapps/casman/casman.pid\"") {
		t.Fatalf("OpenRC supervisor PID file must differ from the server PID file:\n%s", script)
	}
}

func TestServiceAccountNameIsLowercase(t *testing.T) {
	service := New("CasMan", "casapps")
	if got := service.accountName(); got != "casman" {
		t.Fatalf("account name = %q, want casman", got)
	}
}

func TestPlatformServiceAccountCommands(t *testing.T) {
	tests := []struct {
		goos        string
		group       []string
		user        []string
		idMax       int
		wantGroup   string
		wantUserArg string
	}{
		{goos: "darwin", idMax: 399, wantGroup: "dscl", wantUserArg: "IsHidden"},
		{goos: "freebsd", idMax: 899, wantGroup: "pw", wantUserArg: "-d"},
		{goos: "linux", idMax: 899, wantGroup: "groupadd", wantUserArg: "--no-create-home"},
	}
	for _, test := range tests {
		t.Run(test.goos, func(t *testing.T) {
			groups, users := serviceAccountCommands(test.goos, "casman", "/var/lib/casapps/casman", test.idMax)
			if len(groups) == 0 || groups[0][0] != test.wantGroup {
				t.Fatalf("group commands = %#v, want first command %q", groups, test.wantGroup)
			}
			found := false
			for _, command := range users {
				for _, argument := range command {
					if argument == test.wantUserArg {
						found = true
					}
				}
			}
			if !found {
				t.Errorf("user commands %#v do not contain %q", users, test.wantUserArg)
			}
			if test.goos == "darwin" && users[len(users)-1][len(users[len(users)-1])-1] != "1" {
				t.Errorf("macOS account is not hidden: %#v", users[len(users)-1])
			}
		})
	}
}

func TestPrivilegeDropPlatformSupport(t *testing.T) {
	for _, test := range []struct {
		goos string
		want bool
	}{
		{goos: "linux", want: true},
		{goos: "darwin", want: true},
		{goos: "freebsd", want: true},
		{goos: "openbsd", want: false},
		{goos: "windows", want: false},
	} {
		if got := supportsPrivilegeDrop(test.goos); got != test.want {
			t.Errorf("supportsPrivilegeDrop(%q) = %t, want %t", test.goos, got, test.want)
		}
	}
}

func TestParseDirectoryServiceAttributes(t *testing.T) {
	attributes := parseDirectoryServiceAttributes("UniqueID: 399\nPrimaryGroupID: 399\nUserShell: /usr/bin/false\n")
	for key, want := range map[string]string{
		"UniqueID":       "399",
		"PrimaryGroupID": "399",
		"UserShell":      "/usr/bin/false",
	} {
		if got := attributes[key]; got != want {
			t.Errorf("attribute %s = %q, want %q", key, got, want)
		}
	}
}

func TestServiceStatusRunning(t *testing.T) {
	for _, test := range []struct {
		name   string
		status string
		want   bool
	}{
		{name: "systemd active", status: "active", want: true},
		{name: "openrc started", status: " * status: started", want: true},
		{name: "windows running", status: "STATE              : 4  RUNNING", want: true},
		{name: "launchd running pid", status: "PID = 214\nLastExitStatus = 0", want: true},
		{name: "launchd stopped pid", status: "PID = -\nLastExitStatus = 0"},
		{name: "systemd inactive", status: "inactive"},
		{name: "windows stopped", status: "STATE              : 1  STOPPED"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := serviceStatusIsRunning(test.status); got != test.want {
				t.Errorf("serviceStatusIsRunning(%q) = %t, want %t", test.status, got, test.want)
			}
		})
	}
}

func TestSafePathComponent(t *testing.T) {
	for _, test := range []struct {
		value string
		want  bool
	}{
		{value: "casman", want: true},
		{value: "cas-apps_1", want: true},
		{value: "", want: false},
		{value: ".", want: false},
		{value: "..", want: false},
		{value: "../etc", want: false},
		{value: "casman/nested", want: false},
	} {
		if got := safePathComponent(test.value); got != test.want {
			t.Errorf("safePathComponent(%q) = %t, want %t", test.value, got, test.want)
		}
	}
}

func TestPrivilegedLinuxPathsMatchServiceContract(t *testing.T) {
	if runtime.GOOS != "linux" || !isElevated() {
		t.Skip("requires a privileged Linux context")
	}
	service := New("casman", "casapps")
	configDir, dataDir, cacheDir, logDir, backupDir, runtimeDir := service.systemPaths()
	want := []string{
		"/etc/casapps/casman",
		"/var/lib/casapps/casman",
		"/var/cache/casapps/casman",
		"/var/log/casapps/casman",
		"/mnt/Backups/casapps/casman",
		"/run/casapps/casman",
	}
	got := []string{configDir, dataDir, cacheDir, logDir, backupDir, runtimeDir}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("systemPaths()[%d] = %q, want %q", index, got[index], want[index])
		}
	}
}
