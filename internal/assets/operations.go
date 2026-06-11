package assets

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type OperationManager struct {
	store *Store
	trash TrashAdapter
	mu    sync.Mutex
}

func NewOperationManager(store *Store, trash TrashAdapter) *OperationManager {
	return &OperationManager{store: store, trash: trash}
}

func (m *OperationManager) CreatePlan(ctx context.Context, req OperationPlanRequest) (OperationPlan, error) {
	if err := ctx.Err(); err != nil {
		return OperationPlan{}, err
	}
	if len(req.Items) == 0 {
		return OperationPlan{}, errors.New("operation items are required")
	}
	actor := strings.TrimSpace(req.CreatedBy)
	if actor == "" {
		actor = "user"
	}

	plan := OperationPlan{
		ID:        stableID("operation_plan", actor, nowUTC().Format(time.RFC3339Nano)),
		Status:    PlanStatusDraft,
		Risk:      OperationRiskLow,
		CreatedBy: actor,
	}
	for i, reqItem := range req.Items {
		if i == 0 {
			plan.Type = reqItem.OperationType
		} else if plan.Type != reqItem.OperationType {
			return OperationPlan{}, errors.New("mixed operation plans are not supported")
		}
		item, risk, err := m.planItem(ctx, reqItem)
		if err != nil {
			return OperationPlan{}, err
		}
		if risk == OperationRiskHigh {
			plan.Risk = OperationRiskHigh
		} else if risk == OperationRiskMedium && plan.Risk == OperationRiskLow {
			plan.Risk = OperationRiskMedium
		}
		plan.Items = append(plan.Items, item)
	}
	plan.Summary = fmt.Sprintf("%s operation plan for %d assets", plan.Type, len(plan.Items))
	return m.store.UpsertOperationPlan(ctx, plan)
}

func (m *OperationManager) planItem(ctx context.Context, req OperationPlanRequestItem) (PlanItem, OperationRisk, error) {
	if strings.TrimSpace(req.AssetID) == "" {
		return PlanItem{}, "", errors.New("asset id is required")
	}
	if req.OperationType == "" {
		return PlanItem{}, "", errors.New("operation type is required")
	}
	detail, err := m.store.GetAsset(req.AssetID)
	if err != nil {
		return PlanItem{}, "", err
	}
	current := assetPath(detail.Asset)
	root := authorizedRoot(detail)
	if current == "" {
		return PlanItem{}, "", errors.New("asset path is required")
	}
	current, err = authorizedExistingPath(root, current)
	if err != nil {
		return PlanItem{}, "", fmt.Errorf("asset path %q is outside authorized root", current)
	}
	item := PlanItem{
		AssetID:       detail.Asset.ID,
		OperationType: string(req.OperationType),
		From:          current,
		Action:        string(req.OperationType),
		ExpectedHash:  detail.Asset.ContentHash,
		ExpectedMTime: detail.Asset.ModifiedAt.Format(time.RFC3339Nano),
		Reversible:    true,
	}

	switch req.OperationType {
	case OperationTypeRename, OperationTypeMove:
		target := strings.TrimSpace(req.TargetPath)
		if target == "" {
			return PlanItem{}, "", errors.New("target path is required")
		}
		target = filepath.Clean(target)
		if !filepath.IsAbs(target) {
			return PlanItem{}, "", errors.New("target path must be absolute")
		}
		target, err = authorizedTargetPath(root, target)
		if err != nil {
			return PlanItem{}, "", fmt.Errorf("target path %q is outside authorized root", target)
		}
		if _, err := os.Stat(target); err == nil {
			return PlanItem{}, "", fmt.Errorf("target path already exists: %s", target)
		} else if !os.IsNotExist(err) {
			return PlanItem{}, "", err
		}
		item.To = target
		return item, OperationRiskMedium, ctx.Err()
	case OperationTypeDelete:
		return item, OperationRiskHigh, ctx.Err()
	default:
		return PlanItem{}, "", fmt.Errorf("unsupported operation type: %s", req.OperationType)
	}
}

