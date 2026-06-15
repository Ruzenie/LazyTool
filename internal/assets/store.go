package assets

import (
	"context"
	"database/sql"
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
	schema := `
	CREATE TABLE IF NOT EXISTS asset_sources (
		id TEXT PRIMARY KEY,
		type TEXT NOT NULL,
		title TEXT NOT NULL,
		path TEXT DEFAULT '',
		enabled BOOLEAN NOT NULL DEFAULT 1,
		last_scanned_at DATETIME,
		status TEXT NOT NULL DEFAULT 'idle',
		error TEXT DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
	CREATE TABLE IF NOT EXISTS assets (
		id TEXT PRIMARY KEY,
		source_id TEXT NOT NULL,
		kind TEXT NOT NULL DEFAULT 'other',
		title TEXT NOT NULL,
		original_path TEXT DEFAULT '',
		managed_path TEXT DEFAULT '',
		uri TEXT NOT NULL,
		mime_type TEXT DEFAULT '',
		extension TEXT DEFAULT '',
		size INTEGER DEFAULT 0,
		content_hash TEXT DEFAULT '',
		modified_at DATETIME,
		created_at DATETIME NOT NULL,
		origin_type TEXT DEFAULT '',
		origin_ref_id TEXT DEFAULT '',
		status TEXT NOT NULL DEFAULT 'available',
		updated_at DATETIME NOT NULL,
		FOREIGN KEY(source_id) REFERENCES asset_sources(id) ON DELETE CASCADE
	);
	CREATE UNIQUE INDEX IF NOT EXISTS idx_assets_source_uri ON assets(source_id, uri);
	CREATE INDEX IF NOT EXISTS idx_assets_kind_status ON assets(kind, status);
	CREATE INDEX IF NOT EXISTS idx_assets_modified_at ON assets(modified_at DESC);
	CREATE TABLE IF NOT EXISTS asset_metadata (
		asset_id TEXT NOT NULL,
		key TEXT NOT NULL,
		value TEXT NOT NULL,
		PRIMARY KEY(asset_id, key),
		FOREIGN KEY(asset_id) REFERENCES assets(id) ON DELETE CASCADE
	);
	CREATE TABLE IF NOT EXISTS asset_tags (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL UNIQUE,
		color TEXT DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
	CREATE TABLE IF NOT EXISTS asset_tag_links (
		asset_id TEXT NOT NULL,
		tag_id TEXT NOT NULL,
		created_at DATETIME NOT NULL,
		PRIMARY KEY(asset_id, tag_id),
		FOREIGN KEY(asset_id) REFERENCES assets(id) ON DELETE CASCADE,
		FOREIGN KEY(tag_id) REFERENCES asset_tags(id) ON DELETE CASCADE
	);
	CREATE TABLE IF NOT EXISTS asset_collections (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL UNIQUE,
		description TEXT DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
	CREATE TABLE IF NOT EXISTS asset_collection_items (
		asset_id TEXT NOT NULL,
		collection_id TEXT NOT NULL,
		created_at DATETIME NOT NULL,
		PRIMARY KEY(asset_id, collection_id),
		FOREIGN KEY(asset_id) REFERENCES assets(id) ON DELETE CASCADE,
		FOREIGN KEY(collection_id) REFERENCES asset_collections(id) ON DELETE CASCADE
	);
	CREATE TABLE IF NOT EXISTS asset_versions (
		id TEXT PRIMARY KEY,
		asset_id TEXT NOT NULL,
		path TEXT NOT NULL,
		hash TEXT DEFAULT '',
		size INTEGER DEFAULT 0,
		note TEXT DEFAULT '',
		created_at DATETIME NOT NULL,
		FOREIGN KEY(asset_id) REFERENCES assets(id) ON DELETE CASCADE
	);
	CREATE TABLE IF NOT EXISTS asset_saved_views (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		filters TEXT NOT NULL,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
	CREATE TABLE IF NOT EXISTS asset_operation_plans (
		id TEXT PRIMARY KEY,
		type TEXT NOT NULL,
		status TEXT NOT NULL,
		risk TEXT NOT NULL,
		summary TEXT DEFAULT '',
		items TEXT DEFAULT '[]',
		created_by TEXT DEFAULT '',
		confirmed_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
	CREATE TABLE IF NOT EXISTS asset_operation_audit (
		id TEXT PRIMARY KEY,
		asset_id TEXT NOT NULL,
		plan_id TEXT DEFAULT '',
		type TEXT NOT NULL,
		message TEXT NOT NULL,
		before_path TEXT DEFAULT '',
		after_path TEXT DEFAULT '',
		before_hash TEXT DEFAULT '',
		actor TEXT DEFAULT '',
		confirmed_at DATETIME,
		executed_at DATETIME,
		status TEXT DEFAULT '',
		error TEXT DEFAULT '',
		undo TEXT DEFAULT '',
		created_at DATETIME NOT NULL,
		FOREIGN KEY(asset_id) REFERENCES assets(id) ON DELETE CASCADE
	);`
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	alterStatements := []string{
		`ALTER TABLE asset_operation_plans ADD COLUMN created_by TEXT DEFAULT ''`,
		`ALTER TABLE asset_operation_plans ADD COLUMN confirmed_at DATETIME`,
		`ALTER TABLE asset_operation_audit ADD COLUMN before_path TEXT DEFAULT ''`,
		`ALTER TABLE asset_operation_audit ADD COLUMN after_path TEXT DEFAULT ''`,
		`ALTER TABLE asset_operation_audit ADD COLUMN before_hash TEXT DEFAULT ''`,
		`ALTER TABLE asset_operation_audit ADD COLUMN actor TEXT DEFAULT ''`,
		`ALTER TABLE asset_operation_audit ADD COLUMN confirmed_at DATETIME`,
		`ALTER TABLE asset_operation_audit ADD COLUMN executed_at DATETIME`,
		`ALTER TABLE asset_operation_audit ADD COLUMN status TEXT DEFAULT ''`,
		`ALTER TABLE asset_operation_audit ADD COLUMN error TEXT DEFAULT ''`,
		`ALTER TABLE asset_operation_audit ADD COLUMN undo TEXT DEFAULT ''`,
	}
	for _, stmt := range alterStatements {
		if _, err := db.Exec(stmt); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return err
		}
	}
	return nil
}

