package cli

import (
	"strings"
	"testing"
)

func TestUpdateMaintenanceMessagesUseAllLocales(t *testing.T) {
	for _, test := range []struct {
		language string
		want     string
	}{
		{language: "en", want: "latest version"},
		{language: "es", want: "versión más reciente"},
		{language: "fr", want: "dernière version"},
		{language: "de", want: "neueste Version"},
		{language: "it", want: "versione più recente"},
		{language: "ar", want: "أحدث إصدار"},
	} {
		if got := updateMaintenanceText(test.language, "up_to_date", nil); !strings.Contains(got, test.want) {
			t.Errorf("update status for %s = %q, want %q", test.language, got, test.want)
		}
	}
	got := updateMaintenanceText("es", "install_hint", map[string]string{"binary": "casman"})
	if !strings.Contains(got, "casman --update yes") || strings.Contains(got, "{binary}") {
		t.Fatalf("Spanish update hint did not render the binary: %q", got)
	}
}
