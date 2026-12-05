package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/akunzai/skills-manager/internal/config"
	"github.com/akunzai/skills-manager/internal/models"
)

// treeSnapshot records every path under root with its content or link target,
// so a test can prove that an operation left the Scope untouched.
func treeSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	snapshot := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		switch {
		case entry.Type()&os.ModeSymlink != 0:
			target, linkErr := os.Readlink(path)
			snapshot[rel] = "link:" + target
			return linkErr
		case entry.IsDir():
			snapshot[rel] = "dir"
		default:
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			sum := sha256.Sum256(data)
			snapshot[rel] = hex.EncodeToString(sum[:])
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return snapshot
}

// planSyncFixture declares one remote Skill whose Cache is ready but whose
// Scope copy is missing, one local symlink Skill, and one command Skill whose
// check would leave a trace if it ran.
func planSyncFixture(t *testing.T) (cfg *config.Config, root, skillsDir, cacheDir, checkMarker string) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root = t.TempDir()
	skillsDir = filepath.Join(root, "skills")
	cacheDir = filepath.Join(root, "cache")
	origin := filepath.Join(root, "origin")
	writeLocalGitSkill(t, origin, "sample")
	if err := NewCache("owner/repo", origin, "", cacheDir).Refresh(false, "sample"); err != nil {
		t.Fatal(err)
	}

	local := filepath.Join(root, "local")
	mustWriteScopeStateTestFile(t, filepath.Join(local, "SKILL.md"), []byte("# Local\n"))
	checkMarker = filepath.Join(root, "check-ran")

	cfg = config.DefaultConfig()
	config.AddRemoteSkillEntry(cfg, "owner/repo", "sample", "sample", "git", origin)
	config.AddLocalSymlinkEntry(cfg, "local", local, "")
	config.AddLocalCommandEntry(cfg, "tool", config.LocalEntry{Command: "true", Check: "touch " + checkMarker})
	return cfg, root, skillsDir, cacheDir, checkMarker
}

func TestPlanSyncWritesNothing(t *testing.T) {
	cfg, root, skillsDir, cacheDir, checkMarker := planSyncFixture(t)
	before := treeSnapshot(t, root)

	plan, err := PlanSync(cfg, projectScope("", skillsDir, cacheDir))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) != 3 {
		t.Fatalf("plan items = %#v", plan.Items)
	}
	if after := treeSnapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("planning changed the Scope:\nbefore %#v\nafter  %#v", before, after)
	}
	if _, err := os.Stat(checkMarker); !os.IsNotExist(err) {
		t.Fatalf("planning ran a Skill-supplied check command: %v", err)
	}
	if plan.Summary(SyncDecision{}).Converged() {
		t.Fatal("a Scope with a missing Skill should not read as converged")
	}
}