func (m *OperationManager) ConfirmPlan(ctx context.Context, id string) (OperationPlan, error) {
	plan, err := m.store.GetOperationPlan(ctx, id)
	if err != nil {
		return OperationPlan{}, err
	}
	if plan.Status != PlanStatusDraft && plan.Status != PlanStatusReady {
		return OperationPlan{}, fmt.Errorf("operation plan cannot be confirmed from status %s", plan.Status)
	}
	now := nowUTC()
	plan.Status = PlanStatusConfirmed
	plan.ConfirmedAt = &now
	return m.store.UpsertOperationPlan(ctx, plan)
}

func (m *OperationManager) ExecutePlan(ctx context.Context, id string) (OperationPlan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	plan, err := m.store.GetOperationPlan(ctx, id)
	if err != nil {
		return OperationPlan{}, err
	}
	if plan.Status != PlanStatusConfirmed {
		return OperationPlan{}, fmt.Errorf("operation plan must be confirmed before execution")
	}
	plan.Status = PlanStatusExecuting
	plan, err = m.store.UpsertOperationPlan(ctx, plan)
	if err != nil {
		return OperationPlan{}, err
	}

	var executeErr error
	mutated := false
	statusCtx := ctx
	for _, item := range plan.Items {
		if err := ctx.Err(); err != nil {
			executeErr = err
			break
		}
		itemMutated, err := m.executeItem(ctx, plan, item)
		if itemMutated {
			mutated = true
			statusCtx = context.Background()
		}
		if err != nil {
			executeErr = errors.Join(executeErr, err)
		}
	}
	if mutated {
		statusCtx = context.Background()
	}
	if executeErr != nil {
		plan.Status = PlanStatusFailed
		updated, err := m.store.UpsertOperationPlan(statusCtx, plan)
		if err != nil {
			return OperationPlan{}, err
		}
		return updated, executeErr
	}
	plan.Status = PlanStatusCompleted
	return m.store.UpsertOperationPlan(statusCtx, plan)
}

