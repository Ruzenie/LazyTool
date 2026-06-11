package assets

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupOperationService(t *testing.T) (*Service, Source, AssetSummary, string) {
	t.Helper()

	ctx := context.Background()
	root := t.TempDir()
	path := filepath.Join(root, "draft.txt")
	if err := os.WriteFile(path, []byte("draft content"), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})

	service := NewService(store, Options{DataDir: t.TempDir()})
	source, err := service.UpsertSource(ctx, Source{
		Type:    SourceTypeWatchedFolder,
		Title:   "Docs",
		Path:    root,
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ScanSource(ctx, source.ID); err != nil {
		t.Fatal(err)
	}
	assets, err := service.ListAssets(ctx, AssetFilters{SourceID: source.ID})
	if err != nil {
		t.Fatal(err)
	}
	if assets.Total != 1 || len(assets.Assets) != 1 {
		t.Fatalf("expected one indexed asset, got total=%d assets=%#v", assets.Total, assets.Assets)
	}
	return service, source, assets.Assets[0], source.Path
}

func TestPlannerRejectsMoveOutsideAuthorizedRoots(t *testing.T) {
	ctx := context.Background()
	service, _, asset, _ := setupOperationService(t)

	_, err := service.CreateOperationPlan(ctx, OperationPlanRequest{
		CreatedBy: "tester",
		Items: []OperationPlanRequestItem{{
			AssetID:       asset.ID,
			OperationType: OperationTypeMove,
			TargetPath:    filepath.Join(t.TempDir(), "outside.txt"),
		}},
	})
	if err == nil {
		t.Fatal("expected move outside authorized root to fail")
	}
}

func TestPlannerRejectsMixedOperationPlan(t *testing.T) {
	ctx := context.Background()
	service, _, asset, root := setupOperationService(t)

	_, err := service.CreateOperationPlan(ctx, OperationPlanRequest{
		CreatedBy: "tester",
		Items: []OperationPlanRequestItem{
			{
				AssetID:       asset.ID,
				OperationType: OperationTypeRename,
				TargetPath:    filepath.Join(root, "final.txt"),
			},
			{
				AssetID:       asset.ID,
				OperationType: OperationTypeDelete,
			},
		},
	})
	if err == nil {
		t.Fatal("expected mixed operation plan to fail")
	}
}

func TestPlannerRejectsSymlinkTargetOutsideAuthorizedRoot(t *testing.T) {
	ctx := context.Background()
	service, _, asset, root := setupOperationService(t)
	outside := t.TempDir()
	link := filepath.Join(root, "linked-outside")
	if err := os.Symlink(outside, link); err != nil {
		if errors.Is(err, os.ErrPermission) {
			t.Skipf("symlink creation unsupported: %v", err)
		}
		t.Fatalf("create symlink: %v", err)
	}

	_, err := service.CreateOperationPlan(ctx, OperationPlanRequest{
		CreatedBy: "tester",
		Items: []OperationPlanRequestItem{{
			AssetID:       asset.ID,
			OperationType: OperationTypeMove,
			TargetPath:    filepath.Join(link, "escaped.txt"),
		}},
	})
	if err == nil {
		t.Fatal("expected symlink target outside authorized root to fail")
	}
	if !strings.Contains(err.Error(), "outside authorized root") {
		t.Fatalf("expected unauthorized target error, got %v", err)
	}
}

func TestExecutorRenamesConfirmedPlanAndWritesAudit(t *testing.T) {
	ctx := context.Background()
	service, _, asset, root := setupOperationService(t)
	target := filepath.Join(root, "final.txt")

	plan, err := service.CreateOperationPlan(ctx, OperationPlanRequest{
		CreatedBy: "tester",
		Items: []OperationPlanRequestItem{{
			AssetID:       asset.ID,
			OperationType: OperationTypeRename,
			TargetPath:    target,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.ExecuteOperationPlan(ctx, plan.ID); err == nil {
		t.Fatal("expected unconfirmed plan execution to fail")
	}

	if _, err := service.ConfirmOperationPlan(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	executed, err := service.ExecuteOperationPlan(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if executed.Status != PlanStatusCompleted {
		t.Fatalf("expected completed plan, got %#v", executed)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("expected target file to exist: %v", err)
	}

	detail, err := service.GetAsset(ctx, asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Asset.ID != asset.ID {
		t.Fatalf("expected asset ID to stay stable, got %q want %q", detail.Asset.ID, asset.ID)
	}
	if detail.Asset.OriginalPath != target {
		t.Fatalf("expected original path %q, got %q", target, detail.Asset.OriginalPath)
	}
	if detail.Asset.ManagedPath != target {
		t.Fatalf("expected managed path %q, got %q", target, detail.Asset.ManagedPath)
	}
	if detail.Asset.Title != "final.txt" {
		t.Fatalf("expected title final.txt, got %q", detail.Asset.Title)
	}
	if len(detail.Audit) != 1 {
		t.Fatalf("expected one audit entry, got %#v", detail.Audit)
	}
	if detail.Audit[0].Type != OperationTypeRename || detail.Audit[0].PlanID != plan.ID {
		t.Fatalf("unexpected audit entry: %#v", detail.Audit[0])
	}
}

func TestExecutorRejectsTargetCreatedAfterConfirmation(t *testing.T) {
	ctx := context.Background()
	service, _, asset, root := setupOperationService(t)
	original := asset.OriginalPath
	target := filepath.Join(root, "final.txt")
	targetContent := []byte("new file at target")

	plan, err := service.CreateOperationPlan(ctx, OperationPlanRequest{
		CreatedBy: "tester",
		Items: []OperationPlanRequestItem{{
			AssetID:       asset.ID,
			OperationType: OperationTypeRename,
			TargetPath:    target,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfirmOperationPlan(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, targetContent, 0o644); err != nil {
		t.Fatal(err)
	}

	executed, err := service.ExecuteOperationPlan(ctx, plan.ID)
	if err == nil {
		t.Fatal("expected execution to fail when target appears after confirmation")
	}
	if executed.Status != PlanStatusFailed {
		t.Fatalf("expected failed plan, got %#v", executed)
	}
	if got, err := os.ReadFile(target); err != nil {
		t.Fatalf("expected target file to remain: %v", err)
	} else if string(got) != string(targetContent) {
		t.Fatalf("expected target content %q, got %q", targetContent, got)
	}
	if got, err := os.ReadFile(original); err != nil {
		t.Fatalf("expected original file to remain: %v", err)
	} else if string(got) != "draft content" {
		t.Fatalf("expected original content to remain, got %q", got)
	}

	detail, err := service.GetAsset(ctx, asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Asset.OriginalPath != original {
		t.Fatalf("expected original path %q, got %q", original, detail.Asset.OriginalPath)
	}
	if len(detail.Audit) != 1 {
		t.Fatalf("expected one audit entry, got %#v", detail.Audit)
	}
	if detail.Audit[0].Status != "failed" || detail.Audit[0].Error == "" {
		t.Fatalf("expected failed audit entry with error, got %#v", detail.Audit[0])
	}
}

func TestExecutorRejectsStalePlanWhenFileContentChanged(t *testing.T) {
	ctx := context.Background()
	service, _, asset, root := setupOperationService(t)
	original := asset.OriginalPath
	target := filepath.Join(root, "final.txt")

	plan, err := service.CreateOperationPlan(ctx, OperationPlanRequest{
		CreatedBy: "tester",
		Items: []OperationPlanRequestItem{{
			AssetID:       asset.ID,
			OperationType: OperationTypeRename,
			TargetPath:    target,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfirmOperationPlan(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(original, []byte("changed content"), 0o644); err != nil {
		t.Fatal(err)
	}

	executed, err := service.ExecuteOperationPlan(ctx, plan.ID)
	if err == nil {
		t.Fatal("expected stale plan execution to fail")
	}
	if executed.Status != PlanStatusFailed {
		t.Fatalf("expected failed plan, got %#v", executed)
	}
	if got, err := os.ReadFile(original); err != nil {
		t.Fatalf("expected original file to remain: %v", err)
	} else if string(got) != "changed content" {
		t.Fatalf("expected changed original content to remain, got %q", got)
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected target path not to exist, got %v", err)
	}

	detail, err := service.GetAsset(ctx, asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Asset.OriginalPath != original {
		t.Fatalf("expected original path %q, got %q", original, detail.Asset.OriginalPath)
	}
	if len(detail.Audit) != 1 {
		t.Fatalf("expected one audit entry, got %#v", detail.Audit)
	}
	if detail.Audit[0].Status != "failed" || detail.Audit[0].Error == "" {
		t.Fatalf("expected failed audit entry with error, got %#v", detail.Audit[0])
	}
}

func TestExecutorDeletesToInternalTrash(t *testing.T) {
	ctx := context.Background()
	service, _, asset, _ := setupOperationService(t)
	original := asset.OriginalPath

	plan, err := service.CreateOperationPlan(ctx, OperationPlanRequest{
		CreatedBy: "tester",
		Items: []OperationPlanRequestItem{{
			AssetID:       asset.ID,
			OperationType: OperationTypeDelete,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfirmOperationPlan(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ExecuteOperationPlan(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}

	detail, err := service.GetAsset(ctx, asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Asset.ID != asset.ID {
		t.Fatalf("expected asset ID to stay stable, got %q want %q", detail.Asset.ID, asset.ID)
	}
	if detail.Asset.Status != AssetStatusTrashed {
		t.Fatalf("expected trashed status, got %q", detail.Asset.Status)
	}
	if detail.Asset.OriginalPath == original || !strings.Contains(detail.Asset.OriginalPath, filepath.Join(".trash", "assets")) {
		t.Fatalf("expected internal trash path different from %q, got %q", original, detail.Asset.OriginalPath)
	}
	if detail.Asset.ManagedPath != detail.Asset.OriginalPath {
		t.Fatalf("expected managed path to track trash path, got managed=%q original=%q", detail.Asset.ManagedPath, detail.Asset.OriginalPath)
	}
	if _, err := os.Stat(original); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected original path to be moved away, got %v", err)
	}
	if _, err := os.Stat(detail.Asset.OriginalPath); err != nil {
		t.Fatalf("expected trashed file to exist: %v", err)
	}
}

func TestInternalTrashUsesAbsoluteFallbackDataDir(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	path := filepath.Join(root, "draft.txt")
	if err := os.WriteFile(path, []byte("draft content"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})
	service := NewService(store, Options{})
	source, err := service.UpsertSource(ctx, Source{
		Type:    SourceTypeWatchedFolder,
		Title:   "Docs",
		Path:    root,
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ScanSource(ctx, source.ID); err != nil {
		t.Fatal(err)
	}
	assets, err := service.ListAssets(ctx, AssetFilters{SourceID: source.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(assets.Assets) != 1 {
		t.Fatalf("expected one indexed asset, got %#v", assets)
	}
	asset := assets.Assets[0]
	plan, err := service.CreateOperationPlan(ctx, OperationPlanRequest{
		CreatedBy: "tester",
		Items: []OperationPlanRequestItem{{
			AssetID:       asset.ID,
			OperationType: OperationTypeDelete,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfirmOperationPlan(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ExecuteOperationPlan(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}

	detail, err := service.GetAsset(ctx, asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(detail.Asset.OriginalPath) {
		t.Fatalf("expected absolute trash path, got %q", detail.Asset.OriginalPath)
	}
	if !strings.Contains(detail.Asset.OriginalPath, filepath.Join("LazyTool", "assets", ".trash", "assets")) {
		t.Fatalf("expected fallback trash path under LazyTool/assets, got %q", detail.Asset.OriginalPath)
	}
}

func TestExecutorRejectsStalePlanWhenPathChanged(t *testing.T) {
	ctx := context.Background()
	service, _, asset, root := setupOperationService(t)
	target := filepath.Join(root, "final.txt")

	plan, err := service.CreateOperationPlan(ctx, OperationPlanRequest{
		CreatedBy: "tester",
		Items: []OperationPlanRequestItem{{
			AssetID:       asset.ID,
			OperationType: OperationTypeRename,
			TargetPath:    target,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := service.GetAsset(ctx, asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	stalePath := filepath.Join(root, "changed.txt")
	detail.Asset.OriginalPath = stalePath
	detail.Asset.URI = fileURI(stalePath)
	if err := service.Store().UpsertAsset(detail.Asset); err != nil {
		t.Fatal(err)
	}

	if _, err := service.ConfirmOperationPlan(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ExecuteOperationPlan(ctx, plan.ID); err == nil {
		t.Fatal("expected stale plan execution to fail")
	}
}