func nowUTC() time.Time {
	return time.Now().UTC()
}

func (s *Store) UpsertSource(source Source) error {
	if source.ID == "" {
		source.ID = NewSourceID(source.Type, source.Title, source.Path)
	}
	if source.Status == "" {
		source.Status = SourceStatusIdle
	}
	now := nowUTC()
	if source.CreatedAt.IsZero() {
		source.CreatedAt = now
	}
	source.UpdatedAt = now
	_, err := s.db.NamedExec(`INSERT INTO asset_sources
		(id, type, title, path, enabled, last_scanned_at, status, error, created_at, updated_at)
		VALUES (:id, :type, :title, :path, :enabled, :last_scanned_at, :status, :error, :created_at, :updated_at)
		ON CONFLICT(id) DO UPDATE SET
			type=excluded.type,
			title=excluded.title,
			path=excluded.path,
			enabled=excluded.enabled,
			last_scanned_at=excluded.last_scanned_at,
			status=excluded.status,
			error=excluded.error,
			created_at=asset_sources.created_at,
			updated_at=excluded.updated_at`, source)
	return err
}

func (s *Store) ListSources() ([]Source, error) {
	sources := []Source{}
	err := s.db.Select(&sources, `SELECT * FROM asset_sources ORDER BY title COLLATE NOCASE`)
	return sources, err
}

func (s *Store) GetSource(id string) (Source, error) {
	var source Source
	err := s.db.Get(&source, `SELECT * FROM asset_sources WHERE id = ?`, id)
	return source, err
}

