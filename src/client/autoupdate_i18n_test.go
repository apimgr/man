package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRunClientUpdateUsesResolvedLanguage(t *testing.T) {
	platform := runtime.GOOS + "-" + runtime.GOARCH
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/autodiscover" {
			t.Errorf("request path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"ok":true,"data":{"api":{"current_version":"v1"},"cli_versions":{"%s":{"version":"2.0.0","sha256":"unused"}}}}`, platform)
	}))
	defer server.Close()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	originalStdout := os.Stdout
	os.Stdout = writer
	_, runErr := runClientUpdate(server.URL, "v1", "1.0.0", "check", "false", "", time.Second, "es")
	_ = writer.Close()
	os.Stdout = originalStdout
	output, readErr := io.ReadAll(reader)
	_ = reader.Close()
	if runErr != nil || readErr != nil {
		t.Fatalf("runClientUpdate() error = %v; read error = %v", runErr, readErr)
	}
	if !strings.Contains(string(output), "Actualización de la CLI disponible") {
		t.Fatalf("Spanish update status = %q", output)
	}
}

func TestClientUpdatePromptAcceptsLocalizedAffirmatives(t *testing.T) {
	for _, test := range []struct {
		language string
		answer   string
	}{
		{language: "en", answer: "yes"},
		{language: "es", answer: "sí"},
		{language: "fr", answer: "oui"},
		{language: "de", answer: "ja"},
		{language: "it", answer: "sì"},
		{language: "ar", answer: "نعم"},
	} {
		if !affirmativeClientUpdate(test.answer, test.language) {
			t.Errorf("affirmativeClientUpdate(%q, %q) = false", test.answer, test.language)
		}
	}
	if affirmativeClientUpdate("no", "es") {
		t.Fatal("Spanish negative answer was accepted")
	}
}
