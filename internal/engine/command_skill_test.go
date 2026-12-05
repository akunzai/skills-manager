package engine

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/akunzai/skills-manager/internal/config"
)

// printFileCommand is a shell command that prints path to stdout.
func printFileCommand(path string) string {
	if runtime.GOOS == "windows" {
		return "type " + path
	}
	return "cat " + path
}

func stdoutCommandFixture(t *testing.T, printed string) (cfg *config.Config, skillsDir, skillMd string) {
	t.Helper()
	root := t.TempDir()
	skillsDir = filepath.Join(root, ".agents", "skills")
	printedPath := filepath.Join(root, "printed.md")
	if err := os.WriteFile(printedPath, []byte(printed), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg = config.DefaultConfig()
	config.AddLocalCommandEntry(cfg, "tool", config.LocalEntry{Command: printFileCommand(printedPath), Description: "Configured tool", Output: config.CommandOutputStdout})
	return cfg, skillsDir, filepath.Join(skillsDir, "tool", "SKILL.md")
}

func TestSyncWritesAStdoutCommandAsSkillMd(t *testing.T) {
	cfg, skillsDir, skillMd := stdoutCommandFixture(t, "# Tool\n\nDoes things.\n")

	if _, err := applyPlan(t, cfg, skillsDir, "", SyncDecision{}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(skillMd)
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nname: tool\ndescription: \"Configured tool\"\n---\n\n# Tool\n\nDoes things.\n"
	if strings.ReplaceAll(string(got), "\r\n", "\n") != want {
		t.Fatalf("SKILL.md = %q, want %q", got, want)
	}
	if declared := readSkillFrontmatter(skillMd); declared.Name != "tool" || declared.Description != "Configured tool" {
		t.Fatalf("frontmatter = %#v", declared)
	}
}

func TestSyncLeavesSkillMdWhenAStdoutCommandFails(t *testing.T) {
	cfg, skillsDir, skillMd := stdoutCommandFixture(t, "")
	entry := cfg.Local["tool"]
	entry.Command = "exit 1"
	cfg.Local["tool"] = entry
	mustWriteScopeStateTestFile(t, skillMd, []byte("kept\n"))

	report, err := applyPlan(t, cfg, skillsDir, "", SyncDecision{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Failed != 1 {
		t.Fatalf("a failing command should fail its Skill; report = %#v", report.SyncTally)
	}
	if got, _ := os.ReadFile(skillMd); string(got) != "kept\n" {
		t.Fatalf("SKILL.md = %q, want it untouched", got)
	}
}

func TestCommandSkillRefusesEmptyOutput(t *testing.T) {
	_, skillsDir, skillMd := stdoutCommandFixture(t, "")
	empty := filepath.Join(t.TempDir(), "empty.md")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (commandSkill{name: "tool", entry: config.LocalEntry{Command: printFileCommand(empty), Output: config.CommandOutputStdout}}).materialize(skillsDir); err == nil {
		t.Fatal("empty output should be refused")
	}
	if _, err := os.Stat(skillMd); !os.IsNotExist(err) {
		t.Fatalf("SKILL.md should not exist: %v", err)
	}
}

func TestCommandSkillReplacesALinkRatherThanWritingThroughIt(t *testing.T) {
	_, skillsDir, skillMd := stdoutCommandFixture(t, "")
	elsewhere := t.TempDir()
	mustWriteScopeStateTestFile(t, filepath.Join(elsewhere, "SKILL.md"), []byte("theirs\n"))
	if err := os.MkdirAll(skillsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(skillsDir, "tool")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	printed := filepath.Join(t.TempDir(), "printed.md")
	if err := os.WriteFile(printed, []byte("---\nname: tool\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := (commandSkill{name: "tool", entry: config.LocalEntry{Command: printFileCommand(printed), Output: config.CommandOutputStdout}}).materialize(skillsDir); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(elsewhere, "SKILL.md")); string(got) != "theirs\n" {
		t.Fatalf("wrote through the link: %q", got)
	}
	if info, err := os.Lstat(filepath.Dir(skillMd)); err != nil || !info.IsDir() {
		t.Fatalf("skill should be a directory: %v", err)
	}
}

func TestCommandSkillCheck(t *testing.T) {
	for _, tt := range []struct {
		check string
		pass  bool
	}{{"", true}, {"exit 0", true}, {"exit 1", false}} {
		err := commandSkill{name: "tool", entry: config.LocalEntry{Command: "x", Check: tt.check}}.check()
		if (err == nil) != tt.pass {
			t.Fatalf("check %q: error = %v, want pass %v", tt.check, err, tt.pass)
		}
	}
}

func TestCommandSkillInstallerRunsWithoutWriting(t *testing.T) {
	skillsDir := filepath.Join(t.TempDir(), "skills")
	if _, err := (commandSkill{name: "tool", entry: config.LocalEntry{Command: "exit 0"}}).materialize(skillsDir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(skillsDir, "tool")); !os.IsNotExist(err) {
		t.Fatalf("an installer's Skill is its own to write: %v", err)
	}
	if _, err := (commandSkill{name: "tool", entry: config.LocalEntry{Command: "exit 3"}}).materialize(skillsDir); err == nil {
		t.Fatal("a failing installer should fail")
	}
}

func TestCommandSkillMaterializeReportsFallback(t *testing.T) {
	skillsDir := filepath.Join(t.TempDir(), "skills")
	unfrontmattered := filepath.Join(t.TempDir(), "unfrontmattered.md")
	if err := os.WriteFile(unfrontmattered, []byte("# Tool\nManual\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	frontmattered := filepath.Join(t.TempDir(), "frontmattered.md")
	if err := os.WriteFile(frontmattered, []byte("---\nname: tool\ndescription: desc\n---\n# Tool\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	fellBack, err := (commandSkill{name: "tool", entry: config.LocalEntry{Command: printFileCommand(unfrontmattered), Output: config.CommandOutputStdout}}).materialize(skillsDir)
	if err != nil {
		t.Fatal(err)
	}
	if !fellBack {
		t.Fatal("expected fallback to skill name when no frontmatter and no description")
	}

	fellBack, err = (commandSkill{name: "tool", entry: config.LocalEntry{Command: printFileCommand(frontmattered), Output: config.CommandOutputStdout}}).materialize(skillsDir)
	if err != nil {
		t.Fatal(err)
	}
	if fellBack {
		t.Fatal("unexpected fallback when frontmatter exists")
	}

	fellBack, err = (commandSkill{name: "tool", entry: config.LocalEntry{Command: printFileCommand(unfrontmattered), Description: "custom", Output: config.CommandOutputStdout}}).materialize(skillsDir)
	if err != nil {
		t.Fatal(err)
	}
	if fellBack {
		t.Fatal("unexpected fallback when description is provided")
	}
}

func TestCommandSkillIdentityAndRestore(t *testing.T) {
	stdout := commandSkill{name: "tool", entry: config.LocalEntry{Command: "tool --skill", Check: "which tool", Output: config.CommandOutputStdout}}
	installer := commandSkill{name: "tool", entry: config.LocalEntry{Command: "tool --skill"}}
	if !stdout.syncRestores() || installer.syncRestores() {
		t.Fatal("only a command that prints its SKILL.md is restored by Sync")
	}
	if !stdout.sameSource(config.LocalEntry{Command: "tool --skill", Output: config.CommandOutputStdout, Description: "other"}) {
		t.Fatal("check and description are not part of the Source")
	}
	if stdout.sameSource(installer.entry) {
		t.Fatal("how the command delivers the Skill is part of the Source")
	}
}

// A stdout command Skill not yet on disk shows the description Sync will
// write over the one it prints: on one line, at most maxSkillDescription
// runes, as its SKILL.md will be read. Any other command Skill shows its
// declared description.
func TestCommandSkillDescriptionIsTheOneWritten(t *testing.T) {
	long := strings.Repeat("x", maxSkillDescription+10)
	stdout := func(description string) config.LocalEntry {
		return config.LocalEntry{Type: config.SkillCommand, Output: config.CommandOutputStdout, Description: description}
	}
	for _, tc := range []struct {
		name       string
		entry      config.LocalEntry
		want       string
		overridden bool
	}{
		{"stdout, multi-line", stdout("Line one\nline two\r\nthree"), "Line one line two three", true},
		{"stdout, long", stdout(long), long[:maxSkillDescription], true},
		{"stdout, none", stdout(""), "", false},
		{"installer", config.LocalEntry{Type: config.SkillCommand, Description: "Line one\nline two"}, "Line one\nline two", false},
	} {
		got := skillDescription("tool", tc.entry, "", false)
		if got.shown != tc.want || got.overridden != tc.overridden {
			t.Errorf("%s: skillDescription = %q, %v; want %q, %v", tc.name, got.shown, got.overridden, tc.want, tc.overridden)
		}
	}

	cfg, skillsDir, skillMd := stdoutCommandFixture(t, "---\nname: tool\ndescription: Printed.\n---\n# Tool\n")
	entry := cfg.Local["tool"]
	entry.Description = "Says \"hi\" to C:\\tmp\nover\ttwo lines"
	cfg.Local["tool"] = entry
	predicted := skillDescription("tool", entry, "", false)
	if _, err := applyPlan(t, cfg, skillsDir, "", SyncDecision{}, nil); err != nil {
		t.Fatal(err)
	}
	written := readSkillFrontmatter(skillMd).Description
	if written != predicted.shown {
		t.Fatalf("SKILL.md carries %q; predicted %q", written, predicted.shown)
	}
	if onDisk := skillDescription("tool", entry, written, true); onDisk != predicted {
		t.Fatalf("on disk = %+v; want the prediction %+v", onDisk, predicted)
	}
}