func (s *Store) DeleteSource(id string) error {
	_, err := s.db.Exec(`DELETE FROM asset_sources WHERE id = ?`, id)
	return err
}

func (s *Store) UpsertAsset(asset Asset) error {
	if asset.ID == "" {
		asset.ID = NewAssetID(asset.SourceID, asset.URI)
	}
	if asset.Kind == "" {
		asset.Kind = AssetKindOther
	}
	if asset.Status == "" {
		asset.Status = AssetStatusAvailable
	}
	now := nowUTC()
	if asset.CreatedAt.IsZero() {
		asset.CreatedAt = now
	}
	asset.UpdatedAt = now
	_, err := s.db.NamedExec(`INSERT INTO assets
		(id, source_id, kind, title, original_path, managed_path, uri, mime_type, extension, size,
		 content_hash, modified_at, created_at, origin_type, origin_ref_id, status, updated_at)
		VALUES (:id, :source_id, :kind, :title, :original_path, :managed_path, :uri, :mime_type, :extension, :size,
		 :content_hash, :modified_at, :created_at, :origin_type, :origin_ref_id, :status, :updated_at)
		ON CONFLICT(id) DO UPDATE SET
			source_id=excluded.source_id,
			kind=excluded.kind,
			title=excluded.title,
			original_path=excluded.original_path,
			managed_path=excluded.managed_path,
			uri=excluded.uri,
			mime_type=excluded.mime_type,
			extension=excluded.extension,
			size=excluded.size,
			content_hash=excluded.content_hash,
			modified_at=excluded.modified_at,
			created_at=assets.created_at,
			origin_type=excluded.origin_type,
			origin_ref_id=excluded.origin_ref_id,
			status=excluded.status,
			updated_at=excluded.updated_at`, asset)
	return err
}

func (s *Store) GetAsset(id string) (AssetDetail, error) {
	var asset Asset
	if err := s.db.Get(&asset, `SELECT * FROM assets WHERE id = ?`, id); err != nil {
		return AssetDetail{}, err
	}
	source, err := s.GetSource(asset.SourceID)
	if err != nil {
		return AssetDetail{}, err
	}
	metadata, err := s.Metadata(id)
	if err != nil {
		return AssetDetail{}, err
	}
	tags, err := s.TagsForAsset(id)
	if err != nil {
		return AssetDetail{}, err
	}
	collections, err := s.CollectionsForAsset(id)
	if err != nil {
		return AssetDetail{}, err
	}
	audit, err := s.AuditForAsset(id)
	if err != nil {
		return AssetDetail{}, err
	}
	return AssetDetail{
		Asset:       asset,
		Source:      source,
		Metadata:    metadata,
		Tags:        tags,
		Collections: collections,
		Versions:    []Version{},
		Audit:       audit,
	}, nil
}

func (s *Store) AssetBySourceURI(ctx context.Context, sourceID, uri string) (Asset, bool, error) {
	var asset Asset
	err := s.db.GetContext(ctx, &asset, `SELECT * FROM assets WHERE source_id = ? AND uri = ?`, sourceID, uri)
	if errors.Is(err, sql.ErrNoRows) {
		return Asset{}, false, nil
	}
	if err != nil {
		return Asset{}, false, err
	}
	return asset, true, nil
}

func (s *Store) ListAssetsBySource(ctx context.Context, sourceID string) ([]Asset, error) {
	var assets []Asset
	err := s.db.SelectContext(ctx, &assets, `SELECT * FROM assets WHERE source_id = ? ORDER BY title COLLATE NOCASE`, sourceID)
	return assets, err
}

func (s *Store) MarkAssetStatus(ctx context.Context, assetID string, status AssetStatus) error {
	_, err := s.db.ExecContext(ctx, `UPDATE assets SET status = ?, updated_at = ? WHERE id = ?`, status, nowUTC(), assetID)
	return err
}

