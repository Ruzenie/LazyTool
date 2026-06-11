package search

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

type Store struct {
	db *sqlx.DB
}

// storeTxTimeout bounds how long a write transaction may block on the single
// SQLite connection before it is abandoned, so a stuck lock can't wedge an
// indexing run indefinitely.
const storeTxTimeout = 30 * time.Second

// deleteBatchSize caps how many document IDs go into a single IN (...) clause so
// large pruning runs stay under SQLite's bound-parameter limit.
const deleteBatchSize = 400

// storeTxContext derives a write-transaction context with a default timeout,
// honouring an already-cancelled or already-deadlined parent.
func storeTxContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); ok {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, storeTxTimeout)
}

func chunkStrings(values []string, size int) [][]string {
	if size <= 0 {
		size = len(values)
	}
	batches := make([][]string, 0, (len(values)+size-1)/size)
	for start := 0; start < len(values); start += size {
		end := start + size
		if end > len(values) {
			end = len(values)
		}
		batches = append(batches, values[start:end])
	}
	return batches
}

func sqlInPlaceholders(values []string) (string, []any) {
	args := make([]any, len(values))
	placeholders := strings.Repeat("?,", len(values))
	placeholders = strings.TrimSuffix(placeholders, ",")
	for i, v := range values {
		args[i] = v
	}
	return placeholders, args
}

var searchableTokenPattern = regexp.MustCompile(`[\p{Han}]+|[A-Za-z0-9]+`)
var latinCompoundObjectPattern = regexp.MustCompile(`([a-z0-9_-]{2,32})\s+(module|feature|service|page|engine|component|system|api|config|setting|settings)`)
var cjkObjectSuffixes = []string{"模块", "功能", "服务", "页面", "引擎", "组件", "系统", "接口", "配置", "设置"}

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

func (s *Store) DeleteSource(ctx context.Context, id string) (bool, error) {
	ctx, cancel := storeTxContext(ctx)
	defer cancel()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM search_chunks_fts WHERE chunk_id IN (
		SELECT c.id FROM search_chunks c
		JOIN search_documents d ON d.id = c.document_id
		WHERE d.source_id = ?
	)`, id); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`DELETE FROM search_chunks WHERE document_id IN (
		SELECT id FROM search_documents WHERE source_id = ?
	)`, id); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`DELETE FROM search_documents WHERE source_id = ?`, id); err != nil {
		return false, err
	}
	res, err := tx.Exec(`DELETE FROM search_sources WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, tx.Commit()
}

func (s *Store) DocumentBySourceURI(sourceID, uri string) (Document, bool, error) {
	var document Document
	err := s.db.Get(&document, `SELECT * FROM search_documents WHERE source_id = ? AND uri = ?`, sourceID, uri)
	if err == sql.ErrNoRows {
		return Document{}, false, nil
	}
	return document, err == nil, err
}

