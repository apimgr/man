package tui

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
)

func TestValidSetupURL(t *testing.T) {
	for _, value := range []string{"https://example.test", "http://localhost:8080"} {
		if !validSetupURL(value) {
			t.Errorf("validSetupURL(%q) = false", value)
		}
	}
	for _, value := range []string{"", "example.test", "ftp://example.test", "https://user@example.test"} {
		if validSetupURL(value) {
			t.Errorf("validSetupURL(%q) = true", value)
		}
	}
}

func TestRunInlineSetupChecksAndSavesChoices(t *testing.T) {
	var output bytes.Buffer
	var checkedServer, checkedToken string
	var savedServer, savedToken string
	saved, defaultSaved := false, false
	result, err := RunInlineSetup("https://existing.example", "existing-token", "es", strings.NewReader("\n\ny\n"), &output, func() ([]byte, error) {
		return []byte("new-token"), nil
	}, func(serverURL, token string) error {
		checkedServer, checkedToken = serverURL, token
		return nil
	}, func(serverURL, token string, saveConfig, setAsDefault bool) error {
		savedServer, savedToken = serverURL, token
		saved, defaultSaved = saveConfig, setAsDefault
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ServerURL != "https://existing.example" || result.Token != "new-token" || !result.Save || !result.SetAsDefault {
		t.Fatalf("setup result = %#v", result)
	}
	if checkedServer != result.ServerURL || checkedToken != result.Token || savedServer != result.ServerURL || savedToken != result.Token || !saved || !defaultSaved {
		t.Fatalf("checked=(%q,%q), saved=(%q,%q,%t,%t)", checkedServer, checkedToken, savedServer, savedToken, saved, defaultSaved)
	}
	if !strings.Contains(output.String(), "URL del servidor") || !strings.Contains(output.String(), "Token de API") || !strings.Contains(output.String(), "Guardar en la configuración") || strings.Contains(output.String(), "Server URL") {
		t.Fatalf("inline setup prompts are not localized: %q", output.String())
	}
}

func TestRunInlineSetupDoesNotSaveAfterFailedConnection(t *testing.T) {
	saved := false
	_, err := RunInlineSetup("", "", "", strings.NewReader("https://server.example\ny\nn\n"), &bytes.Buffer{}, func() ([]byte, error) {
		return nil, nil
	}, func(string, string) error {
		return fmt.Errorf("unreachable")
	}, func(string, string, bool, bool) error {
		saved = true
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "Connection failed") || saved {
		t.Fatalf("error=%v saved=%t, want failed test without save", err, saved)
	}
}

func TestSetupConnectionChecksHealthAndOptionalToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept-Language"); got != "es" {
			t.Errorf("Accept-Language = %q, want es", got)
		}
		switch r.URL.Path {
		case "/api/autodiscover":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"name":"casman"}}`))
		case "/api/v1/server/healthz":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"healthy"}`))
		case "/api/v1/server/auth/check":
			if r.Header.Get("Authorization") != "Bearer owner-test-token" {
				http.Error(w, `{"error":"UNAUTHORIZED"}`, http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	input := textinput.New()
	input.SetValue(server.URL)
	token := textinput.New()
	token.SetValue("owner-test-token")
	m := setupModel{serverInput: input, tokenInput: token, apiVersion: "v1", timeout: time.Second, retries: 0, language: "es"}
	command := m.testConnection()
	if result, ok := command().(setupTestResult); !ok || result.err != nil {
		t.Fatalf("testConnection() = %#v", result)
	}
}

func TestSetupModelViewUsesConfiguredLanguage(t *testing.T) {
	server := textinput.New()
	server.Prompt = setupText("es", "server_prompt")
	token := textinput.New()
	token.Prompt = setupText("es", "token_prompt")
	model := setupModel{serverInput: server, tokenInput: token, language: "es", saveConfig: true}
	view := model.View()
	for _, want := range []string{"Configuración del cliente CLI casman", "URL del servidor:", "Token de API:", "Guardar en la configuración", "Establecer como servidor predeterminado", "siguiente campo u opción"} {
		if !strings.Contains(view, want) {
			t.Errorf("Spanish setup view does not contain %q: %q", want, view)
		}
	}
	if strings.Contains(view, "Save to configuration") || strings.Contains(view, "Set as default server") {
		t.Fatalf("Spanish setup view contains English labels: %q", view)
	}
}

func TestSetupModelPersistsOnlyAfterSuccessfulChecks(t *testing.T) {
	server := textinput.New()
	server.SetValue("https://example.test")
	token := textinput.New()
	token.SetValue("owner-test-token")
	var saved string
	m := setupModel{
		serverInput: server,
		tokenInput:  token,
		saveConfig:  true,
		save: func(serverURL, token string, saveConfig, setAsDefault bool) error {
			if !saveConfig || setAsDefault {
				t.Fatalf("save options = (%t,%t), want (true,false)", saveConfig, setAsDefault)
			}
			saved = fmt.Sprintf("%s %s", serverURL, token)
			return nil
		},
	}
	updated, command := m.Update(setupTestResult{err: fmt.Errorf("connection failed")})
	if command != nil {
		t.Fatal("failed connection unexpectedly returned a command")
	}
	failed := updated.(setupModel)
	if saved != "" || failed.complete || !strings.Contains(failed.status, "Connection failed") {
		t.Fatalf("failed setup persisted or completed: saved=%q model=%+v", saved, failed)
	}
	updated, command = failed.Update(setupTestResult{})
	if command == nil || !updated.(setupModel).complete || saved != "https://example.test owner-test-token" || !updated.(setupModel).result.Save {
		t.Fatalf("successful setup: command=%v saved=%q model=%+v", command, saved, updated)
	}
}

func TestSetupModelDoesNotPersistWhenSaveIsUnchecked(t *testing.T) {
	server := textinput.New()
	server.SetValue("https://example.test")
	token := textinput.New()
	var saved bool
	m := setupModel{serverInput: server, tokenInput: token, save: func(string, string, bool, bool) error {
		saved = true
		return nil
	}}
	updated, command := m.Update(setupTestResult{})
	if command == nil || saved || !updated.(setupModel).complete || updated.(setupModel).result.Save {
		t.Fatalf("unchecked setup: command=%v saved=%t model=%+v", command, saved, updated)
	}
}