func (s *Store) ListAssets(filters AssetFilters) (AssetListResponse, error) {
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
	where, args := assetFilterSQL(filters)
	countQuery := `SELECT COUNT(DISTINCT a.id) FROM assets a ` + where
	var total int
	if err := s.db.Get(&total, countQuery, args...); err != nil {
		return AssetListResponse{}, err
	}

	query := `SELECT DISTINCT a.*, s.title AS source_title
		FROM assets a
		JOIN asset_sources s ON s.id = a.source_id ` + where + `
		ORDER BY a.modified_at DESC, a.updated_at DESC
		LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	summaries := []AssetSummary{}
	if err := s.db.Select(&summaries, query, args...); err != nil {
		return AssetListResponse{}, err
	}
	for i := range summaries {
		tags, err := s.TagsForAsset(summaries[i].ID)
		if err != nil {
			return AssetListResponse{}, err
		}
		summaries[i].Tags = tags
	}
	return AssetListResponse{Assets: summaries, Total: total, Limit: limit, Offset: offset}, nil
}

func assetFilterSQL(filters AssetFilters) (string, []any) {
	var clauses []string
	var args []any
	if filters.Kind != "" {
		clauses = append(clauses, "a.kind = ?")
		args = append(args, filters.Kind)
	}
	if filters.SourceID != "" {
		clauses = append(clauses, "a.source_id = ?")
		args = append(args, filters.SourceID)
	}
	if filters.OriginType != "" {
		clauses = append(clauses, "a.origin_type = ?")
		args = append(args, filters.OriginType)
	}
	if filters.Status != "" {
		clauses = append(clauses, "a.status = ?")
		args = append(args, filters.Status)
	} else {
		clauses = append(clauses, "a.status != ?")
		args = append(args, AssetStatusTrashed)
	}
	if filters.Extension != "" {
		clauses = append(clauses, "a.extension = ?")
		args = append(args, filters.Extension)
	}
	if filters.Query != "" {
		clauses = append(clauses, "(a.title LIKE ? OR a.original_path LIKE ? OR a.managed_path LIKE ?)")
		like := "%" + filters.Query + "%"
		args = append(args, like, like, like)
	}
	if filters.TagID != "" {
		clauses = append(clauses, "EXISTS (SELECT 1 FROM asset_tag_links atl WHERE atl.asset_id = a.id AND atl.tag_id = ?)")
		args = append(args, filters.TagID)
	}
	if filters.CollectionID != "" {
		clauses = append(clauses, "EXISTS (SELECT 1 FROM asset_collection_items aci WHERE aci.asset_id = a.id AND aci.collection_id = ?)")
		args = append(args, filters.CollectionID)
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func (s *Store) SetMetadata(assetID string, metadata map[string]string) error {
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM asset_metadata WHERE asset_id = ?`, assetID); err != nil {
		tx.Rollback()
		return err
	}
	for key, value := range metadata {
		if _, err := tx.Exec(`INSERT INTO asset_metadata (asset_id, key, value) VALUES (?, ?, ?)`, assetID, key, value); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Metadata(assetID string) (map[string]string, error) {
	rows := []struct {
		Key   string `db:"key"`
		Value string `db:"value"`
	}{}
	if err := s.db.Select(&rows, `SELECT key, value FROM asset_metadata WHERE asset_id = ? ORDER BY key`, assetID); err != nil {
		return nil, err
	}
	metadata := make(map[string]string, len(rows))
	for _, row := range rows {
		metadata[row.Key] = row.Value
	}
	return metadata, nil
}

func (s *Store) UpsertTag(tag Tag) (Tag, error) {
	tag.Name = strings.TrimSpace(tag.Name)
	if tag.Name == "" {
		return Tag{}, errors.New("tag name is required")
	}
	if tag.ID == "" {
		tag.ID = NewTagID(tag.Name)
	}
	now := nowUTC()
	if tag.CreatedAt.IsZero() {
		tag.CreatedAt = now
	}
	tag.UpdatedAt = now
	_, err := s.db.NamedExec(`INSERT INTO asset_tags (id, name, color, created_at, updated_at)
		VALUES (:id, :name, :color, :created_at, :updated_at)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name,
			color=excluded.color,
			created_at=asset_tags.created_at,
			updated_at=excluded.updated_at`, tag)
	if err != nil {
		return Tag{}, err
	}
	var stored Tag
	err = s.db.Get(&stored, `SELECT * FROM asset_tags WHERE id = ?`, tag.ID)
	return stored, err
}

func (s *Store) ListTags() ([]Tag, error) {
	var tags []Tag
	err := s.db.Select(&tags, `SELECT * FROM asset_tags ORDER BY name COLLATE NOCASE`)
	return tags, err
}

func (s *Store) LinkTag(assetID, tagID string) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO asset_tag_links (asset_id, tag_id, created_at) VALUES (?, ?, ?)`, assetID, tagID, nowUTC())
	return err
}

func (s *Store) TagsForAsset(assetID string) ([]Tag, error) {
	var tags []Tag
	err := s.db.Select(&tags, `SELECT t.*
		FROM asset_tags t
		JOIN asset_tag_links l ON l.tag_id = t.id
		WHERE l.asset_id = ?
		ORDER BY t.name COLLATE NOCASE`, assetID)
	return tags, err
}

func (s *Store) UpsertCollection(collection Collection) (Collection, error) {
	collection.Name = strings.TrimSpace(collection.Name)
	if collection.Name == "" {
		return Collection{}, errors.New("collection name is required")
	}
	if collection.ID == "" {
		collection.ID = NewCollectionID(collection.Name)
	}
	now := nowUTC()
	if collection.CreatedAt.IsZero() {
		collection.CreatedAt = now
	}
	collection.UpdatedAt = now
	_, err := s.db.NamedExec(`INSERT INTO asset_collections (id, name, description, created_at, updated_at)
		VALUES (:id, :name, :description, :created_at, :updated_at)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name,
			description=excluded.description,
			created_at=asset_collections.created_at,
			updated_at=excluded.updated_at`, collection)
	if err != nil {
		return Collection{}, err
	}
	var stored Collection
	err = s.db.Get(&stored, `SELECT * FROM asset_collections WHERE id = ?`, collection.ID)
	return stored, err
}

func (s *Store) ListCollections() ([]Collection, error) {
	var collections []Collection
	err := s.db.Select(&collections, `SELECT * FROM asset_collections ORDER BY name COLLATE NOCASE`)
	return collections, err
}

func (s *Store) LinkCollection(assetID, collectionID string) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO asset_collection_items (asset_id, collection_id, created_at) VALUES (?, ?, ?)`, assetID, collectionID, nowUTC())
	return err
}

