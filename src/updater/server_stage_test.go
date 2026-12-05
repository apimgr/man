package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type serverUpdateRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip serverUpdateRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

func TestStageServerReleasePublishesVerifiedBinary(t *testing.T) {
	binary := []byte("verified test binary")
	digest := sha256.Sum256(binary)
	checksum := hex.EncodeToString(digest[:])
	client := &http.Client{Transport: serverUpdateRoundTripper(func(request *http.Request) (*http.Response, error) {
		body := string(binary)
		if strings.HasSuffix(request.URL.Path, "sha256.txt") {
			body = fmt.Sprintf("%s  %s\n", checksum, serverBinaryAssetName(runtimeGOOS(), runtimeGOARCH()))
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: request}, nil
	})}
	dataDir := t.TempDir()
	if err := os.Chmod(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	release := ServerRelease{
		TagName: "v1.2.3", Version: "1.2.3", Channel: BranchStable,
		AssetName:   serverBinaryAssetName(runtimeGOOS(), runtimeGOARCH()),
		AssetURL:    "https://github.com/casapps/casman/releases/download/v1.2.3/binary",
		ChecksumURL: "https://github.com/casapps/casman/releases/download/v1.2.3/sha256.txt",
		Published:   time.Now().UTC(),
	}
	if err := StageServerRelease(context.Background(), release, dataDir, client); err != nil {
		t.Fatalf("StageServerRelease(): %v", err)
	}
	updateDir := filepath.Join(dataDir, "update")
	gotBinary, err := os.ReadFile(filepath.Join(updateDir, "casman.new"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotBinary) != string(binary) {
		t.Fatalf("staged binary = %q, want %q", gotBinary, binary)
	}
	metadataBytes, err := os.ReadFile(filepath.Join(updateDir, "casman.new.json"))
	if err != nil {
		t.Fatal(err)
	}
	var metadata stagedServerUpdate
	if err := json.Unmarshal(metadataBytes, &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.Version != "1.2.3" || metadata.SHA256 != checksum || metadata.Channel != BranchStable {
		t.Fatalf("staged metadata = %#v", metadata)
	}
	for path, wantMode := range map[string]os.FileMode{
		updateDir:                                     0o700,
		filepath.Join(updateDir, "casman.new"):        0o600,
		filepath.Join(updateDir, "casman.new.json"):   0o600,
		filepath.Join(updateDir, "casman.new.sha256"): 0o600,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat %s: %v", path, err)
		}
		if info.Mode().Perm() != wantMode {
			t.Errorf("mode for %s = %04o, want %04o", path, info.Mode().Perm(), wantMode)
		}
	}
}

func TestStageServerReleaseRejectsChecksumMismatch(t *testing.T) {
	client := &http.Client{Transport: serverUpdateRoundTripper(func(request *http.Request) (*http.Response, error) {
		body := "binary"
		if strings.HasSuffix(request.URL.Path, "sha256.txt") {
			body = strings.Repeat("0", 64) + "  " + serverBinaryAssetName(runtimeGOOS(), runtimeGOARCH()) + "\n"
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: request}, nil
	})}
	dataDir := t.TempDir()
	release := ServerRelease{
		TagName: "v1.2.3", Version: "1.2.3", Channel: BranchStable,
		AssetName:   serverBinaryAssetName(runtimeGOOS(), runtimeGOARCH()),
		AssetURL:    "https://github.com/casapps/casman/releases/download/v1.2.3/binary",
		ChecksumURL: "https://github.com/casapps/casman/releases/download/v1.2.3/sha256.txt",
	}
	if err := StageServerRelease(context.Background(), release, dataDir, client); err == nil {
		t.Fatal("StageServerRelease() accepted a checksum mismatch")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "update", "casman.new")); !os.IsNotExist(err) {
		t.Fatalf("staged binary exists after mismatch, stat error = %v", err)
	}
}
