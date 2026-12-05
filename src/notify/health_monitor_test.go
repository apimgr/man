package notify

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDatabaseProbeThresholdDeduplicationRecoveryAndRedaction(t *testing.T) {
	client := &fakeClient{available: true}
	notifier := NewWithEventPolicy(client, "casman", func() []string { return []string{"admin@example.test"} }, func(name string) bool { return name == "database_error" })
	notifier.SetLanguageResolver(func() string { return "fr" })
	monitor := NewHealthMonitor(notifier)
	start := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	probeErr := errors.New("connect postgres://operator:secret@db.example.test/server?password=topsecret") // trufflehog:ignore
	monitor.DatabaseProbe(start, probeErr, 3, 24*time.Hour)
	monitor.DatabaseProbe(start.Add(time.Minute), probeErr, 3, 24*time.Hour)
	monitor.DatabaseProbe(start.Add(2*time.Minute), probeErr, 3, 24*time.Hour)
	if len(client.sent) != 1 {
		t.Fatalf("threshold notification count = %d, want 1", len(client.sent))
	}
	message := client.sent[0]
	if !strings.Contains(message.Subject, "Problème de connexion") || !strings.Contains(message.Body, "2026-11-30T12:00:00Z") {
		t.Fatalf("database notice is not localized or missing first-failure time: %#v", message)
	}
	if strings.Contains(message.Body, "secret") || strings.Contains(message.Body, "topsecret") || !strings.Contains(message.Body, "xxxxx") {
		t.Fatalf("database notice leaked credentials or failed to redact them: %q", message.Body)
	}
	monitor.DatabaseProbe(start.Add(23*time.Hour), probeErr, 3, 24*time.Hour)
	if len(client.sent) != 1 {
		t.Fatalf("database notification repeated before interval: %d", len(client.sent))
	}
	monitor.DatabaseProbe(start.Add(24*time.Hour+2*time.Minute), probeErr, 3, 24*time.Hour)
	if len(client.sent) != 2 {
		t.Fatalf("database notification did not repeat at interval: %d", len(client.sent))
	}
	monitor.DatabaseProbe(start.Add(25*time.Hour), nil, 3, 24*time.Hour)
	monitor.DatabaseProbe(start.Add(26*time.Hour), probeErr, 3, 24*time.Hour)
	monitor.DatabaseProbe(start.Add(27*time.Hour), probeErr, 3, 24*time.Hour)
	monitor.DatabaseProbe(start.Add(28*time.Hour), probeErr, 3, 24*time.Hour)
	if len(client.sent) != 3 || !strings.Contains(client.sent[2].Body, "2026-12-01T14:00:00Z") {
		t.Fatalf("recovered failure run was not independently notified: %#v", client.sent)
	}
}

func TestDiskUsageDeduplicatesVolumesRepeatsAndRecovers(t *testing.T) {
	client := &fakeClient{available: true}
	notifier := NewWithEventPolicy(client, "casman", func() []string { return []string{"admin@example.test"} }, func(name string) bool { return name == "disk_low" })
	notifier.SetLanguageResolver(func() string { return "de" })
	monitor := NewHealthMonitor(notifier)
	start := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	volumes := []DiskVolumeUsage{
		{Key: "device-1", Path: "/data", UsedPercent: 90, FreeBytes: 1024, ThresholdPercent: 85},
		{Key: "device-1", Path: "/logs", UsedPercent: 95, FreeBytes: 512, ThresholdPercent: 85},
	}
	monitor.DiskUsage(start, volumes, 24*time.Hour)
	if len(client.sent) != 1 || !strings.Contains(client.sent[0].Subject, "Wenig Speicherplatz") || !strings.Contains(client.sent[0].Body, "/data") || strings.Contains(client.sent[0].Body, "/logs") {
		t.Fatalf("volume warning was not deduplicated or localized: %#v", client.sent)
	}
	monitor.DiskUsage(start.Add(time.Hour), volumes, 24*time.Hour)
	if len(client.sent) != 1 {
		t.Fatalf("disk notification repeated before interval: %d", len(client.sent))
	}
	monitor.DiskUsage(start.Add(24*time.Hour), volumes, 24*time.Hour)
	if len(client.sent) != 2 {
		t.Fatalf("disk notification did not repeat at interval: %d", len(client.sent))
	}
	recovered := []DiskVolumeUsage{{Key: "device-1", Path: "/data", UsedPercent: 79, FreeBytes: 1 << 20, ThresholdPercent: 85}}
	monitor.DiskUsage(start.Add(25*time.Hour), recovered, 24*time.Hour)
	monitor.DiskUsage(start.Add(26*time.Hour), volumes, 24*time.Hour)
	if len(client.sent) != 3 {
		t.Fatalf("recovered volume was not re-notified on a new crossing: %d", len(client.sent))
	}
}