func (s *Store) CollectionsForAsset(assetID string) ([]Collection, error) {
	var collections []Collection
	err := s.db.Select(&collections, `SELECT c.*
		FROM asset_collections c
		JOIN asset_collection_items i ON i.collection_id = c.id
		WHERE i.asset_id = ?
		ORDER BY c.name COLLATE NOCASE`, assetID)
	return collections, err
}

func (s *Store) UpsertSavedView(view SavedView) error {
	if view.ID == "" {
		view.ID = stableID("saved_view", view.Name)
	}
	now := nowUTC()
	if view.CreatedAt.IsZero() {
		view.CreatedAt = now
	}
	view.UpdatedAt = now
	rawFilters, err := json.Marshal(view.Filters)
	if err != nil {
		return err
	}
	row := savedViewRow{
		ID:        view.ID,
		Name:      view.Name,
		Filters:   string(rawFilters),
		CreatedAt: view.CreatedAt,
		UpdatedAt: view.UpdatedAt,
	}
	_, err = s.db.NamedExec(`INSERT INTO asset_saved_views (id, name, filters, created_at, updated_at)
		VALUES (:id, :name, :filters, :created_at, :updated_at)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name,
			filters=excluded.filters,
			created_at=asset_saved_views.created_at,
			updated_at=excluded.updated_at`, row)
	return err
}

