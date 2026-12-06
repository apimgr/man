package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// FormSubmission is the durable outcome of one browser form submission.
type FormSubmission struct {
	Target    string
	State     string
	Status    int
	Headers   string
	Body      []byte
	CreatedAt int64
	UpdatedAt int64
}

// ReserveFormSubmission claims a signed form ID for one session and target.
func (db *DB) ReserveFormSubmission(ctx context.Context, sessionHash, submitID, target string, now time.Time) (FormSubmission, bool, error) {
	var submission FormSubmission
	created := false
	err := db.Write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO form_submit_results(session_hash,submit_id,target,state,created_at,updated_at) VALUES(?,?,?,'in_flight',?,?)`, sessionHash, submitID, target, now.UTC().Unix(), now.UTC().Unix())
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return err
		}
		created = rows == 1
		return tx.QueryRowContext(ctx, `SELECT target,state,status,headers,body,created_at,updated_at FROM form_submit_results WHERE session_hash=? AND submit_id=?`, sessionHash, submitID).Scan(&submission.Target, &submission.State, &submission.Status, &submission.Headers, &submission.Body, &submission.CreatedAt, &submission.UpdatedAt)
	})
	if err != nil {
		return FormSubmission{}, false, err
	}
	return submission, created, nil
}

// GetFormSubmission reads the durable status of a previously claimed form ID.
func (db *DB) GetFormSubmission(ctx context.Context, sessionHash, submitID string) (FormSubmission, error) {
	var submission FormSubmission
	err := db.Read(ctx, func(ctx context.Context, conn *sql.DB) error {
		return conn.QueryRowContext(ctx, `SELECT target,state,status,headers,body,created_at,updated_at FROM form_submit_results WHERE session_hash=? AND submit_id=?`, sessionHash, submitID).Scan(&submission.Target, &submission.State, &submission.Status, &submission.Headers, &submission.Body, &submission.CreatedAt, &submission.UpdatedAt)
	})
	return submission, err
}

// CompleteFormSubmission saves a response only while its reservation is active.
func (db *DB) CompleteFormSubmission(ctx context.Context, sessionHash, submitID string, status int, headers string, body []byte, now time.Time) error {
	result, err := db.ExecContext(ctx, `UPDATE form_submit_results SET state='complete',status=?,headers=?,body=?,updated_at=? WHERE session_hash=? AND submit_id=? AND state='in_flight'`, status, headers, body, now.UTC().Unix(), sessionHash, submitID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return fmt.Errorf("form submission reservation disappeared before completion: %w", sql.ErrNoRows)
	}
	return nil
}

// DeleteExpiredFormSubmissions purges records that have passed the signed-ID lifetime.
func (db *DB) DeleteExpiredFormSubmissions(ctx context.Context, before time.Time) (int64, error) {
	result, err := db.ExecContext(ctx, `DELETE FROM form_submit_results WHERE created_at<?`, before.UTC().Unix())
	if err != nil {
		return 0, err
	}
	deleted, err := result.RowsAffected()
	return deleted, err
}
