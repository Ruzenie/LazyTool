package core

import (
	"database/sql"
	"errors"
	"time"
)

type WorkflowRunRecord struct {
	ID         string    `db:"id"`
	WorkflowID string    `db:"workflow_id"`
	Status     string    `db:"status"`
	Payload    string    `db:"payload"`
	CreatedAt  time.Time `db:"created_at"`
	UpdatedAt  time.Time `db:"updated_at"`
}

func (s *Store) SaveWorkflowRunRecord(record WorkflowRunRecord) error {
	_, err := s.db.NamedExec(`INSERT OR REPLACE INTO workflow_runs
		(id, workflow_id, status, payload, created_at, updated_at)
		VALUES (:id, :workflow_id, :status, :payload, :created_at, :updated_at)`, record)
	return err
}

func (s *Store) GetWorkflowRunRecord(id string) (WorkflowRunRecord, bool, error) {
	var record WorkflowRunRecord
	err := s.db.Get(&record, "SELECT * FROM workflow_runs WHERE id = ?", id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return WorkflowRunRecord{}, false, nil
		}
		return WorkflowRunRecord{}, false, err
	}
	return record, true, nil
}

func (s *Store) ListWorkflowRunRecords(workflowID string) ([]WorkflowRunRecord, error) {
	var records []WorkflowRunRecord
	err := s.db.Select(&records, "SELECT * FROM workflow_runs WHERE workflow_id = ? ORDER BY updated_at DESC, id DESC", workflowID)
	return records, err
}

func (s *Store) ListAllWorkflowRunRecords() ([]WorkflowRunRecord, error) {
	var records []WorkflowRunRecord
	err := s.db.Select(&records, "SELECT * FROM workflow_runs ORDER BY updated_at DESC, id DESC")
	return records, err
}