func (m *OperationManager) executeItem(ctx context.Context, plan OperationPlan, item PlanItem) (bool, error) {
	detail, err := m.store.GetAsset(item.AssetID)
	if err != nil {
		return false, err
	}
	current := assetPath(detail.Asset)
	root := authorizedRoot(detail)
	authorizedCurrent, err := authorizedExistingPath(root, current)
	if err != nil {
		authErr := fmt.Errorf("asset path %q is outside authorized root", current)
		_ = m.insertAudit(ctx, plan, item, detail.Asset, current, "", "failed", authErr)
		return false, authErr
	}
	current = authorizedCurrent
	if filepath.Clean(current) != filepath.Clean(item.From) {
		err := fmt.Errorf("stale operation plan for asset %s: current path %q does not match planned path %q", item.AssetID, current, item.From)
		_ = m.insertAudit(ctx, plan, item, detail.Asset, current, "", "failed", err)
		return false, err
	}
	if err := m.validateLiveFile(ctx, item, current); err != nil {
		_ = m.insertAudit(ctx, plan, item, detail.Asset, current, "", "failed", err)
		return false, err
	}

	switch OperationType(item.Action) {
	case OperationTypeRename, OperationTypeMove:
		target, err := authorizedTargetPath(root, item.To)
		if err != nil {
			authErr := fmt.Errorf("target path %q is outside authorized root", item.To)
			_ = m.insertAudit(ctx, plan, item, detail.Asset, current, item.To, "failed", authErr)
			return false, authErr
		}
		item.To = target
		// This lock serializes LazyTool operations in-process; it does not provide
		// cross-process no-replace rename guarantees on every platform.
		if _, err := os.Lstat(item.To); err == nil {
			err := fmt.Errorf("target path already exists: %s", item.To)
			_ = m.insertAudit(ctx, plan, item, detail.Asset, current, item.To, "failed", err)
			return false, err
		} else if !os.IsNotExist(err) {
			_ = m.insertAudit(ctx, plan, item, detail.Asset, current, item.To, "failed", err)
			return false, err
		}
		if err := ctx.Err(); err != nil {
			_ = m.insertAudit(ctx, plan, item, detail.Asset, current, item.To, "failed", err)
			return false, err
		}
		if err := os.Rename(current, item.To); err != nil {
			_ = m.insertAudit(ctx, plan, item, detail.Asset, current, item.To, "failed", err)
			return false, err
		}
		durableCtx := context.Background()
		asset := updateManagedPath(detail.Asset, item.To)
		if err := m.store.UpsertAsset(asset); err != nil {
			return true, m.rollbackRename(durableCtx, plan, item, detail.Asset, current, item.To, err)
		}
		if err := m.insertAudit(durableCtx, plan, item, detail.Asset, current, item.To, "completed", nil); err != nil {
			return true, m.rollbackRename(durableCtx, plan, item, detail.Asset, current, item.To, err)
		}
		return true, nil
	case OperationTypeDelete:
		trashedPath, err := m.trash.Trash(ctx, current)
		if err != nil {
			_ = m.insertAudit(ctx, plan, item, detail.Asset, current, "", "failed", err)
			return false, err
		}
		durableCtx := context.Background()
		asset := updateManagedPath(detail.Asset, trashedPath)
		asset.Status = AssetStatusTrashed
		if err := m.store.UpsertAsset(asset); err != nil {
			return true, m.rollbackTrash(durableCtx, plan, item, detail.Asset, current, trashedPath, err)
		}
		if err := m.insertAudit(durableCtx, plan, item, detail.Asset, current, trashedPath, "completed", nil); err != nil {
			return true, m.rollbackTrash(durableCtx, plan, item, detail.Asset, current, trashedPath, err)
		}
		return true, nil
	default:
		return false, fmt.Errorf("unsupported operation type: %s", item.Action)
	}
}

func (m *OperationManager) validateLiveFile(ctx context.Context, item PlanItem, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if item.ExpectedMTime != "" {
		expected, err := time.Parse(time.RFC3339Nano, item.ExpectedMTime)
		if err != nil {
			return fmt.Errorf("invalid expected modified time for asset %s: %w", item.AssetID, err)
		}
		if !info.ModTime().UTC().Equal(expected) {
			return fmt.Errorf("stale operation plan for asset %s: live modified time changed", item.AssetID)
		}
	}
	if item.ExpectedHash != "" {
		liveHash, err := hashFile(ctx, path)
		if err != nil {
			return err
		}
		if liveHash != item.ExpectedHash {
			return fmt.Errorf("stale operation plan for asset %s: live content hash changed", item.AssetID)
		}
	}
	return ctx.Err()
}

func (m *OperationManager) rollbackRename(ctx context.Context, plan OperationPlan, item PlanItem, original Asset, beforePath, afterPath string, cause error) error {
	rollbackErr := os.Rename(afterPath, beforePath)
	if rollbackErr == nil {
		if restoreErr := m.store.UpsertAsset(original); restoreErr != nil {
			rollbackErr = fmt.Errorf("restore asset record: %w", restoreErr)
		}
	}
	_ = m.insertAudit(ctx, plan, item, original, beforePath, afterPath, "failed", cause)
	if rollbackErr != nil {
		return fmt.Errorf("record operation after filesystem mutation: %w; rollback failed: %v", cause, rollbackErr)
	}
	return fmt.Errorf("record operation after filesystem mutation: %w; file was restored to %s", cause, beforePath)
}

