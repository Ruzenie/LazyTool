package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseSkillFrontmatter(t *testing.T) {
	content := `---
id: demo_skill
name: 演示技能
description: 演示用
kind: Search
scope: Local
allow_network: true
tools: search_local, open_path
tags: a, b, a
---
这是技能正文。
第二行。`
	sk, err := ParseSkill(content)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := sk.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if sk.ID != "demo_skill" || sk.Name != "演示技能" {
		t.Fatalf("id/name wrong: %+v", sk)
	}
	if sk.Kind != "search" || sk.Scope != "local" {
		t.Fatalf("kind/scope should be lowercased: %+v", sk)
	}
	if !sk.AllowNetwork {
		t.Fatalf("allow_network should be true")
	}
	if len(sk.Tools) != 2 || sk.Tools[0] != "search_local" {
		t.Fatalf("tools wrong: %v", sk.Tools)
	}
	if len(sk.Tags) != 2 { // dedup of "a"
		t.Fatalf("tags should dedup, got %v", sk.Tags)
	}
	if sk.Body == "" || sk.Body[0:1] == "-" {
		t.Fatalf("body should exclude frontmatter: %q", sk.Body)
	}
}

func TestParseSkillNoFrontmatterFailsValidate(t *testing.T) {
	sk, err := ParseSkill("just a body, no header")
	if err != nil {
		t.Fatalf("parse should not error: %v", err)
	}
	if err := sk.Validate(); err == nil {
		t.Fatal("expected validate to fail without id/name")
	}
}

func TestStoreListIncludesBuiltins(t *testing.T) {
	store := NewStore(t.TempDir())
	skills, err := store.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(skills) < 2 {
		t.Fatalf("expected built-in skills, got %d", len(skills))
	}
	for _, sk := range skills {
		if sk.Source != SourceBuiltin {
			continue
		}
		if sk.Editable {
			t.Fatalf("built-in %q must not be editable", sk.ID)
		}
		if !sk.Enabled {
			t.Fatalf("built-in %q should default enabled", sk.ID)
		}
	}
}

func TestStoreUserShadowsBuiltin(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	builtins, err := store.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(builtins) == 0 {
		t.Fatal("no built-ins to shadow")
	}
	target := builtins[0].ID

	override := "---\nid: " + target + "\nname: 用户覆盖版\n---\n用户自定义正文"
	if err := os.WriteFile(filepath.Join(dir, "override.md"), []byte(override), 0o600); err != nil {
		t.Fatal(err)
	}
	sk, ok, err := store.Find(target)
	if err != nil || !ok {
		t.Fatalf("find: ok=%v err=%v", ok, err)
	}
	if sk.Source != SourceUser || sk.Name != "用户覆盖版" {
		t.Fatalf("user file should shadow built-in, got %+v", sk)
	}
	if !sk.Editable {
		t.Fatal("shadowed skill should be editable")
	}
}

func TestStoreEnableDisableOverlayPersists(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	all, err := store.List()
	if err != nil || len(all) == 0 {
		t.Fatalf("list: %v", err)
	}
	id := all[0].ID
	if err := store.SetEnabled(id, false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	enabled, err := store.ListEnabled()
	if err != nil {
		t.Fatal(err)
	}
	for _, sk := range enabled {
		if sk.ID == id {
			t.Fatalf("%q should be disabled", id)
		}
	}
	// A fresh store reading the same dir must see the persisted overlay.
	fresh := NewStore(dir)
	sk, ok, err := fresh.Find(id)
	if err != nil || !ok {
		t.Fatalf("find: %v", err)
	}
	if sk.Enabled {
		t.Fatalf("overlay should persist disabled state for %q", id)
	}
}

func TestStoreSetEnabledUnknownFails(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.SetEnabled("does_not_exist", true); err == nil {
		t.Fatal("expected error for unknown skill id")
	}
}

func TestStoreSaveAndDeleteUserSkill(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	content := "---\nid: my_user_skill\nname: 我的技能\n---\n正文内容"
	sk, err := store.SaveUserSkill(content)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if sk.Source != SourceUser {
		t.Fatalf("saved skill should be user source: %+v", sk)
	}
	if _, ok, _ := store.Find("my_user_skill"); !ok {
		t.Fatal("saved skill should be findable")
	}
	if err := store.DeleteUserSkill("my_user_skill"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, ok, _ := store.Find("my_user_skill"); ok {
		t.Fatal("deleted skill should be gone")
	}
}
