package search

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

type Store struct {
	db *sqlx.DB
}

func NewStore(dsn string) (*Store, error) {
	db, err := sqlx.Open("sqlite", dsn)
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

func (s *Store) Close() error {
	return s.db.Close()
}

func migrate(db *sqlx.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS search_sources (
		id TEXT PRIMARY KEY,
		type TEXT NOT NULL,
		title TEXT NOT NULL,
		path TEXT DEFAULT '',
		enabled BOOLEAN NOT NULL DEFAULT 1,
		last_indexed_at DATETIME,
		status TEXT NOT NULL DEFAULT 'idle',
		error TEXT DEFAULT ''
	);
	CREATE TABLE IF NOT EXISTS search_documents (
		id TEXT PRIMARY KEY,
		source_id TEXT NOT NULL,
		uri TEXT NOT NULL,
		title TEXT NOT NULL,
		content_hash TEXT NOT NULL,
		modified_at DATETIME NOT NULL,
		metadata TEXT DEFAULT '',
		FOREIGN KEY(source_id) REFERENCES search_sources(id) ON DELETE CASCADE
	);
	CREATE INDEX IF NOT EXISTS idx_search_documents_source_uri ON search_documents(source_id, uri);
	CREATE TABLE IF NOT EXISTS search_chunks (
		id TEXT PRIMARY KEY,
		document_id TEXT NOT NULL,
		ordinal INTEGER NOT NULL,
		heading TEXT DEFAULT '',
		text TEXT NOT NULL,
		FOREIGN KEY(document_id) REFERENCES search_documents(id) ON DELETE CASCADE
	);
	CREATE VIRTUAL TABLE IF NOT EXISTS search_chunks_fts USING fts5(
		chunk_id UNINDEXED,
		title,
		heading,
		body,
		tokenize = 'unicode61'
	);
	CREATE TABLE IF NOT EXISTS search_query_logs (
		id TEXT PRIMARY KEY,
		query TEXT NOT NULL,
		top_results TEXT DEFAULT '',
		latency_ms INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS search_feedback (
		id TEXT PRIMARY KEY,
		query_log_id TEXT NOT NULL,
		citation_id TEXT DEFAULT '',
		rating TEXT NOT NULL,
		note TEXT DEFAULT '',
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);`
	_, err := db.Exec(schema)
	return err
}

func (s *Store) UpsertSource(source Source) error {
	if source.ID == "" {
		source.ID = stableID(string(source.Type), source.Path, source.Title)
	}
	if source.Status == "" {
		source.Status = SourceStatusIdle
	}
	_, err := s.db.NamedExec(`INSERT OR REPLACE INTO search_sources
		(id, type, title, path, enabled, last_indexed_at, status, error)
		VALUES (:id, :type, :title, :path, :enabled, :last_indexed_at, :status, :error)`, source)
	return err
}

func (s *Store) ListSources() ([]Source, error) {
	var sources []Source
	err := s.db.Select(&sources, `SELECT * FROM search_sources ORDER BY type, title`)
	return sources, err
}

func (s *Store) GetSource(id string) (Source, bool, error) {
	var source Source
	err := s.db.Get(&source, `SELECT * FROM search_sources WHERE id = ?`, id)
	if err == sql.ErrNoRows {
		return Source{}, false, nil
	}
	return source, err == nil, err
}

func (s *Store) DeleteSource(id string) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM search_sources WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	return affected > 0, err
}

func (s *Store) DocumentBySourceURI(sourceID, uri string) (Document, bool, error) {
	var document Document
	err := s.db.Get(&document, `SELECT * FROM search_documents WHERE source_id = ? AND uri = ?`, sourceID, uri)
	if err == sql.ErrNoRows {
		return Document{}, false, nil
	}
	return document, err == nil, err
}

func (s *Store) ReplaceDocument(document Document, chunks []Chunk) error {
	tx, err := s.db.BeginTxx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.NamedExec(`INSERT OR REPLACE INTO search_documents
		(id, source_id, uri, title, content_hash, modified_at, metadata)
		VALUES (:id, :source_id, :uri, :title, :content_hash, :modified_at, :metadata)`, document); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM search_chunks_fts WHERE chunk_id IN (SELECT id FROM search_chunks WHERE document_id = ?)`, document.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM search_chunks WHERE document_id = ?`, document.ID); err != nil {
		return err
	}
	for _, chunk := range chunks {
		if _, err := tx.NamedExec(`INSERT INTO search_chunks (id, document_id, ordinal, heading, text)
			VALUES (:id, :document_id, :ordinal, :heading, :text)`, chunk); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO search_chunks_fts (chunk_id, title, heading, body)
			VALUES (?, ?, ?, ?)`, chunk.ID, document.Title, chunk.Heading, chunk.Text); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Query(ctx context.Context, req QueryRequest) (QueryResponse, error) {
	start := time.Now()
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return QueryResponse{}, nil
	}
	limit := req.Limit
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	match := ftsQuery(query)
	rows, err := s.db.QueryxContext(ctx, `
		SELECT c.id AS chunk_id, d.id AS document_id, d.source_id, d.title, d.uri,
		       c.heading, snippet(search_chunks_fts, 3, '', '', '...', 24) AS snippet,
		       bm25(search_chunks_fts) AS score, d.modified_at AS updated_at, c.text AS text
		FROM search_chunks_fts
		JOIN search_chunks c ON c.id = search_chunks_fts.chunk_id
		JOIN search_documents d ON d.id = c.document_id
		JOIN search_sources s ON s.id = d.source_id
		WHERE search_chunks_fts MATCH ? AND s.enabled = 1
		ORDER BY score ASC
		LIMIT ?`, match, limit)
	if err != nil {
		return QueryResponse{}, err
	}
	defer rows.Close()

	type queryRow struct {
		Hit
		Text string `db:"text"`
	}
	hits := []Hit{}
	media := []MediaResult{}
	for rows.Next() {
		var row queryRow
		if err := rows.StructScan(&row); err != nil {
			return QueryResponse{}, err
		}
		hit := row.Hit
		hit.CitationID = stableID(hit.SourceID, hit.DocumentID, hit.ChunkID)
		hits = append(hits, hit)
		media = append(media, ExtractMedia(row.Text, hit.Title, hit.URI, hit.CitationID)...)
	}
	if err := rows.Err(); err != nil {
		return QueryResponse{}, err
	}
	if len(hits) == 0 {
		fallbackHits, fallbackMedia, err := s.queryLikeFallback(ctx, query, limit)
		if err != nil {
			return QueryResponse{}, err
		}
		hits = fallbackHits
		media = fallbackMedia
	}
	return QueryResponse{Hits: hits, Media: media, LatencyMS: time.Since(start).Milliseconds()}, nil
}

func (s *Store) queryLikeFallback(ctx context.Context, query string, limit int) ([]Hit, []MediaResult, error) {
	terms := fallbackTerms(query)
	if len(terms) == 0 {
		return nil, nil, nil
	}
	clauses := make([]string, 0, len(terms))
	args := make([]any, 0, len(terms)+1)
	for _, term := range terms {
		clauses = append(clauses, "c.text LIKE ?")
		args = append(args, "%"+term+"%")
	}
	args = append(args, limit)
	rows, err := s.db.QueryxContext(ctx, `
		SELECT c.id AS chunk_id, d.id AS document_id, d.source_id, d.title, d.uri,
		       c.heading, substr(c.text, 1, 220) AS snippet,
		       0.0 AS score, d.modified_at AS updated_at, c.text AS text
		FROM search_chunks c
		JOIN search_documents d ON d.id = c.document_id
		JOIN search_sources s ON s.id = d.source_id
		WHERE (`+strings.Join(clauses, " OR ")+`) AND s.enabled = 1
		ORDER BY d.modified_at DESC
		LIMIT ?`, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	type queryRow struct {
		Hit
		Text string `db:"text"`
	}
	hits := []Hit{}
	media := []MediaResult{}
	for rows.Next() {
		var row queryRow
		if err := rows.StructScan(&row); err != nil {
			return nil, nil, err
		}
		hit := row.Hit
		hit.CitationID = stableID(hit.SourceID, hit.DocumentID, hit.ChunkID)
		hits = append(hits, hit)
		media = append(media, ExtractMedia(row.Text, hit.Title, hit.URI, hit.CitationID)...)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return hits, media, nil
}

func fallbackTerms(query string) []string {
	stopWords := map[string]bool{
		"搜索": true, "查找": true, "查询": true, "查一下": true, "找一下": true,
		"search": true, "find": true, "lookup": true,
	}
	seen := map[string]bool{}
	terms := []string{}
	for _, field := range strings.Fields(strings.TrimSpace(query)) {
		term := strings.TrimSpace(field)
		if term == "" || stopWords[strings.ToLower(term)] || seen[term] {
			continue
		}
		seen[term] = true
		terms = append(terms, term)
	}
	if len(terms) == 0 {
		trimmed := strings.TrimSpace(query)
		if trimmed != "" && !stopWords[strings.ToLower(trimmed)] {
			terms = append(terms, trimmed)
		}
	}
	return terms
}

func (s *Store) RecordFeedback(feedback Feedback) (Feedback, error) {
	feedback.QueryLogID = strings.TrimSpace(feedback.QueryLogID)
	feedback.CitationID = strings.TrimSpace(feedback.CitationID)
	feedback.Rating = strings.TrimSpace(feedback.Rating)
	feedback.Note = strings.TrimSpace(feedback.Note)
	if feedback.ID == "" {
		feedback.ID = stableID(feedback.QueryLogID, feedback.CitationID, feedback.Rating, feedback.Note, time.Now().UTC().String())
	}
	if feedback.CreatedAt.IsZero() {
		feedback.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.NamedExec(`INSERT INTO search_feedback
		(id, query_log_id, citation_id, rating, note, created_at)
		VALUES (:id, :query_log_id, :citation_id, :rating, :note, :created_at)`, feedback)
	return feedback, err
}

func ftsQuery(query string) string {
	fields := strings.Fields(strings.TrimSpace(query))
	if len(fields) == 0 {
		return query
	}
	escaped := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.ReplaceAll(field, `"`, `""`)
		escaped = append(escaped, fmt.Sprintf(`"%s"`, field))
	}
	return strings.Join(escaped, " OR ")
}

func stableID(parts ...string) string {
	h := sha1.New()
	for _, part := range parts {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}