func (s *Store) DeleteDocumentsExcept(ctx context.Context, sourceID string, keepURIs map[string]bool) (int, error) {
	documents := []Document{}
	if err := s.db.Select(&documents, `SELECT * FROM search_documents WHERE source_id = ?`, sourceID); err != nil {
		return 0, err
	}
	staleIDs := make([]string, 0, len(documents))
	for _, document := range documents {
		if keepURIs[document.URI] {
			continue
		}
		staleIDs = append(staleIDs, document.ID)
	}
	if len(staleIDs) == 0 {
		return 0, nil
	}
	ctx, cancel := storeTxContext(ctx)
	defer cancel()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for _, batch := range chunkStrings(staleIDs, deleteBatchSize) {
		placeholders, args := sqlInPlaceholders(batch)
		if _, err := tx.Exec(`DELETE FROM search_chunks_fts WHERE chunk_id IN (
			SELECT id FROM search_chunks WHERE document_id IN (`+placeholders+`))`, args...); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(`DELETE FROM search_chunks WHERE document_id IN (`+placeholders+`)`, args...); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(`DELETE FROM search_documents WHERE id IN (`+placeholders+`)`, args...); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(staleIDs), nil
}

func (s *Store) DeleteDocumentBySourceURI(ctx context.Context, sourceID, uri string) (bool, error) {
	document, ok, err := s.DocumentBySourceURI(sourceID, uri)
	if err != nil || !ok {
		return false, err
	}
	if err := s.deleteDocument(ctx, document.ID); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) deleteDocument(ctx context.Context, documentID string) error {
	ctx, cancel := storeTxContext(ctx)
	defer cancel()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM search_chunks_fts WHERE chunk_id IN (SELECT id FROM search_chunks WHERE document_id = ?)`, documentID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM search_chunks WHERE document_id = ?`, documentID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM search_documents WHERE id = ?`, documentID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ReplaceDocument(ctx context.Context, document Document, chunks []Chunk) error {
	ctx, cancel := storeTxContext(ctx)
	defer cancel()
	tx, err := s.db.BeginTxx(ctx, nil)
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
	filterSQL, filterArgs := queryFilters(req, "d")
	// Standard search matches only path/file-name chunks (ordinal 0); deep
	// search (BodyContent) also matches indexed file body text.
	bodySQL := ""
	if !req.BodyContent {
		bodySQL = " AND c.ordinal = 0"
	}
	candidateLimit := pathCandidateLimit(limit)
	args := append([]any{match}, filterArgs...)
	args = append(args, candidateLimit)
	rows, err := s.db.QueryxContext(ctx, `
		SELECT c.id AS chunk_id, d.id AS document_id, d.source_id,
		       s.type AS source_type, s.title AS source_title,
		       d.title, d.uri, d.metadata,
		       c.heading, c.ordinal AS ordinal, snippet(search_chunks_fts, 3, '', '', '...', 24) AS snippet,
		       bm25(search_chunks_fts) AS score, d.modified_at AS updated_at, c.text AS text
		FROM search_chunks_fts
		JOIN search_chunks c ON c.id = search_chunks_fts.chunk_id
		JOIN search_documents d ON d.id = c.document_id
		JOIN search_sources s ON s.id = d.source_id
		WHERE search_chunks_fts MATCH ? AND s.enabled = 1`+filterSQL+bodySQL+`
		ORDER BY score ASC
		LIMIT ?`, args...)
	if err != nil {
		return QueryResponse{}, err
	}
	defer rows.Close()

	type queryRow struct {
		Hit
		Metadata string `db:"metadata"`
		Text     string `db:"text"`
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
		enrichHitFromMetadata(&hit, row.Metadata)
		hits = append(hits, hit)
		media = append(media, ExtractMedia(row.Text, hit.Title, hit.URI, hit.CitationID)...)
	}
	if err := rows.Err(); err != nil {
		return QueryResponse{}, err
	}
	pathHits, err := s.queryPathMatches(ctx, req, query, limit)
	if err != nil {
		return QueryResponse{}, err
	}
	if req.PathOnly {
		hits = filterHighConfidencePathHits(query, pathHits)
		choices := BuildChoices(hits)
		return QueryResponse{
			Hits:           hits,
			Choices:        choices,
			NeedsSelection: shouldAskForSelection(req, hits, choices),
			LatencyMS:      time.Since(start).Milliseconds(),
		}, nil
	}
	hits = mergeHits(pathHits, hits)
	rankSearchHits(query, hits)
	if len(hits) == 0 {
		fallbackHits, fallbackMedia, err := s.queryLikeFallback(ctx, req, query, limit)
		if err != nil {
			return QueryResponse{}, err
		}
		hits = fallbackHits
		media = fallbackMedia
	}
	hits = prunePathMetadataHits(hits)
	if len(hits) > limit {
		hits = hits[:limit]
	}
	choices := BuildChoices(hits)
	return QueryResponse{
		Hits:           hits,
		Choices:        choices,
		NeedsSelection: shouldAskForSelection(req, hits, choices),
		Media:          media,
		LatencyMS:      time.Since(start).Milliseconds(),
	}, nil
}

func (s *Store) queryPathMatches(ctx context.Context, req QueryRequest, query string, limit int) ([]Hit, error) {
	terms := expandedPathTerms(fallbackTerms(query))
	if len(terms) == 0 {
		return nil, nil
	}
	candidateLimit := pathCandidateLimit(limit)
	clauses := make([]string, 0, len(terms))
	args := make([]any, 0, len(terms)*3+1)
	relativePathExpr := "json_extract(d.metadata, '$.relative_path')"
	fileNameExpr := "json_extract(d.metadata, '$.file_name')"
	parentPathExpr := "json_extract(d.metadata, '$.parent_path')"
	for _, term := range terms {
		like := "%" + term + "%"
		parts := []string{relativePathExpr + " LIKE ?", fileNameExpr + " LIKE ?", parentPathExpr + " LIKE ?", "c.text LIKE ?"}
		args = append(args, like, like, like, like)
		clauses = append(clauses, "("+strings.Join(parts, " OR ")+")")
	}
	rankSQL, rankArgs := pathSQLRankExpression(terms, relativePathExpr, fileNameExpr, parentPathExpr)
	filterSQL, filterArgs := queryFilters(req, "d")
	args = append(args, filterArgs...)
	args = append(args, rankArgs...)
	args = append(args, candidateLimit)
	rows, err := s.db.QueryxContext(ctx, `
		SELECT c.id AS chunk_id, d.id AS document_id, d.source_id,
		       s.type AS source_type, s.title AS source_title,
		       d.title, d.uri, d.metadata,
		       c.heading, substr(c.text, 1, 220) AS snippet,
		       0.0 AS score, d.modified_at AS updated_at, c.text AS text
		FROM search_documents d
		JOIN search_sources s ON s.id = d.source_id
		JOIN search_chunks c ON c.document_id = d.id AND c.ordinal = 0
		WHERE s.enabled = 1 AND s.type = ? AND json_valid(d.metadata)
		  AND (`+strings.Join(clauses, " OR ")+`)`+filterSQL+`
		ORDER BY (`+rankSQL+`) DESC, d.modified_at DESC
		LIMIT ?`, append([]any{string(SourceFolder)}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type queryRow struct {
		Hit
		Metadata string `db:"metadata"`
		Text     string `db:"text"`
	}
	hits := []Hit{}
	for rows.Next() {
		var row queryRow
		if err := rows.StructScan(&row); err != nil {
			return nil, err
		}
		hit := row.Hit
		hit.CitationID = stableID(hit.SourceID, hit.DocumentID, hit.ChunkID)
		enrichHitFromMetadata(&hit, row.Metadata)
		hits = append(hits, hit)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rankPathHits(query, hits)
	return hits, nil
}

func pathSQLRankExpression(terms []string, relativePathExpr, fileNameExpr, parentPathExpr string) (string, []any) {
	args := []any{}
	parts := []string{"0"}
	add := func(points int, predicate string, values ...any) {
		parts = append(parts, fmt.Sprintf("CASE WHEN %s THEN %d ELSE 0 END", predicate, points))
		args = append(args, values...)
	}
	for _, term := range terms {
		alias := normalizePathTerm(term)
		if alias == "" {
			continue
		}
		contains := "%" + alias + "%"
		add(140, fileNameExpr+" = ? OR "+fileNameExpr+" LIKE ?", alias, alias+".%")
		add(130, relativePathExpr+" = ?", alias)
		add(110, fileNameExpr+" LIKE ?", contains)
		add(80, relativePathExpr+" = ? OR "+relativePathExpr+" LIKE ? OR "+relativePathExpr+" LIKE ?",
			alias,
			alias+"/%",
			"%/"+alias+"/%",
		)
		add(40, relativePathExpr+" LIKE ?", contains)
		add(20, parentPathExpr+" LIKE ?", contains)
	}
	return strings.Join(parts, " + "), args
}

func pathCandidateLimit(limit int) int {
	if limit < 1 {
		limit = 10
	}
	candidateLimit := limit * 8
	if candidateLimit < 100 {
		return 100
	}
	if candidateLimit > 500 {
		return 500
	}
	return candidateLimit
}

func expandedPathTerms(terms []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, term := range terms {
		candidates := append([]string{term}, numericPathAliases(term)...)
		for _, candidate := range candidates {
			candidate = strings.TrimSpace(candidate)
			if candidate == "" || seen[candidate] {
				continue
			}
			seen[candidate] = true
			out = append(out, candidate)
		}
	}
	return out
}

func mergeHits(groups ...[]Hit) []Hit {
	seen := map[string]bool{}
	out := []Hit{}
	for _, hits := range groups {
		for _, hit := range hits {
			key := hit.ChunkID
			if key == "" {
				key = hit.DocumentID
			}
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, hit)
		}
	}
	return out
}

func (s *Store) queryLikeFallback(ctx context.Context, req QueryRequest, query string, limit int) ([]Hit, []MediaResult, error) {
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
	filterSQL, filterArgs := queryFilters(req, "d")
	bodySQL := ""
	if !req.BodyContent {
		bodySQL = " AND c.ordinal = 0"
	}
	args = append(args, filterArgs...)
	args = append(args, limit)
	rows, err := s.db.QueryxContext(ctx, `
		SELECT c.id AS chunk_id, d.id AS document_id, d.source_id,
		       s.type AS source_type, s.title AS source_title,
		       d.title, d.uri, d.metadata,
		       c.heading, substr(c.text, 1, 220) AS snippet,
		       0.0 AS score, d.modified_at AS updated_at, c.text AS text
		FROM search_chunks c
		JOIN search_documents d ON d.id = c.document_id
		JOIN search_sources s ON s.id = d.source_id
		WHERE (`+strings.Join(clauses, " OR ")+`) AND s.enabled = 1`+filterSQL+bodySQL+`
		ORDER BY d.modified_at DESC
		LIMIT ?`, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	type queryRow struct {
		Hit
		Metadata string `db:"metadata"`
		Text     string `db:"text"`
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
		enrichHitFromMetadata(&hit, row.Metadata)
		hits = append(hits, hit)
		media = append(media, ExtractMedia(row.Text, hit.Title, hit.URI, hit.CitationID)...)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	rankPathHits(query, hits)
	return hits, media, nil
}

func rankSearchHits(query string, hits []Hit) {
	if len(hits) < 2 {
		return
	}
	terms := fallbackTerms(query)
	focusTerms := preservedDomainTerms(query)
	sort.SliceStable(hits, func(i, j int) bool {
		left := searchHitRank(hits[i], terms, focusTerms)
		right := searchHitRank(hits[j], terms, focusTerms)
		if left != right {
			return left > right
		}
		return hits[i].Score < hits[j].Score
	})
}

func rankPathHits(query string, hits []Hit) {
	if len(hits) < 2 {
		return
	}
	terms := fallbackTerms(query)
	sort.SliceStable(hits, func(i, j int) bool {
		left := pathHitRank(hits[i], terms)
		right := pathHitRank(hits[j], terms)
		if left != right {
			return left > right
		}
		return hits[i].Score < hits[j].Score
	})
}

func filterHighConfidencePathHits(query string, hits []Hit) []Hit {
	if len(hits) == 0 {
		return hits
	}
	terms := fallbackTerms(query)
	out := make([]Hit, 0, len(hits))
	for _, hit := range hits {
		if hit.SourceType != string(SourceFolder) {
			continue
		}
		if pathHitRank(hit, terms) > 0 || pathChunkMatchesTerms(hit, terms) {
			out = append(out, hit)
		}
	}
	return out
}

func pathChunkMatchesTerms(hit Hit, terms []string) bool {
	text := strings.ToLower(hit.Snippet)
	if text == "" {
		return false
	}
	for _, term := range terms {
		term = strings.ToLower(strings.TrimSpace(term))
		if term != "" && strings.Contains(text, term) {
			return true
		}
	}
	return false
}

func searchHitRank(hit Hit, terms, focusTerms []string) int {
	rank := pathHitRank(hit, terms)
	if hit.SourceType == string(SourceFolder) {
		return rank
	}
	title := normalizePathTerm(hit.Title)
	relative := normalizePathTerm(hit.RelativePath)
	parent := normalizePathTerm(hit.ParentPath)
	snippet := normalizePathTerm(hit.Snippet)
	rank += textMatchRank(title, relative, parent, snippet, terms, 40)
	rank += textMatchRank(title, relative, parent, snippet, focusTerms, 160)
	rank += matchedTermCount(title, relative, parent, snippet, terms) * 500
	if hit.SourceType == string(SourceApp) && strings.HasPrefix(hit.URI, "lazytool://project-structure/") {
		if relative != "" {
			rank += 20
		}
		if strings.Count(relative, "/") > 0 {
			rank += 10
		}
	}
	return rank
}

func matchedTermCount(title, relative, parent, snippet string, terms []string) int {
	count := 0
	for _, term := range terms {
		term = normalizePathTerm(term)
		if term == "" {
			continue
		}
		if strings.Contains(title, term) ||
			strings.Contains(relative, term) ||
			strings.Contains(parent, term) ||
			strings.Contains(snippet, term) {
			count++
		}
	}
	return count
}

func textMatchRank(title, relative, parent, snippet string, terms []string, weight int) int {
	rank := 0
	for _, term := range terms {
		term = normalizePathTerm(term)
		if term == "" {
			continue
		}
		switch {
		case title == term || relative == term:
			rank += weight * 3
		case strings.Contains(relative, term):
			rank += weight * 2
		case strings.Contains(title, term):
			rank += weight + weight/2
		case strings.Contains(parent, term):
			rank += weight
		case strings.Contains(snippet, term):
			rank += weight / 2
		}
	}
	return rank
}

func pathHitRank(hit Hit, terms []string) int {
	if hit.SourceType != string(SourceFolder) {
		return 0
	}
	rank := 0
	name := normalizePathTerm(pathWithoutExtension(hit.FileName))
	relative := normalizePathTerm(strings.Trim(strings.TrimSpace(hit.RelativePath), "/"))
	base := normalizePathTerm(pathWithoutExtension(filepath.Base(hit.RelativePath)))
	parent := normalizePathTerm(hit.ParentPath)
	for _, term := range terms {
		normalized := normalizePathTerm(term)
		if normalized == "" {
			continue
		}
		aliases := append([]string{normalized}, numericPathAliases(normalized)...)
		best := 0
		for _, alias := range aliases {
			alias = normalizePathTerm(alias)
			points := 0
			switch {
			case name == alias || base == alias:
				points = 140
			case relative == alias:
				points = 130
			case strings.Contains(name, alias) || strings.Contains(base, alias):
				points = 110
			case pathSegmentEquals(relative, alias):
				points = 80
			case strings.Contains(relative, alias):
				points = 40
			case strings.Contains(parent, alias):
				points = 20
			}
			if points > best {
				best = points
			}
		}
		rank += best
	}
	if hit.Kind == "folder" {
		rank += 5
	}
	return rank
}

func pathSegmentEquals(path, term string) bool {
	for _, segment := range strings.Split(path, "/") {
		if normalizePathTerm(segment) == term {
			return true
		}
	}
	return false
}

func normalizePathTerm(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.Trim(value, `/\`)
	return strings.TrimSpace(value)
}

func prunePathMetadataHits(hits []Hit) []Hit {
	hasContentHit := map[string]bool{}
	for _, hit := range hits {
		if !isPathMetadataHit(hit) {
			hasContentHit[hit.DocumentID] = true
		}
	}
	if len(hasContentHit) == 0 {
		return hits
	}
	pruned := make([]Hit, 0, len(hits))
	for _, hit := range hits {
		if isPathMetadataHit(hit) && hasContentHit[hit.DocumentID] {
			continue
		}
		pruned = append(pruned, hit)
	}
	return pruned
}

func isPathMetadataHit(hit Hit) bool {
	return hit.SourceType == string(SourceFolder) && (hit.Heading == "file" || hit.Heading == "folder")
}

func fallbackTerms(query string) []string {
	stopWords := map[string]bool{
		"搜索": true, "查找": true, "查询": true, "查一下": true, "找一下": true,
		"看下": true, "看看": true, "在哪": true, "在哪里": true, "哪里": true,
		"位置": true, "定位": true, "哪个": true, "哪台": true, "有没有": true,
		"文件": true, "文件夹": true, "目录": true, "路径": true, "名称": true,
		"名字": true, "命名": true, "叫": true, "带": true, "含": true,
		"包含": true, "包括": true, "可能": true, "只是": true, "或者": true,
		"以及": true, "帮我": true, "里面的": true, "里面": true, "的": true, "了": true, "一下": true, "在": true, "里": true,
		"模块": true, "功能": true, "代码": true, "源码": true,
	}
	seen := map[string]bool{}
	terms := []string{}
	addTerm := func(term string, allowStopWord bool) {
		term = strings.TrimSpace(term)
		if term == "" || (!allowStopWord && stopWords[strings.ToLower(term)]) || seen[term] {
			return
		}
		seen[term] = true
		terms = append(terms, term)
	}
	cleaned := cleanFallbackQuery(query, stopWords)
	for _, field := range queryTokens(cleaned) {
		addTerm(field, false)
	}
	for _, term := range preservedDomainTerms(query) {
		addTerm(term, true)
	}
	if len(terms) == 0 {
		trimmed := strings.TrimSpace(cleaned)
		if trimmed != "" && !stopWords[strings.ToLower(trimmed)] {
			terms = append(terms, trimmed)
		}
	}
	return terms
}

func cleanFallbackQuery(query string, stopWords map[string]bool) string {
	cleaned := strings.TrimSpace(query)
	words := make([]string, 0, len(stopWords))
	for word := range stopWords {
		words = append(words, word)
	}
	sort.SliceStable(words, func(i, j int) bool {
		if len([]rune(words[i])) != len([]rune(words[j])) {
			return len([]rune(words[i])) > len([]rune(words[j]))
		}
		return words[i] < words[j]
	})
	for _, word := range words {
		cleaned = strings.ReplaceAll(cleaned, word, " ")
	}
	replacer := strings.NewReplacer("？", " ", "?", " ", "，", " ", ",", " ", "。", " ", ".", " ", "「", " ", "」", " ", "\"", " ")
	return strings.Join(strings.Fields(replacer.Replace(cleaned)), " ")
}

func preservedDomainTerms(query string) []string {
	terms := []string{}
	for _, term := range CompoundObjectTerms(query) {
		terms = append(terms, term)
	}
	return uniqueNonEmpty(terms)
}

func CompoundObjectTerms(query string) []string {
	terms := []string{}
	terms = append(terms, cjkCompoundObjectTerms(query)...)
	for _, match := range latinCompoundObjectPattern.FindAllStringSubmatch(strings.ToLower(query), -1) {
		if len(match) > 1 {
			terms = append(terms, strings.TrimSpace(match[1]))
		}
	}
	return uniqueNonEmpty(terms)
}

func cjkCompoundObjectTerms(query string) []string {
	runes := []rune(strings.TrimSpace(query))
	if len(runes) == 0 {
		return nil
	}
	terms := []string{}
	for i := 0; i < len(runes); i++ {
		for _, suffix := range cjkObjectSuffixes {
			suffixRunes := []rune(suffix)
			if i+len(suffixRunes) > len(runes) || string(runes[i:i+len(suffixRunes)]) != suffix {
				continue
			}
			if term := precedingCJKTerm(runes[:i]); term != "" {
				terms = append(terms, term)
			}
		}
	}
	return uniqueNonEmpty(terms)
}

func precedingCJKTerm(prefix []rune) string {
	end := len(prefix)
	for end > 0 && !isObjectTermRune(prefix[end-1]) {
		end--
	}
	start := end
	for start > 0 && isObjectTermRune(prefix[start-1]) {
		start--
	}
	for start < end && isCJKBoundaryRune(prefix[start]) {
		start++
	}
	if start >= end {
		return ""
	}
	return string(prefix[start:end])
}

func isObjectTermRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-'
}

func isCJKBoundaryRune(r rune) bool {
	switch r {
	case '的', '地', '得', '和', '与', '及':
		return true
	default:
		return false
	}
}

func queryTokens(value string) []string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return nil
	}
	raw := searchableTokenPattern.FindAllString(value, -1)
	out := []string{}
	for _, token := range raw {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		out = append(out, token)
		out = append(out, cjkNgrams(token)...)
	}
	return uniqueNonEmpty(out)
}

func cjkNgrams(token string) []string {
	runes := []rune(token)
	if len(runes) < 3 {
		return nil
	}
	for _, r := range runes {
		if r < 0x4e00 || r > 0x9fff {
			return nil
		}
	}
	grams := []string{}
	for size := 2; size <= 3 && size < len(runes); size++ {
		for i := 0; i+size <= len(runes); i++ {
			grams = append(grams, string(runes[i:i+size]))
		}
	}
	return grams
}

func queryFilters(req QueryRequest, documentAlias string) (string, []any) {
	clauses := []string{}
	args := []any{}
	if value := strings.TrimSpace(req.SourceID); value != "" {
		clauses = append(clauses, documentAlias+".source_id = ?")
		args = append(args, value)
	}
	if value := strings.TrimSpace(string(req.SourceType)); value != "" {
		clauses = append(clauses, "s.type = ?")
		args = append(args, value)
	}
	if value := strings.TrimSpace(req.DocumentID); value != "" {
		clauses = append(clauses, documentAlias+".id = ?")
		args = append(args, value)
	}
	if value := strings.Trim(strings.TrimSpace(req.PathPrefix), "/"); value != "" {
		relativePathExpr := "CASE WHEN json_valid(" + documentAlias + ".metadata) THEN json_extract(" + documentAlias + ".metadata, '$.relative_path') ELSE '' END"
		clauses = append(clauses, "("+relativePathExpr+" = ? OR "+relativePathExpr+" LIKE ?)")
		args = append(args, value, value+"/%")
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return " AND " + strings.Join(clauses, " AND "), args
}

func enrichHitFromMetadata(hit *Hit, metadata string) {
	if hit == nil {
		return
	}
	var parsed folderDocumentMetadata
	if err := json.Unmarshal([]byte(strings.TrimSpace(metadata)), &parsed); err != nil {
		if hit.FileName == "" {
			hit.FileName = hit.Title
		}
		return
	}
	hit.Kind = parsed.Kind
	hit.RelativePath = parsed.RelativePath
	hit.ParentPath = parsed.ParentPath
	hit.FileName = parsed.FileName
	hit.Extension = parsed.Extension
	if hit.RelativePath != "" {
		hit.Title = hit.RelativePath
	}
}

func BuildChoices(hits []Hit) []SearchChoice {
	seen := map[string]int{}
	choices := []SearchChoice{}
	for _, hit := range hits {
		if hit.SourceType != string(SourceFolder) {
			continue
		}
		kind := strings.TrimSpace(hit.Kind)
		if kind == "" {
			kind = "file"
		}
		key := hit.DocumentID
		if key == "" {
			key = hit.URI
		}
		if existing, ok := seen[key]; ok {
			if hit.Score < choices[existing].Score {
				choices[existing].Score = hit.Score
				choices[existing].Snippet = hit.Snippet
			}
			continue
		}
		choice := SearchChoice{
			ID:           stableID("choice", hit.SourceID, key),
			Kind:         kind,
			SourceID:     hit.SourceID,
			SourceTitle:  hit.SourceTitle,
			Title:        choiceTitle(hit),
			RelativePath: hit.RelativePath,
			ParentPath:   hit.ParentPath,
			Snippet:      hit.Snippet,
			UpdatedAt:    hit.UpdatedAt,
			Score:        hit.Score,
		}
		if kind == "folder" {
			choice.PathPrefix = hit.RelativePath
		} else {
			choice.DocumentID = hit.DocumentID
		}
		seen[key] = len(choices)
		choices = append(choices, choice)
	}
	return choices
}

func choiceTitle(hit Hit) string {
	if hit.FileName != "" {
		return hit.FileName
	}
	if hit.RelativePath != "" {
		parts := strings.Split(hit.RelativePath, "/")
		return parts[len(parts)-1]
	}
	return hit.Title
}

func shouldAskForSelection(req QueryRequest, hits []Hit, choices []SearchChoice) bool {
	if strings.TrimSpace(req.DocumentID) != "" || strings.TrimSpace(req.PathPrefix) != "" {
		return false
	}
	if len(hits) > 0 && hits[0].SourceType != string(SourceFolder) {
		return false
	}
	return len(choices) > 1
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
	fields := fallbackTerms(query)
	if len(fields) == 0 {
		fields = strings.Fields(strings.TrimSpace(query))
	}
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
