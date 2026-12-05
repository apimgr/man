package store

import (
	"path/filepath"
	"testing"
)

func TestLatestMaintenanceTransitionSurvivesUnrelatedEvents(t *testing.T) {
	database := newTestDB(t)
	if err := database.SetAuditLog(filepath.Join(t.TempDir(), "audit.log")); err != nil {
		t.Fatalf("set audit log: %v", err)
	}
	entered := AuditEvent{
		Level: "info", Category: "system", Action: "server.maintenance_entered",
		ActorType: "system", Details: `{"reason":"database_connection","since":"2026-12-02T11:00:00Z"}`, Success: true,
	}
	if err := database.LogAudit(entered); err != nil {
		t.Fatalf("record maintenance entry: %v", err)
	}
	if err := database.LogAudit(AuditEvent{Level: "info", Category: "system", Action: "server.stopped", ActorType: "system", Success: true}); err != nil {
		t.Fatalf("record unrelated event: %v", err)
	}
	transition, err := database.LatestMaintenanceTransition()
	if err != nil {
		t.Fatalf("read latest maintenance transition: %v", err)
	}
	if transition == nil || transition.Action != entered.Action || transition.Timestamp.IsZero() || transition.Reason != "database_connection" {
		t.Fatalf("latest maintenance transition = %#v", transition)
	}
	exited := AuditEvent{
		Level: "info", Category: "system", Action: "server.maintenance_exited",
		ActorType: "system", Details: `{"reason":"database_connection","duration_seconds":90}`, Success: true,
	}
	if err := database.LogAudit(exited); err != nil {
		t.Fatalf("record maintenance exit: %v", err)
	}
	transition, err = database.LatestMaintenanceTransition()
	if err != nil {
		t.Fatalf("read latest maintenance transition after exit: %v", err)
	}
	if transition == nil || transition.Action != exited.Action || transition.Reason != "database_connection" {
		t.Fatalf("latest maintenance transition after exit = %#v", transition)
	}
}