func TestSyncPlanResolvesEachDecision(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	skillsDir, cacheDir, origin := filepath.Join(root, "skills"), filepath.Join(root, "cache"), filepath.Join(root, "origin")
	writeLocalGitSkill(t, origin, "drifted")
	writeLocalGitSkill(t, origin, "unknown")
	writeLocalGitSkill(t, origin, "missing")
	if err := NewCache("owner/repo", origin, "", cacheDir).Refresh(false, "drifted", "unknown", "missing"); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	for _, name := range []string{"drifted", "unknown", "missing"} {
		config.AddRemoteSkillEntry(cfg, "owner/repo", name, name, "git", origin)
	}
	if _, err := applyPlan(t, cfg, skillsDir, cacheDir, SyncDecision{}, nil); err != nil {
		t.Fatal(err)
	}
	// One Skill edited in place, one edited with its baseline forgotten, one
	// removed.
	if err := os.WriteFile(filepath.Join(skillsDir, "drifted", "SKILL.md"), []byte("manual\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillsDir, "unknown", "SKILL.md"), []byte("manual\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := newScopeStateStore(skillsDir)
	if err != nil {
		t.Fatal(err)
	}
	state, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	delete(state.Skills, "unknown")
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(skillsDir, "missing")); err != nil {
		t.Fatal(err)
	}

	plan, err := PlanSync(cfg, projectScope("", skillsDir, cacheDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		decision SyncDecision
		want     map[string]SyncAction
		summary  SyncSummary
	}{
		{SyncDecision{}, map[string]SyncAction{"drifted": SyncActionSkip, "unknown": SyncActionSkip, "missing": SyncActionMaterialize},
			SyncSummary{Configured: 3, Pending: 1, Blocked: 2, Forceable: true}},
		{SyncDecision{AllowUnknown: true}, map[string]SyncAction{"drifted": SyncActionSkip, "unknown": SyncActionMaterialize, "missing": SyncActionMaterialize},
			SyncSummary{Configured: 3, Pending: 2, Blocked: 1, Forceable: true}},
		{SyncDecision{Force: true}, map[string]SyncAction{"drifted": SyncActionMaterialize, "unknown": SyncActionMaterialize, "missing": SyncActionMaterialize},
			SyncSummary{Configured: 3, Pending: 3}},
	} {
		if got := plan.Summary(tc.decision); got != tc.summary {
			t.Fatalf("decision %+v summary = %+v, want %+v", tc.decision, got, tc.summary)
		}
		got := make(map[string]SyncAction, len(plan.Items))
		for _, item := range plan.Items {
			action, _ := item.Resolve(tc.decision)
			got[item.Name] = action
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("decision %+v resolved to %#v, want %#v", tc.decision, got, tc.want)
		}
	}
	if unknown := plan.Unknown(); len(unknown) != 1 || unknown[0].Name != "unknown" {
		t.Fatalf("plan.Unknown() = %#v", unknown)
	}
}

func TestSyncApplyNamesTheSkillWhoseAvailabilityFailed(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	skillsDir := filepath.Join(root, ".agents", "skills")
	local := filepath.Join(root, "local")
	mustWriteScopeStateTestFile(t, filepath.Join(local, "SKILL.md"), []byte("# Local\n"))
	// An unrelated tool left its own link where the Agent's Availability link
	// belongs, so applying Availability has to fail closed.
	unmanaged := filepath.Join(root, ".claude", "skills", "local")
	if err := os.MkdirAll(filepath.Dir(unmanaged), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(local, unmanaged); err != nil {
		t.Fatal(err)
	}

	cfg := config.DefaultConfig()
	config.AddLocalSymlinkEntry(cfg, "local", local, "")

	var failures []SyncEvent
	report, err := applyPlan(t, cfg, skillsDir, t.TempDir(), SyncDecision{}, func(ev SyncEvent) {
		if ev.Kind == SyncAvailabilityFailed {
			failures = append(failures, ev)
		}
	})
	if err != nil || report.Failed != 1 || report.Blocked != 0 {
		t.Fatalf("expected one failure, got err=%v failed=%d blocked=%d", err, report.Failed, report.Blocked)
	}
	if len(failures) != 1 || failures[0].Skill != "local" || failures[0].Err == nil {
		t.Fatalf("failure must name the Skill and say why: %#v", failures)
	}
}

func TestSyncApplyContinuesAfterMaterializeFailure(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	project := t.TempDir()
	repoDir := filepath.Join(project, "repo")
	good := filepath.Join(repoDir, "good")
	if err := os.MkdirAll(good, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(good, "SKILL.md"), []byte("# Good\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	skillsDir := filepath.Join(project, ".agents", "skills")
	cfg := config.DefaultConfig()
	config.AddRemoteSkillEntry(cfg, "owner/repo", "bad", "missing", "git", "")
	config.AddRemoteSkillEntry(cfg, "owner/repo", "good", "good", "git", "")
	plan := &SyncPlan{
		Sources: []string{"owner/repo"},
		Items: []SyncPlanItem{
			{
				Name: "bad", Kind: config.SkillRemote, Source: "owner/repo",
				CachePath: repoDir, NeedsWrite: true,
				Freshness: SkillFreshness{Name: "bad", Source: "owner/repo", Subpath: "missing", ScopePath: filepath.Join(skillsDir, "bad")},
			},
			{
				Name: "good", Kind: config.SkillRemote, Source: "owner/repo",
				CachePath: repoDir, NeedsWrite: true,
				Freshness: SkillFreshness{Name: "good", Source: "owner/repo", Subpath: "good", ScopePath: filepath.Join(skillsDir, "good")},
			},
		},
		cfg:          cfg,
		scope:        projectScope("", skillsDir, ""),
		availability: NewAvailability(cfg, projectScope("", skillsDir, "")),
	}
	var kinds []string
	report, err := plan.Apply(SyncDecision{}, func(ev SyncEvent) { kinds = append(kinds, ev.Kind) })
	if err != nil {
		t.Fatal(err)
	}
	if report.Failed != 1 {
		t.Fatalf("failed=%d events=%#v", report.Failed, kinds)
	}
	if !slices.Contains(kinds, SyncPathMissing) || !slices.Contains(kinds, SyncMaterialized) {
		t.Fatalf("event kinds = %#v", kinds)
	}
	if _, err := os.Stat(filepath.Join(skillsDir, "good", "SKILL.md")); err != nil {
		t.Fatal("good Skill was not Materialized after prior failure")
	}
}

// A Scope state that became unreadable after the plan read it is reported
// once, like one the plan could not read: the Skill is still applied, its
// Baseline is not recorded, and the state is left as it is. The Sync is
// incomplete, but no Skill failed.
func TestSyncApplyReportsScopeStateUnreadableSincePlanning(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	project := t.TempDir()
	repoDir := filepath.Join(project, "repo")
	mustWriteScopeStateTestFile(t, filepath.Join(repoDir, "good", "SKILL.md"), []byte("# Good\n"))
	skillsDir := filepath.Join(project, ".agents", "skills")
	cfg := config.DefaultConfig()
	config.AddRemoteSkillEntry(cfg, "owner/repo", "good", "good", "git", "")
	plan := &SyncPlan{
		Sources: []string{"owner/repo"},
		Items: []SyncPlanItem{{
			Name: "good", Kind: config.SkillRemote, Source: "owner/repo",
			CachePath: repoDir, NeedsWrite: true,
			Freshness: SkillFreshness{Name: "good", Source: "owner/repo", Subpath: "good", ScopePath: filepath.Join(skillsDir, "good")},
		}},
		cfg:          cfg,
		scope:        projectScope("", skillsDir, ""),
		availability: NewAvailability(cfg, projectScope("", skillsDir, "")),
	}
	statePath, bad := writeUnreadableScopeState(t, skillsDir)

	var kinds []string
	report, err := plan.Apply(SyncDecision{}, func(ev SyncEvent) { kinds = append(kinds, ev.Kind) })
	if err != nil {
		t.Fatal(err)
	}
	if report.Failed != 0 || report.State != StateFail || !slices.Contains(kinds, SyncStateFailed) {
		t.Fatalf("failed=%d state=%v events=%#v; want the Scope state failed, not the Skill", report.Failed, report.State, kinds)
	}
	if got := report.Summary().Convergence(); got != Incomplete {
		t.Fatalf("Convergence = %v; want incomplete", got)
	}
	if _, err := os.Stat(filepath.Join(skillsDir, "good", "SKILL.md")); err != nil {
		t.Fatalf("the Skill must still be Materialized: %v", err)
	}
	if got, _ := os.ReadFile(statePath); string(got) != string(bad) {
		t.Fatalf("Scope state = %q; an unreadable state must never be rewritten", got)
	}
}

// A Scope that declares no remote Skill has no Baseline to record, so an
// unreadable Scope state is a warning event, not a failure (ADR-0002).
func TestSyncApplyWarnsOnUnreadableScopeStateWithoutRemoteSkills(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	skillsDir := filepath.Join(root, "skills")
	local := filepath.Join(root, "local")
	mustWriteScopeStateTestFile(t, filepath.Join(local, "SKILL.md"), []byte("# Local\n"))
	cfg := config.DefaultConfig()
	config.AddLocalSymlinkEntry(cfg, "local", local, "")
	writeUnreadableScopeState(t, skillsDir)
	plan, err := PlanSync(cfg, projectScope("", skillsDir, filepath.Join(root, "cache")))
	if err != nil {
		t.Fatal(err)
	}
	if summary := plan.Summary(SyncDecision{}); summary.State != StateWarn || summary.Convergence() == Incomplete {
		t.Fatalf("summary = %+v; want an unreadable state that is not a failure", summary)
	}

	var kinds []string
	report, err := plan.Apply(SyncDecision{}, func(ev SyncEvent) { kinds = append(kinds, ev.Kind) })
	if err != nil {
		t.Fatal(err)
	}

	if report.Failed != 0 || !report.Summary().Converged() || !slices.Contains(kinds, SyncStateUnreadable) || slices.Contains(kinds, SyncStateFailed) {
		t.Fatalf("failed=%d state=%v events=%#v; want a warning, not a failure", report.Failed, report.State, kinds)
	}
}

func TestPlanSyncTreatsInstalledCommandSkillAsConverged(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	skillsDir := filepath.Join(root, "skills")
	cfg := config.DefaultConfig()
	// Codex is Automatically available, so no Availability link is managed and
	// the command Skill is the only thing the plan can call work.
	cfg.Settings.DefaultAgents = []string{"codex"}
	config.AddLocalCommandEntry(cfg, "tool", config.LocalEntry{Command: "install-tool", Check: "which tool"})

	plan, err := PlanSync(cfg, projectScope("", skillsDir, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Pending(SyncDecision{})) != 1 {
		t.Fatal("a command Skill missing from the Scope is work to do")
	}

	mustWriteScopeStateTestFile(t, filepath.Join(skillsDir, "tool", "SKILL.md"), []byte("# Tool\n"))
	plan, err = PlanSync(cfg, projectScope("", skillsDir, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Summary(SyncDecision{}).Converged() {
		t.Fatalf("an installed command Skill must not keep the gate red: %#v", plan.Pending(SyncDecision{}))
	}
}

func TestPlanRemoteItem(t *testing.T) {
	cache, head := refreshedCache(t)
	drift := AvailabilityDrift{Skill: "sample", Missing: []string{"codex"}}
	skill := SkillFreshness{Name: "sample", Source: "owner/repo", Subpath: "sample", ScopePath: "/scope/sample"}
	for _, tc := range []struct {
		name      string
		status    SkillFreshnessStatus
		err       string
		wantWrite bool
		wantBlock SyncBlock
		wantErr   bool
	}{
		{name: "in sync", status: SkillInSync},
		{name: "missing", status: SkillMissing, wantWrite: true},
		{name: "cache update", status: SkillCacheUpdateAvailable, wantWrite: true},
		{name: "unknown baseline", status: SkillUnknownBaseline, wantWrite: true, wantBlock: SyncBlockUnknownBaseline},
		{name: "local drift", status: SkillLocalDrift, wantBlock: SyncBlockLocalDrift},
		{name: "not cached", status: SkillNotCached, wantBlock: SyncBlockCacheMissing},
		{name: "error", status: SkillError, err: "boom", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			freshness := skill
			freshness.Status = tc.status
			freshness.Error = tc.err
			item := planRemoteItem("owner/repo", cache, freshness, drift)
			if item.Kind != config.SkillRemote || item.Name != "sample" || item.Source != "owner/repo" {
				t.Fatalf("identity = %+v", item)
			}
			if item.CachePath != cache.dir() || item.LocalSHA != head {
				t.Fatalf("CachePath=%q LocalSHA=%q", item.CachePath, item.LocalSHA)
			}
			if !reflect.DeepEqual(item.Freshness, freshness) {
				t.Fatalf("Freshness = %+v; want %+v", item.Freshness, freshness)
			}
			if !reflect.DeepEqual(item.Drift, drift) {
				t.Fatalf("Drift = %+v; want %+v", item.Drift, drift)
			}
			if item.NeedsWrite != tc.wantWrite {
				t.Fatalf("NeedsWrite = %v; want %v", item.NeedsWrite, tc.wantWrite)
			}
			if item.Block != tc.wantBlock {
				t.Fatalf("Block = %q; want %q", item.Block, tc.wantBlock)
			}
			if tc.wantErr {
				if item.Err == "" {
					t.Fatal("Err is empty; want the classified error")
				}
			} else if item.Err != "" {
				t.Fatalf("Err = %q; want empty", item.Err)
			}
		})
	}
}

func TestPlanRemoteItemRemovedUpstreamReason(t *testing.T) {
	cache, _ := refreshedCache(t)
	drift := AvailabilityDrift{Skill: "sample"}
	defaultBranch := cache.resolvedBranch()

	// Case 1: subpath with auto-resolved default branch
	freshnessDefault := SkillFreshness{Name: "sample", Source: "owner/repo", Subpath: "skills/sample", Status: SkillRemovedUpstream}
	itemDefault := planRemoteItem("owner/repo", cache, freshnessDefault, drift)
	if itemDefault.Block != SyncBlockRemovedUpstream {
		t.Fatalf("Block = %q; want %q", itemDefault.Block, SyncBlockRemovedUpstream)
	}
	wantReasonDefault := fmt.Sprintf("subpath \"skills/sample\" not in Source owner/repo (default branch %s)", defaultBranch)
	if itemDefault.BlockReason != wantReasonDefault {
		t.Fatalf("BlockReason = %q; want %q", itemDefault.BlockReason, wantReasonDefault)
	}
	if itemDefault.BlockNext != "rm sample" {
		t.Fatalf("BlockNext = %q; want %q", itemDefault.BlockNext, "rm sample")
	}

	// Case 2: subpath with explicitly configured branch
	cacheExplicit := NewCache("owner/repo", cache.url, "feature-x", cache.cacheDir)
	freshnessExplicit := SkillFreshness{Name: "sample", Source: "owner/repo", Subpath: "skills/sample", Status: SkillRemovedUpstream}
	itemExplicit := planRemoteItem("owner/repo", cacheExplicit, freshnessExplicit, drift)
	wantReasonExplicit := `subpath "skills/sample" not in Source owner/repo (branch feature-x)`
	if itemExplicit.BlockReason != wantReasonExplicit {
		t.Fatalf("BlockReason = %q; want %q", itemExplicit.BlockReason, wantReasonExplicit)
	}

	// Case 3: root subpath "." with explicit branch
	freshnessRoot := SkillFreshness{Name: "sample", Source: "owner/repo", Subpath: ".", Status: SkillRemovedUpstream}
	itemRoot := planRemoteItem("owner/repo", cacheExplicit, freshnessRoot, drift)
	wantReasonRoot := `no longer in Source owner/repo (branch feature-x)`
	if itemRoot.BlockReason != wantReasonRoot {
		t.Fatalf("BlockReason = %q; want %q", itemRoot.BlockReason, wantReasonRoot)
	}
}

// A just-declared Skill, from Add or the new name of a Rename, is written
// whatever the Scope holds: Add has already asked before overwriting, and a
// Rename has already protected the old copy.
func TestPlanDeclaredRemoteItemIsAlwaysWritten(t *testing.T) {
	drift := AvailabilityDrift{Skill: "sample", Missing: []string{"codex"}}
	skill := SkillFreshness{Name: "sample", Source: "owner/repo", Subpath: "sample", ScopePath: "/scope/sample"}

	cache, head := refreshedCache(t)

	item := newRemotePlanner(config.DefaultConfig(), "", "", &Baselines{}).declared("owner/repo", cache, skill, drift)

	want := SyncPlanItem{
		Name: "sample", Kind: config.SkillRemote, Source: "owner/repo",
		Drift: drift, Freshness: skill, CachePath: cache.dir(), LocalSHA: head, cache: cache,
		cacheIdentity: cache.dir(), NeedsWrite: true,
	}
	if !reflect.DeepEqual(item, want) {
		t.Fatalf("item = %+v; want %+v", item, want)
	}
	if action, block := item.Resolve(SyncDecision{}); action != SyncActionMaterialize || block != SyncBlockNone {
		t.Fatalf("Resolve = %q, %q; want materialize", action, block)
	}
}

// Whether --force would help is asked of the decision Apply applied, not the
// one the caller started from: allowing the unknown baseline leaves nothing
// for --force to lift.
func TestSyncReportSummaryUsesTheAppliedDecision(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	skillsDir, cacheDir, origin := filepath.Join(root, "skills"), filepath.Join(root, "cache"), filepath.Join(root, "origin")
	writeLocalGitSkill(t, origin, "unknown")
	if err := NewCache("owner/repo", origin, "", cacheDir).Refresh(false, "unknown"); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	config.AddRemoteSkillEntry(cfg, "owner/repo", "unknown", "unknown", "git", origin)
	if _, err := applyPlan(t, cfg, skillsDir, cacheDir, SyncDecision{}, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillsDir, "unknown", "SKILL.md"), []byte("manual\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := newScopeStateStore(skillsDir)
	if err != nil {
		t.Fatal(err)
	}
	state, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	delete(state.Skills, "unknown")
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanSync(cfg, projectScope("", skillsDir, cacheDir))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := plan.Summary(SyncDecision{}), (SyncSummary{Configured: 1, Blocked: 1, Forceable: true}); got != want {
		t.Fatalf("plan summary = %+v, want %+v", got, want)
	}

	report, err := plan.Apply(SyncDecision{AllowUnknown: true}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := report.Summary(), (SyncSummary{Configured: 1}); got != want || !got.Converged() {
		t.Fatalf("report summary = %+v, want %+v and converged", got, want)
	}
}

func TestSyncPreviewRetainsRefusalSnapshotWhileApplyReadsCurrentPaths(t *testing.T) {
	root := t.TempDir()
	skillsDir := filepath.Join(root, ".agents", "skills")
	configPath := filepath.Join(root, ".agents", "skills.json")
	cfg := config.DefaultConfig()
	cfg.Settings.DefaultAgents = []string{"claude-code", "continue"}
	config.AddLocalCommandEntry(cfg, "sample", config.LocalEntry{Command: "exit 0"})
	if err := os.MkdirAll(filepath.Join(skillsDir, "sample"), 0o755); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(root, ".claude", "skills", "sample")
	if err := os.MkdirAll(foreign, 0o755); err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(root, ".continue", "skills")
	if err := os.MkdirAll(filepath.Dir(blocked), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blocked, []byte("blocked"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanSync(cfg, projectScope(configPath, skillsDir, filepath.Join(root, "cache")))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(foreign); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	failed := plan.Failed(SyncDecision{})
	if len(failed) != 1 || plan.Summary(SyncDecision{}).Failed != 1 {
		t.Fatalf("failed=%v; preview lost its observation", failed)
	}
	refusal := failed[0].Drift.Refusal()
	next, ok := errors.AsType[NextCommand](refusal)
	if !ok || next.Command != "doctor --fix" || !strings.Contains(refusal.Error(), blocked) {
		t.Fatalf("refusal=%v; preview lost a cause or remedy", refusal)
	}
	report, err := plan.Apply(SyncDecision{}, nil)
	if err != nil || report.Failed != 0 {
		t.Fatalf("report=%v err=%v; Apply must use current paths", report, err)
	}
}

// Scope kind is the flag choice (ADR-0012): a Global Scope whose skills
// directory was moved with --skills-dir still links its home's Agent
// directories, never ones beside the moved directory.
func TestSyncAtGlobalScopeWithMovedSkillsDirLinksTheHomeAgentDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGENTS_HOME", "")
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	work := filepath.Join(home, "work")
	mustWriteScopeStateTestFile(t, filepath.Join(work, "src", "mine", "SKILL.md"), []byte("---\nname: mine\ndescription: Mine\n---\n"))
	cfg := config.DefaultConfig()
	cfg.Local["mine"] = config.LocalEntry{Type: "symlink", Source: "~/work/src/mine"}
	scope := models.NewGlobalScope(filepath.Join(work, "skills.json"), filepath.Join(work, "skills"), t.TempDir())

	plan, err := PlanSync(cfg, scope)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(SyncDecision{}, nil); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "mine", "SKILL.md")); err != nil {
		t.Errorf("Claude Code's home directory does not read mine: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(work, ".claude")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Sync wrote an Agent directory beside the moved skills directory: %v", err)
	}
}

// A declared Source inside the skills directory that is gone, such as one a
// self-link replaced, has nothing left to keep: it is a missing Source, and
// Inventory does not call it Illegal-local either.
func TestPlanSyncTreatsAGoneSourceInsideTheSkillsDirectoryAsMissing(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, shape := range []string{"self-link", "gone"} {
		t.Run(shape, func(t *testing.T) {
			skillsDir := filepath.Join(t.TempDir(), ".agents", "skills")
			if err := os.MkdirAll(skillsDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if shape == "self-link" {
				if err := os.Symlink("mine", filepath.Join(skillsDir, "mine")); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			}
			cfg := config.DefaultConfig()
			config.AddLocalSymlinkEntry(cfg, "mine", filepath.Join(skillsDir, "mine"), "")
			scope := projectScope("", skillsDir, "")

			plan, err := PlanSync(cfg, scope)
			if err != nil {
				t.Fatal(err)
			}
			if _, block := plan.Items[0].Resolve(SyncDecision{}); block != SyncBlockSourceMissing {
				t.Fatalf("block %q; want %q", block, SyncBlockSourceMissing)
			}
			inv, err := LoadInventory(cfg, scope)
			if err != nil {
				t.Fatal(err)
			}
			if got := inv.IllegalLocal(); len(got) != 0 {
				t.Fatalf("IllegalLocal = %#v; a gone Source is not Illegal-local", got)
			}
		})
	}
}

// A local Source inside the skills directory is blocked by the plan itself,
// under every decision, so no preview promises a link apply would refuse.
func TestPlanSyncBlocksAnIllegalLocalSourceUnderEveryDecision(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	skillsDir := filepath.Join(t.TempDir(), ".agents", "skills")
	mustWriteScopeStateTestFile(t, filepath.Join(skillsDir, "mine", "SKILL.md"), []byte("# Mine\n"))
	cfg := config.DefaultConfig()
	config.AddLocalSymlinkEntry(cfg, "mine", filepath.Join(skillsDir, "mine"), "")

	plan, err := PlanSync(cfg, projectScope("", skillsDir, ""))
	if err != nil {
		t.Fatal(err)
	}
	for _, decision := range []SyncDecision{{}, {Force: true}, {Force: true, AllowUnknown: true}} {
		if action, block := plan.Items[0].Resolve(decision); action != SyncActionSkip || block != SyncBlockIllegalLocal {
			t.Fatalf("decision %+v: action %q block %q; want skip on illegal_local", decision, action, block)
		}
	}
	if plan.Summary(SyncDecision{Force: true}).Converged() {
		t.Fatal("a blocked Skill leaves the Scope unconverged")
	}
}