func (s *Store) AuditForAsset(assetID string) ([]AuditEntry, error) {
	var audit []AuditEntry
	err := s.db.Select(&audit, `SELECT * FROM asset_operation_audit WHERE asset_id = ? ORDER BY created_at DESC`, assetID)
	if errors.Is(err, sql.ErrNoRows) {
		return []AuditEntry{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list asset audit: %w", err)
	}
	return audit, nil
}

func (s *Store) UpsertOperationPlan(ctx context.Context, plan OperationPlan) (OperationPlan, error) {
	if err := ctx.Err(); err != nil {
		return OperationPlan{}, err
	}
	if plan.ID == "" {
		plan.ID = stableID("operation_plan", plan.CreatedBy, nowUTC().Format(time.RFC3339Nano))
	}
	now := nowUTC()
	if plan.CreatedAt.IsZero() {
		plan.CreatedAt = now
	}
	plan.UpdatedAt = now

	rawItems, err := json.Marshal(plan.Items)
	if err != nil {
		return OperationPlan{}, err
	}
	row := operationPlanRow{
		ID:          plan.ID,
		Type:        plan.Type,
		Status:      plan.Status,
		Risk:        plan.Risk,
		Summary:     plan.Summary,
		Items:       string(rawItems),
		CreatedAt:   plan.CreatedAt,
		UpdatedAt:   plan.UpdatedAt,
		CreatedBy:   plan.CreatedBy,
		ConfirmedAt: plan.ConfirmedAt,
	}
	_, err = s.db.NamedExecContext(ctx, `INSERT INTO asset_operation_plans
		(id, type, status, risk, summary, items, created_by, confirmed_at, created_at, updated_at)
		VALUES (:id, :type, :status, :risk, :summary, :items, :created_by, :confirmed_at, :created_at, :updated_at)
		ON CONFLICT(id) DO UPDATE SET
			type=excluded.type,
			status=excluded.status,
			risk=excluded.risk,
			summary=excluded.summary,
			items=excluded.items,
			created_by=excluded.created_by,
			confirmed_at=excluded.confirmed_at,
			created_at=asset_operation_plans.created_at,
			updated_at=excluded.updated_at`, row)
	if err != nil {
		return OperationPlan{}, err
	}
	return s.GetOperationPlan(ctx, plan.ID)
}

func (s *Store) GetOperationPlan(ctx context.Context, id string) (OperationPlan, error) {
	if err := ctx.Err(); err != nil {
		return OperationPlan{}, err
	}
	var row operationPlanRow
	if err := s.db.GetContext(ctx, &row, `SELECT * FROM asset_operation_plans WHERE id = ?`, id); err != nil {
		return OperationPlan{}, err
	}
	var items []PlanItem
	if row.Items != "" {
		if err := json.Unmarshal([]byte(row.Items), &items); err != nil {
			return OperationPlan{}, err
		}
	}
	plan := OperationPlan{
		ID:          row.ID,
		Type:        row.Type,
		Status:      row.Status,
		Risk:        row.Risk,
		Summary:     row.Summary,
		Items:       items,
		CreatedBy:   row.CreatedBy,
		ConfirmedAt: row.ConfirmedAt,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
	return plan, nil
}

func (s *Store) InsertAudit(ctx context.Context, entry AuditEntry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if entry.ID == "" {
		entry.ID = stableID("operation_audit", entry.PlanID, entry.AssetID, string(entry.Type), nowUTC().Format(time.RFC3339Nano))
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = nowUTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO asset_operation_audit
		(id, asset_id, plan_id, type, message, before_path, after_path, before_hash, actor, confirmed_at, executed_at, status, error, undo, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.ID, entry.AssetID, entry.PlanID, entry.Type, entry.Message, entry.BeforePath, entry.AfterPath, entry.BeforeHash,
		entry.Actor, entry.ConfirmedAt, entry.ExecutedAt, entry.Status, entry.Error, entry.Undo, entry.CreatedAt)
	return err
}