func (m *OperationManager) rollbackTrash(ctx context.Context, plan OperationPlan, item PlanItem, original Asset, beforePath, trashedPath string, cause error) error {
	rollbackErr := os.Rename(trashedPath, beforePath)
	if rollbackErr == nil {
		if restoreErr := m.store.UpsertAsset(original); restoreErr != nil {
			rollbackErr = fmt.Errorf("restore asset record: %w", restoreErr)
		}
	}
	_ = m.insertAudit(ctx, plan, item, original, beforePath, trashedPath, "failed", cause)
	if rollbackErr != nil {
		return fmt.Errorf("record trash operation after filesystem mutation: %w; restore failed: %v", cause, rollbackErr)
	}
	return fmt.Errorf("record trash operation after filesystem mutation: %w; file was restored to %s", cause, beforePath)
}

func (m *OperationManager) insertAudit(ctx context.Context, plan OperationPlan, item PlanItem, asset Asset, beforePath, afterPath, status string, execErr error) error {
	executedAt := nowUTC()
	entry := AuditEntry{
		AssetID:     item.AssetID,
		PlanID:      plan.ID,
		Type:        OperationType(item.Action),
		Message:     fmt.Sprintf("%s %s", item.Action, status),
		BeforePath:  beforePath,
		AfterPath:   afterPath,
		BeforeHash:  asset.ContentHash,
		Actor:       plan.CreatedBy,
		ConfirmedAt: plan.ConfirmedAt,
		ExecutedAt:  &executedAt,
		Status:      status,
		CreatedAt:   executedAt,
	}
	if plan.ConfirmedAt != nil {
		entry.Undo = fmt.Sprintf(`{"before_path":%q,"after_path":%q,"confirmed_at":%q}`, beforePath, afterPath, plan.ConfirmedAt.Format(time.RFC3339Nano))
	} else {
		entry.Undo = fmt.Sprintf(`{"before_path":%q,"after_path":%q}`, beforePath, afterPath)
	}
	if execErr != nil {
		entry.Error = execErr.Error()
	}
	return m.store.InsertAudit(ctx, entry)
}

func assetPath(asset Asset) string {
	if strings.TrimSpace(asset.ManagedPath) != "" {
		return filepath.Clean(asset.ManagedPath)
	}
	if strings.TrimSpace(asset.OriginalPath) != "" {
		return filepath.Clean(asset.OriginalPath)
	}
	return ""
}

func updateManagedPath(asset Asset, path string) Asset {
	path = filepath.Clean(path)
	asset.OriginalPath = path
	asset.ManagedPath = path
	asset.URI = fileURI(path)
	asset.Title = filepath.Base(path)
	asset.Extension = strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	return asset
}

func authorizedRoot(detail AssetDetail) string {
	if detail.Source.Type == SourceTypeWatchedFolder {
		return filepath.Clean(detail.Source.Path)
	}
	path := assetPath(detail.Asset)
	if path == "" {
		return ""
	}
	return filepath.Dir(path)
}

func authorizedExistingPath(root, path string) (string, error) {
	root, err := realPath(root)
	if err != nil {
		return "", err
	}
	path, err = realPath(path)
	if err != nil {
		return "", err
	}
	if !pathInside(root, path) {
		return "", errors.New("path outside root")
	}
	return path, nil
}

func authorizedTargetPath(root, path string) (string, error) {
	if root == "" || path == "" || !filepath.IsAbs(path) {
		return "", errors.New("target path must be absolute")
	}
	root, err := realPath(root)
	if err != nil {
		return "", err
	}
	path = filepath.Clean(path)
	parent := filepath.Dir(path)
	parent, err = realPath(parent)
	if err != nil {
		return "", err
	}
	if !pathInside(root, parent) {
		return "", errors.New("target parent outside root")
	}
	return filepath.Join(parent, filepath.Base(path)), nil
}

func realPath(path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) {
		return "", errors.New("path must be absolute")
	}
	return filepath.EvalSymlinks(filepath.Clean(path))
}

func pathInside(root, path string) bool {
	if root == "" || path == "" {
		return false
	}
	root = filepath.Clean(root)
	path = filepath.Clean(path)
	if root == path {
		return true
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}
