package core

import (
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

type Device struct {
	ID       string    `db:"id"`
	Name     string    `db:"name"`
	Platform string    `db:"platform"`
	Status   string    `db:"status"`
	Meta     string    `db:"meta"`
	LastSeen time.Time `db:"last_seen"`
}

type TaskResult struct {
	TaskID    string        `db:"task_id"`
	Output    string        `db:"output"`
	Status    string        `db:"status"`
	Duration  time.Duration `db:"duration"`
	CreatedAt time.Time     `db:"created_at"`
}

type Store struct {
	db *sqlx.DB
}

func NewStore(dsn string) (*Store, error) {
	db, err := sqlx.Open("sqlite", sqliteDSN(dsn))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func sqliteDSN(dsn string) string {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" || trimmed == ":memory:" || strings.HasPrefix(trimmed, "file:") {
		return dsn
	}
	if !filepath.IsAbs(trimmed) {
		return dsn
	}
	return (&url.URL{Scheme: "file", Path: trimmed}).String()
}

func (s *Store) SaveDevice(d Device) error {
	_, err := s.db.NamedExec(`INSERT OR REPLACE INTO devices (id, name, platform, status, meta, last_seen)
		VALUES (:id, :name, :platform, :status, :meta, :last_seen)`, d)
	return err
}

func (s *Store) GetDevice(id string) (Device, error) {
	var d Device
	err := s.db.Get(&d, "SELECT * FROM devices WHERE id = ?", id)
	return d, err
}

func (s *Store) ListDevices() ([]Device, error) {
	var devices []Device
	err := s.db.Select(&devices, "SELECT * FROM devices ORDER BY last_seen DESC")
	return devices, err
}

func (s *Store) SaveTaskResult(r TaskResult) error {
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now()
	}
	_, err := s.db.NamedExec(`INSERT OR REPLACE INTO task_results
		(task_id, output, status, duration, created_at)
		VALUES (:task_id, :output, :status, :duration, :created_at)`, r)
	return err
}

func (s *Store) ListTaskResults(limit int) ([]TaskResult, error) {
	var results []TaskResult
	err := s.db.Select(&results, "SELECT * FROM task_results ORDER BY created_at DESC LIMIT ?", limit)
	return results, err
}

func (s *Store) DeleteTaskResult(taskID string) (bool, error) {
	res, err := s.db.Exec("DELETE FROM task_results WHERE task_id = ?", taskID)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func migrate(db *sqlx.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS devices (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		platform TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'offline',
		meta TEXT DEFAULT '{}',
		last_seen DATETIME
	);
	CREATE TABLE IF NOT EXISTS task_results (
		task_id TEXT PRIMARY KEY,
		output TEXT,
		status TEXT NOT NULL,
		duration INTEGER,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE INDEX IF NOT EXISTS idx_task_results_created_at ON task_results(created_at DESC);
	CREATE TABLE IF NOT EXISTS workflows (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		status TEXT NOT NULL,
		payload TEXT NOT NULL,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_workflows_updated_at ON workflows(updated_at DESC);
	CREATE TABLE IF NOT EXISTS workflow_runs (
		id TEXT PRIMARY KEY,
		workflow_id TEXT NOT NULL,
		status TEXT NOT NULL,
		payload TEXT NOT NULL,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_workflow_runs_workflow_updated_at ON workflow_runs(workflow_id, updated_at DESC);
	CREATE INDEX IF NOT EXISTS idx_workflow_runs_updated_at ON workflow_runs(updated_at DESC);`
	_, err := db.Exec(schema)
	return err
}
