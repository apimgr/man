package store

import (
	"database/sql"
	"encoding/json"
	"time"
)

// MaintenanceTransition is the most recent persisted maintenance state change.
type MaintenanceTransition struct {
	Action    string
	Timestamp time.Time
	Reason    string
}

// LatestMaintenanceTransition returns the newest persisted maintenance entry
// or exit, even when unrelated audit events were recorded afterward.
func (db *DB) LatestMaintenanceTransition() (*MaintenanceTransition, error) {
	rows, err := db.Query(`
		SELECT action, timestamp, details
		FROM audit_log
		WHERE action IN ('server.maintenance_entered', 'server.maintenance_exited')
		ORDER BY id DESC
		LIMIT 1
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return nil, rows.Err()
	}
	transition := &MaintenanceTransition{}
	var timestamp int64
	var details sql.NullString
	if err := rows.Scan(&transition.Action, &timestamp, &details); err != nil {
		return nil, err
	}
	transition.Timestamp = time.Unix(timestamp, 0).UTC()
	var metadata struct {
		Reason string `json:"reason"`
	}
	if details.Valid && json.Unmarshal([]byte(details.String), &metadata) == nil {
		transition.Reason = metadata.Reason
	}
	return transition, nil
}
