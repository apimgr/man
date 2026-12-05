package cli

import (
	"strings"
	"testing"
)

func TestStartupMessagesUseAllLocales(t *testing.T) {
	for _, test := range []struct {
		language string
		want     string
	}{
		{language: "en", want: "Error: startup preparation"},
		{language: "es", want: "Error al preparar el inicio"},
		{language: "fr", want: "Erreur lors de la préparation du démarrage"},
		{language: "de", want: "Fehler bei der Startvorbereitung"},
		{language: "it", want: "Errore durante la preparazione dell’avvio"},
		{language: "ar", want: "خطأ في إعداد بدء التشغيل"},
	} {
		got := startupText(test.language, "startup_prepare_failed", map[string]string{"error": "bind failed"})
		if !strings.Contains(got, test.want) || !strings.Contains(got, "bind failed") || strings.Contains(got, "{error}") {
			t.Errorf("startup error for %s = %q", test.language, got)
		}
	}
}

func TestStartupLogMessagesUseAllLocales(t *testing.T) {
	for _, test := range []struct {
		language string
		want     string
	}{
		{language: "en", want: "Server starting, version 1.2.3"},
		{language: "es", want: "Iniciando el servidor, versión 1.2.3"},
		{language: "fr", want: "Démarrage du serveur, version 1.2.3"},
		{language: "de", want: "Serverstart, Version 1.2.3"},
		{language: "it", want: "Avvio del server, versione 1.2.3"},
		{language: "ar", want: "بدء تشغيل الخادم، الإصدار 1.2.3"},
	} {
		got := startupText(test.language, "server_starting", map[string]string{"version": "1.2.3"})
		if got != test.want {
			t.Errorf("startup log for %s = %q, want %q", test.language, got, test.want)
		}
	}
}

func TestPrivilegeDropMessageUsesAllLocales(t *testing.T) {
	for _, language := range []string{"en", "es", "fr", "de", "it", "ar"} {
		got := startupText(language, "privileges_dropped", map[string]string{
			"account": "casman",
			"uid":     "1001",
			"gid":     "1001",
		})
		for _, value := range []string{"casman", "uid=1001", "gid=1001"} {
			if !strings.Contains(got, value) {
				t.Errorf("privilege message for %s = %q, missing %q", language, got, value)
			}
		}
		if strings.Contains(got, "{account}") || strings.Contains(got, "{uid}") || strings.Contains(got, "{gid}") {
			t.Errorf("privilege message for %s contains an unresolved placeholder: %q", language, got)
		}
	}
}

func TestSecretMaintenanceMessagesUseAllLocales(t *testing.T) {
	for _, language := range []string{"en", "es", "fr", "de", "it", "ar"} {
		got := secretMaintenanceText(language, "rotated", map[string]string{"name": "installation_secret"})
		if !strings.Contains(got, "installation_secret") || strings.Contains(got, "{name}") || strings.Contains(got, "secret_maintenance.rotated") {
			t.Errorf("secret maintenance message for %s = %q", language, got)
		}
	}
	if got := secretMaintenanceText("es", "authorization_failed", nil); !strings.Contains(got, "Falló la autorización") {
		t.Fatalf("Spanish secret-rotation authorization error = %q", got)
	}
}

func TestMaintenanceWarningsUseAllLocales(t *testing.T) {
	for _, language := range []string{"en", "es", "fr", "de", "it", "ar"} {
		startup := startupText(language, "maintenance_unknown_command", map[string]string{"command": "invalid"})
		if !strings.Contains(startup, "invalid") || strings.Contains(startup, "{command}") {
			t.Errorf("maintenance command warning for %s = %q", language, startup)
		}
		update := updateMaintenanceText(language, "usage", nil)
		if !strings.Contains(update, "--maintenance update") {
			t.Errorf("update usage for %s = %q", language, update)
		}
		pgp := pgpMaintenanceText(language, "publish_deferred", map[string]string{"error": "offline"})
		if !strings.Contains(pgp, "offline") || strings.Contains(pgp, "{error}") {
			t.Errorf("PGP publication warning for %s = %q", language, pgp)
		}
		backup := backupMaintenanceText(language, "audit_event_failed", map[string]string{"action": "backup.created", "error": "disk full"})
		if !strings.Contains(backup, "backup.created") || !strings.Contains(backup, "disk full") {
			t.Errorf("backup audit warning for %s = %q", language, backup)
		}
	}
}
