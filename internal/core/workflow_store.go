package core

import (
	"database/sql"
	"errors"
	"time"
)

type WorkflowRecord struct {
	ID        string    `db:"id"`
	Name      string    `db:"name"`
	Status    string    `db:"status"`
	Payload   string    `db:"payload"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

func (s *Store) SaveWorkflowRecord(record WorkflowRecord) error {
	_, err := s.db.NamedExec(`INSERT OR REPLACE INTO workflows
		(id, name, status, payload, created_at, updated_at)
		VALUES (:id, :name, :status, :payload, :created_at, :updated_at)`, record)
	return err
}

func (s *Store) ListWorkflowRecords() ([]WorkflowRecord, error) {
	var records []WorkflowRecord
	err := s.db.Select(&records, "SELECT * FROM workflows ORDER BY updated_at DESC")
	return records, err
}

func (s *Store) GetWorkflowRecord(id string) (WorkflowRecord, bool, error) {
	var record WorkflowRecord
	err := s.db.Get(&record, "SELECT * FROM workflows WHERE id = ?", id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return WorkflowRecord{}, false, nil
		}
		return WorkflowRecord{}, false, err
	}
	return record, true, nil
}

func (s *Store) DeleteWorkflowRecord(id string) (bool, error) {
	res, err := s.db.Exec("DELETE FROM workflows WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}
