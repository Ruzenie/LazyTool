package results

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

type Store struct {
	db *sqlx.DB
}

func NewStore(dsn string) (*Store, error) {
	db, err := sqlx.Open("sqlite", sqliteDSN(dsn))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		db.Close()
		return nil, err
	}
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

func (s *Store) Close() error {
	return s.db.Close()
}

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

func migrate(db *sqlx.DB) error {
	_, err := db.Exec(`
	CREATE TABLE IF NOT EXISTS result_records (
		id TEXT PRIMARY KEY,
		type TEXT NOT NULL,
		title TEXT NOT NULL,
		content TEXT NOT NULL,
		summary TEXT DEFAULT '',
		source_type TEXT NOT NULL,
		source_id TEXT DEFAULT '',
		node_id TEXT DEFAULT '',
		run_id TEXT DEFAULT '',
		metadata TEXT DEFAULT '{}',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_result_records_source ON result_records(source_type, source_id);
	CREATE INDEX IF NOT EXISTS idx_result_records_type ON result_records(type);
	CREATE INDEX IF NOT EXISTS idx_result_records_created_at ON result_records(created_at DESC);`)
	return err
}

func nowUTC() time.Time {
	return time.Now().UTC()
}

func (s *Store) Create(ctx context.Context, req CreateRequest) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	req.Type = OutputType(strings.TrimSpace(string(req.Type)))
	req.Title = strings.TrimSpace(req.Title)
	req.SourceType = SourceType(strings.TrimSpace(string(req.SourceType)))
	req.SourceID = strings.TrimSpace(req.SourceID)
	req.NodeID = strings.TrimSpace(req.NodeID)
	req.RunID = strings.TrimSpace(req.RunID)
	if req.Type == "" {
		return Record{}, errors.New("result type is required")
	}
	if req.Type != OutputTypeText && req.Type != OutputTypeReport && req.Type != OutputTypeJSON {
		return Record{}, fmt.Errorf("unsupported result type: %s", req.Type)
	}
	if req.SourceType == "" {
		return Record{}, errors.New("source type is required")
	}
	if strings.TrimSpace(req.Content) == "" {
		return Record{}, errors.New("content is required")
	}
	if req.Title == "" {
		req.Title = defaultTitle(req)
	}
	now := nowUTC()
	if !req.CreatedAt.IsZero() {
		now = req.CreatedAt.UTC()
	}
	metadata := cloneMetadata(req.Metadata)
	rawMetadata, err := json.Marshal(metadata)
	if err != nil {
		return Record{}, err
	}
	id := stableID("result", string(req.SourceType), req.SourceID, req.RunID, req.NodeID, string(req.Type), req.Title, req.Content)
	row := recordRow{
		ID:         id,
		Type:       req.Type,
		Title:      req.Title,
		Content:    req.Content,
		Summary:    strings.TrimSpace(req.Summary),
		SourceType: req.SourceType,
		SourceID:   req.SourceID,
		NodeID:     req.NodeID,
		RunID:      req.RunID,
		Metadata:   string(rawMetadata),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	_, err = s.db.NamedExecContext(ctx, `INSERT INTO result_records
		(id, type, title, content, summary, source_type, source_id, node_id, run_id, metadata, created_at, updated_at)
		VALUES (:id, :type, :title, :content, :summary, :source_type, :source_id, :node_id, :run_id, :metadata, :created_at, :updated_at)
		ON CONFLICT(id) DO UPDATE SET
			type=excluded.type,
			title=excluded.title,
			content=excluded.content,
			summary=excluded.summary,
			source_type=excluded.source_type,
			source_id=excluded.source_id,
			node_id=excluded.node_id,
			run_id=excluded.run_id,
			metadata=excluded.metadata,
			created_at=result_records.created_at,
			updated_at=excluded.updated_at`, row)
	if err != nil {
		return Record{}, err
	}
	return s.Get(ctx, id)
}

func (s *Store) Get(ctx context.Context, id string) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	var row recordRow
	err := s.db.GetContext(ctx, &row, `SELECT * FROM result_records WHERE id = ?`, strings.TrimSpace(id))
	if errors.Is(err, sql.ErrNoRows) {
		return Record{}, ErrResultNotFound
	}
	if err != nil {
		return Record{}, err
	}
	return row.record()
}

func (s *Store) List(ctx context.Context, filters Filters) (ListResponse, error) {
	if err := ctx.Err(); err != nil {
		return ListResponse{}, err
	}
	limit := filters.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := filters.Offset
	if offset < 0 {
		offset = 0
	}
	where, args := filterSQL(filters)
	var total int
	if err := s.db.GetContext(ctx, &total, `SELECT COUNT(*) FROM result_records`+where, args...); err != nil {
		return ListResponse{}, err
	}
	rows := []recordRow{}
	args = append(args, limit, offset)
	if err := s.db.SelectContext(ctx, &rows, `SELECT * FROM result_records`+where+` ORDER BY created_at DESC, updated_at DESC LIMIT ? OFFSET ?`, args...); err != nil {
		return ListResponse{}, err
	}
	records := make([]Record, 0, len(rows))
	for _, row := range rows {
		record, err := row.record()
		if err != nil {
			return ListResponse{}, err
		}
		records = append(records, record)
	}
	return ListResponse{Records: records, Total: total, Limit: limit, Offset: offset}, nil
}

func filterSQL(filters Filters) (string, []any) {
	var clauses []string
	var args []any
	if filters.Type != "" {
		clauses = append(clauses, "type = ?")
		args = append(args, filters.Type)
	}
	if filters.SourceType != "" {
		clauses = append(clauses, "source_type = ?")
		args = append(args, filters.SourceType)
	}
	if filters.SourceID != "" {
		clauses = append(clauses, "source_id = ?")
		args = append(args, strings.TrimSpace(filters.SourceID))
	}
	if strings.TrimSpace(filters.Query) != "" {
		clauses = append(clauses, "(title LIKE ? OR summary LIKE ? OR content LIKE ?)")
		like := "%" + strings.TrimSpace(filters.Query) + "%"
		args = append(args, like, like, like)
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func (row recordRow) record() (Record, error) {
	metadata := map[string]string{}
	if strings.TrimSpace(row.Metadata) != "" {
		if err := json.Unmarshal([]byte(row.Metadata), &metadata); err != nil {
			return Record{}, err
		}
	}
	return Record{
		ID:         row.ID,
		Type:       row.Type,
		Title:      row.Title,
		Content:    row.Content,
		Summary:    row.Summary,
		SourceType: row.SourceType,
		SourceID:   row.SourceID,
		NodeID:     row.NodeID,
		RunID:      row.RunID,
		Metadata:   metadata,
		CreatedAt:  row.CreatedAt,
		UpdatedAt:  row.UpdatedAt,
	}, nil
}

func defaultTitle(req CreateRequest) string {
	switch req.Type {
	case OutputTypeReport:
		return "Generated report"
	case OutputTypeJSON:
		return "Generated JSON"
	default:
		return "Generated text"
	}
}

func stableID(parts ...string) string {
	hash := sha1.New()
	for _, part := range parts {
		hash.Write([]byte(part))
		hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func cloneMetadata(metadata map[string]string) map[string]string {
	clone := make(map[string]string, len(metadata))
	for key, value := range metadata {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		clone[key] = value
	}
	return clone
}
