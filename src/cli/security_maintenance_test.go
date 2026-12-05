package cli

import (
	"testing"
	"time"

	"github.com/casapps/casman/src/common/i18n"
)

func TestMaintenanceTimestampUsesLocalizedDisplayFormat(t *testing.T) {
	value := "2026-01-05T14:03:07Z"
	for _, locale := range i18n.Languages() {
		t.Run(locale.Code, func(t *testing.T) {
			formatted := maintenanceTimestamp(value, locale.Code)
			if formatted == value || formatted == "" {
				t.Fatalf("timestamp was not formatted for display: %q", formatted)
			}
			parsed, err := time.Parse(time.RFC3339Nano, value)
			if err != nil {
				t.Fatal(err)
			}
			if want := i18n.FormatTimeInZone(parsed, locale.Code, time.Local.String()); formatted != want {
				t.Fatalf("timestamp = %q, want local-zone format %q", formatted, want)
			}
		})
	}
	if formatted := maintenanceTimestamp("invalid", "en"); formatted != "—" {
		t.Fatalf("invalid timestamp = %q, want em dash", formatted)
	}
}
