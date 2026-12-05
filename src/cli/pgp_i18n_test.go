package cli

import (
	"strings"
	"testing"
)

func TestPGPMaintenanceMessagesUseAllLocales(t *testing.T) {
	for _, test := range []struct {
		language string
		want     string
	}{
		{language: "en", want: "Import rejected"},
		{language: "es", want: "Importación rechazada"},
		{language: "fr", want: "Importation refusée"},
		{language: "de", want: "Import abgelehnt"},
		{language: "it", want: "Importazione rifiutata"},
		{language: "ar", want: "رُفض الاستيراد"},
	} {
		if got := pgpMaintenanceText(test.language, "same_fingerprint_mismatch", nil); !strings.Contains(got, test.want) {
			t.Errorf("PGP import warning for %s = %q, want %q", test.language, got, test.want)
		}
	}
	got := pgpMaintenanceText("es", "rotated", map[string]string{"fingerprint": "0123456789ABCDEF"})
	if !strings.Contains(got, "0123456789ABCDEF") || strings.Contains(got, "{fingerprint}") {
		t.Fatalf("Spanish PGP rotation message did not render the fingerprint: %q", got)
	}
	for _, language := range []string{"en", "es", "fr", "de", "it", "ar"} {
		if got := pgpMaintenanceText(language, "delete_warning", nil); strings.TrimSpace(got) == "" {
			t.Errorf("delete warning is empty for %s", language)
		}
	}
}
