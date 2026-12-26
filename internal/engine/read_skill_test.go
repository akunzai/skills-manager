package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akunzai/skills-manager/internal/config"
)

func TestReadSkillBody(t *testing.T) {
	root := t.TempDir()
	skillsDir := filepath.Join(root, "skills")
	configPath := filepath.Join(root, "skills.json")
	if err := os.MkdirAll(skillsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	presentBody := []byte("# Present\n")
	mustWriteScopeStateTestFile(t, filepath.Join(skillsDir, "present", "SKILL.md"), presentBody)
	untrackedBody := []byte("# Untracked\n")
	mustWriteScopeStateTestFile(t, filepath.Join(skillsDir, "untracked", "SKILL.md"), untrackedBody)
	if err := os.MkdirAll(filepath.Join(skillsDir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillsDir, "loose-file"), []byte("not a dir"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.DefaultConfig()
	config.AddRemoteSkillEntry(cfg, "owner/repo", "present", "present", "git", "https://example.test/repo.git")
	config.AddRemoteSkillEntry(cfg, "owner/repo", "missing", "missing", "git", "https://example.test/repo.git")
	config.AddRemoteSkillEntry(cfg, "owner/repo", "empty", "empty", "git", "https://example.test/repo.git")

	scope := projectScope(configPath, skillsDir, "")

	t.Run("declared present skill", func(t *testing.T) {
		got, err := ReadSkillBody(cfg, scope, "present")
		if err != nil {
			t.Fatalf("ReadSkillBody(present): %v", err)
		}
		if string(got) != string(presentBody) {
			t.Fatalf("body = %q; want %q", got, presentBody)
		}
	})

	t.Run("untracked skill directory", func(t *testing.T) {
		got, err := ReadSkillBody(cfg, scope, "untracked")
		if err != nil {
			t.Fatalf("ReadSkillBody(untracked): %v", err)
		}
		if string(got) != string(untrackedBody) {
			t.Fatalf("body = %q; want %q", got, untrackedBody)
		}
	})

	t.Run("missing declared skill suggests sync", func(t *testing.T) {
		_, err := ReadSkillBody(cfg, scope, "missing")
		unreadable, ok := errors.AsType[SkillUnreadableError](err)
		if !ok {
			t.Fatalf("err = %T (%v); want SkillUnreadableError", err, err)
		}
		if unreadable.Next != "sync" {
			t.Fatalf("Next = %q; want sync", unreadable.Next)
		}
	})

	t.Run("declared directory without SKILL.md suggests doctor", func(t *testing.T) {
		_, err := ReadSkillBody(cfg, scope, "empty")
		unreadable, ok := errors.AsType[SkillUnreadableError](err)
		if !ok {
			t.Fatalf("err = %T (%v); want SkillUnreadableError", err, err)
		}
		if unreadable.Next != "doctor" {
			t.Fatalf("Next = %q; want doctor", unreadable.Next)
		}
	})

	t.Run("untracked regular file suggests doctor", func(t *testing.T) {
		_, err := ReadSkillBody(cfg, scope, "loose-file")
		unreadable, ok := errors.AsType[SkillUnreadableError](err)
		if !ok {
			t.Fatalf("err = %T (%v); want SkillUnreadableError", err, err)
		}
		if unreadable.Next != "doctor" || unreadable.State != "has no SKILL.md" {
			t.Fatalf("unreadable = %+v; want has no SKILL.md / doctor", unreadable)
		}
	})

	t.Run("unknown skill returns plain error", func(t *testing.T) {
		_, err := ReadSkillBody(cfg, scope, "nonexistent")
		if err == nil {
			t.Fatal("expected error for unknown skill")
		}
		if _, ok := errors.AsType[SkillUnreadableError](err); ok {
			t.Fatalf("unknown skill should not be SkillUnreadableError: %v", err)
		}
		if !strings.Contains(err.Error(), "no Skill nonexistent in this Scope") {
			t.Fatalf("err = %q; want no Skill nonexistent in this Scope", err)
		}
	})
}
