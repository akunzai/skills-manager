package engine

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/akunzai/skills-manager/internal/config"
	"github.com/akunzai/skills-manager/internal/models"
)

// SyncAction is what Apply does with one planned Skill.
type SyncAction string

const (
	SyncActionNone        SyncAction = "none"
	SyncActionMaterialize SyncAction = "materialize"
	SyncActionSymlink     SyncAction = "symlink"
	SyncActionCommand     SyncAction = "command"
	SyncActionSkip        SyncAction = "skip"
	// SyncActionRename migrates a Skill its Source renamed: Config, the new
	// Skill, and removal of the old copy (ADR 0007).
	SyncActionRename SyncAction = "rename"
)

// SyncBlock is what stands between a planned Skill and being written. Only
// local drift and an unknown baseline can be lifted by a SyncDecision; the
// rest are refusals whatever the user answers.
type SyncBlock string

const (
	SyncBlockNone            SyncBlock = ""
	SyncBlockLocalDrift      SyncBlock = SyncBlock(SkillLocalDrift)
	SyncBlockUnknownBaseline SyncBlock = SyncBlock(SkillUnknownBaseline)
	SyncBlockSourceMissing   SyncBlock = "source_missing"
	SyncBlockCacheMissing    SyncBlock = "cache_missing"
	// SyncBlockRemovedUpstream is a Skill its Source no longer has and no
	// Skill replaces. Only rm resolves it.
	SyncBlockRemovedUpstream SyncBlock = "removed_upstream"
	// SyncBlockRenameOccupied is a rename whose new name is already occupied
	// on the skills directory by something Config does not declare.
	SyncBlockRenameOccupied SyncBlock = "rename_target_occupied"
	// SyncBlockIllegalLocal is a local symlink whose Source resolves inside
	// the skills directory, where its link would have to replace the Source
	// itself. Only editing Config resolves it.
	SyncBlockIllegalLocal SyncBlock = "illegal_local"
)

// SyncDecision is the user's answer to the blocks a plan reports. It reaches
// the plan as a pure transformation: resolving a plan under a decision never
// observes the filesystem a second time.
type SyncDecision struct {
	Force        bool
	AllowUnknown bool
}

// SyncPlanItem is one declared Skill as observed, with everything Apply needs
// to act on it. Items are flat and carry their Source; grouping by Source is
// presentation.
type SyncPlanItem struct {
	Name   string
	Kind   config.SkillKind
	Source string

	// Block is what was observed to stand in the way. Resolve decides whether
	// the decision lifts it; BlockReason carries any detail worth printing,
	// and BlockNext the skills command that clears it, if one does.
	Block       SyncBlock
	BlockReason string
	BlockNext   string
	// Err is an observation that leaves the Skill unactionable regardless of
	// the decision, such as a Cache that cannot be read.
	Err string
	// Drift is declared Availability measured against the filesystem.
	Drift AvailabilityDrift

	// Remote Skills. CachePath is the Source's Cache working copy, the root
	// the Skill's Subpath is resolved against, and LocalSHA the commit it had
	// checked out when planned; Freshness carries the Skill's own path inside
	// it.
	Freshness SkillFreshness
	CachePath string
	LocalSHA  string
	cache     sourceCache
	// cacheIdentity is what the Skill's Baseline records it was applied
	// from.
	cacheIdentity string
	// NeedsWrite is set when the Cache is not known to match the Scope copy.
	NeedsWrite bool
	// RenameTargetDeclared is set on a rename whose new name the Scope
	// already declares: the rename only drops the old Skill.
	RenameTargetDeclared bool
	// renamed is a rename's new Skill, planned and verified with the rename.
	renamed *SyncPlanItem
	// Signed is whether the Cache copy verified against a signature, and
	// Unverified why it did not when it is applied as Trusted content.
	Signed     bool
	Unverified string
	// tree is the Cache tree id of a Skill its signature blocks, which
	// Trusted content would record.
	tree string

	// Local symlink Skills.
	SourcePath  string
	LinkPath    string
	LinkTarget  string
	linkCurrent bool

	// Command Skills. Declared is the Skill's declaration in Config, and
	// WritePath the SKILL.md applying writes when its command prints it.
	// installed records whether the Skill is already present in the Scope;
	// an installer's own state is not observable without running its check,
	// which planning must not do.
	Declared  config.LocalEntry
	WritePath string
	installed bool
}

// Resolve is what this item does under decision.
func (item SyncPlanItem) Resolve(decision SyncDecision) (SyncAction, SyncBlock) {
	switch item.Block {
	case SyncBlockSourceMissing, SyncBlockCacheMissing, SyncBlockRemovedUpstream, SyncBlockRenameOccupied, SyncBlockSignature, SyncBlockIllegalLocal:
		return SyncActionSkip, item.Block
	case SyncBlockLocalDrift:
		if !decision.Force {
			return SyncActionSkip, item.Block
		}
	case SyncBlockUnknownBaseline:
		if !decision.Force && !decision.AllowUnknown {
			return SyncActionSkip, item.Block
		}
	}
	switch item.Kind {
	case config.SkillSymlink:
		return SyncActionSymlink, SyncBlockNone
	case config.SkillCommand:
		return SyncActionCommand, SyncBlockNone
	}
	if item.Freshness.Status == SkillRenamed {
		return SyncActionRename, SyncBlockNone
	}
	if item.NeedsWrite || decision.Force {
		return SyncActionMaterialize, SyncBlockNone
	}
	return SyncActionNone, SyncBlockNone
}

// Changes reports whether acting on this item would alter the Scope, which a
// preview and the Pending count both read. A command Skill already present in
// the Scope does not count: its installer is guarded by its own check, and
// running that check to find out is exactly what planning must not do.
func (item SyncPlanItem) Changes(action SyncAction) bool {
	switch action {
	case SyncActionMaterialize, SyncActionRename:
		return true
	case SyncActionCommand:
		return !item.installed
	case SyncActionSymlink:
		return !item.linkCurrent
	}
	return false
}

// SyncPlan is every declared Skill of one Scope, observed once. It is the same
// value from preview through confirmation to Apply: the decision the user makes
// in between is applied to the plan, not re-derived from the filesystem.
type SyncPlan struct {
	Sources []string
	Items   []SyncPlanItem
	// StateError is why the Scope state could not be read. StateVerdict says
	// whether it is a failure (ADR-0002).
	StateError string

	cfg          *config.Config
	scope        models.Scope
	availability *Availability
	planner      *remotePlanner
}

// PlanSync observes the Scope and derives what Sync would do. It writes
// nothing, and runs no Skill-supplied command. Apply saves Config to
// the Scope's ConfigPath when it migrates a renamed Skill.
func PlanSync(cfg *config.Config, scope models.Scope) (*SyncPlan, error) {
	if cfg == nil {
		cfg = config.DefaultConfig()
	}
	scope = withScopeDefaults(scope)
	configPath, skillsDir, cacheDir := scope.ConfigPath, scope.SkillsDir, scope.CacheDir
	snapshot, err := InspectFreshness(cfg, skillsDir, cacheDir, FreshnessOptions{ObserveScope: true})
	if err != nil {
		return nil, err
	}
	availability := NewAvailability(cfg, scope)
	occupancy := availability.ObserveOccupancy()
	plan := &SyncPlan{
		StateError:   snapshot.StateError,
		cfg:          cfg,
		scope:        scope,
		availability: availability,
		planner:      newRemotePlanner(cfg, configPath, cacheDir, OpenBaselines(skillsDir)),
	}
	for _, repository := range snapshot.Repositories {
		plan.Sources = append(plan.Sources, repository.Source)
		for _, skill := range repository.Skills {
			plan.Items = append(plan.Items, plan.planner.reconcile(skillsDir, repository.Source, repository.cache, skill, occupancy.Drift(skill.Name)))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(cfg.Local)) {
		if cfg.Local[name].Type != config.SkillSymlink {
			continue
		}
		plan.Items = append(plan.Items, planLocalItem(cfg, scope, occupancy.Drift(name), name))
	}
	for _, name := range slices.Sorted(maps.Keys(cfg.Local)) {
		if cfg.Local[name].Type != config.SkillCommand {
			continue
		}
		plan.Items = append(plan.Items, planLocalItem(cfg, scope, occupancy.Drift(name), name))
	}
	return plan, nil
}

// baseRemoteItem is the part of a remote item every plan shares; only
// planRemoteItem and remotePlanner call it. It asks cache where it is and
// which commit it has checked out.
func baseRemoteItem(source string, cache sourceCache, skill SkillFreshness, drift AvailabilityDrift) SyncPlanItem {
	return SyncPlanItem{
		Name:          skill.Name,
		Kind:          config.SkillRemote,
		Source:        source,
		Drift:         drift,
		Freshness:     skill,
		CachePath:     cache.dir(),
		LocalSHA:      cache.appliedCommit(skill.Subpath),
		cache:         cache,
		cacheIdentity: cache.identity(),
	}
}

// planRemoteItem is what a declared remote Skill's classified Freshness
// alone says Sync should do; remotePlanner.reconcile adds its signature.
func planRemoteItem(source string, cache sourceCache, skill SkillFreshness, drift AvailabilityDrift) SyncPlanItem {
	item := baseRemoteItem(source, cache, skill, drift)
	item.NeedsWrite = skill.Status == SkillMissing || skill.Status == SkillCacheUpdateAvailable || skill.Status == SkillUnknownBaseline
	switch skill.Status {
	case SkillLocalDrift:
		item.Block = SyncBlockLocalDrift
	case SkillUnknownBaseline:
		item.Block = SyncBlockUnknownBaseline
	}
	switch skill.Status {
	case SkillRemovedUpstream:
		item.Block = SyncBlockRemovedUpstream
		branchDesc := cache.where()
		if skill.Subpath != "" && skill.Subpath != "." {
			item.BlockReason = fmt.Sprintf("subpath %q not in Source %s%s", skill.Subpath, source, branchDesc)
		} else {
			item.BlockReason = fmt.Sprintf("no longer in Source %s%s", source, branchDesc)
		}
		item.BlockNext = "rm " + skill.Name
		return item
	case SkillRenamed:
		return item
	}
	// A Cache that was never fetched is a Block: Update is the way
	// out, and no decision here can substitute for it. A Cache that
	// cannot be read is a genuine failure.
	if err := skill.validateCache(); err != nil {
		if next, ok := errors.AsType[NextCommand](err); ok {
			item.Block = SyncBlockCacheMissing
			item.BlockReason, item.BlockNext = next.Reason, next.Command
		} else {
			item.Err = err.Error()
		}
	}
	return item
}

// planRename decides what stands in the way of migrating a renamed Skill. The
// old copy is protected like any Scope copy: Drift and an unknown baseline
// block the whole rename, so Config never names a Skill Sync did not write.
func planRename(cfg *config.Config, skillsDir string, item SyncPlanItem) SyncPlanItem {
	skill := item.Freshness
	_, _, item.RenameTargetDeclared = config.FindSkillSource(cfg, skill.RenamedTo)
	switch skill.ScopeCopy {
	case ScopeCopyDrift:
		item.Block = SyncBlockLocalDrift
	case ScopeCopyUnknown:
		item.Block = SyncBlockUnknownBaseline
	}
	if !item.RenameTargetDeclared {
		if _, err := os.Lstat(filepath.Join(skillsDir, skill.RenamedTo)); err == nil {
			item.Block = SyncBlockRenameOccupied
			item.BlockReason = fmt.Sprintf("%s is already on %s and not declared in Config", skill.RenamedTo, skillsDir)
		}
	}
	return item
}

// planLocalItem observes one declared local Skill. Add reuses it so a newly
// declared Skill is Materialized exactly the way Sync would.
//
// It takes the Config, the Scope and the observed Drift rather than an
// *Availability, because it needs none of that type's behavior: it used to
// take one and reach through it for cfg and skillsDir, which read as a
// dependency it does not have.
func planLocalItem(cfg *config.Config, scope models.Scope, drift AvailabilityDrift, name string) SyncPlanItem {
	skillsDir := scope.SkillsDir
	info := cfg.Local[name]
	item := SyncPlanItem{
		Name:   name,
		Source: "local",
		Drift:  drift,
	}
	if info.Type == config.SkillCommand {
		item.Kind = config.SkillCommand
		item.Declared = info
		command := commandSkill{name: name, entry: info}
		item.WritePath = command.writePath(skillsDir)
		item.installed = command.installed(skillsDir)
		return item
	}
	absSource := scope.ResolveLocalSource(info.Source)
	item.Kind = config.SkillSymlink
	item.SourcePath = absSource
	item.LinkPath = filepath.Join(skillsDir, name)
	item.LinkTarget = scope.LocalSymlinkTarget(absSource)
	// Inventory reports the same Skill as Illegal-local. A Source inside the
	// skills directory that is gone falls through to SourceMissing, so a
	// preview never promises a link MaterializeLocalSymlink would refuse.
	if models.LocalSourceIsIllegal(absSource, skillsDir) {
		item.Block = SyncBlockIllegalLocal
		item.BlockReason = fmt.Sprintf("local source %s is inside the skills directory; delete the local entry for %s from skills.json and leave the directory", models.ToTildePath(absSource), name)
		return item
	}
	if _, err := os.Stat(absSource); err != nil {
		item.Block = SyncBlockSourceMissing
		return item
	}
	target, err := os.Readlink(item.LinkPath)
	item.linkCurrent = err == nil && target == item.LinkTarget
	return item
}

// Unknown is the Skills whose Scope copy has no recorded baseline. Sync asks
// about these before it will overwrite them.
func (plan *SyncPlan) Unknown() []SkillFreshness {
	var unknown []SkillFreshness
	for _, item := range plan.Items {
		if item.Block == SyncBlockUnknownBaseline {
			unknown = append(unknown, item.Freshness)
		}
	}
	return unknown
}

// Pending is the Skills that Apply would change under decision.
func (plan *SyncPlan) Pending(decision SyncDecision) []SyncPlanItem {
	var pending []SyncPlanItem
	for _, item := range plan.Items {
		action, _ := item.Resolve(decision)
		if item.Err != "" || action == SyncActionSkip || (item.Drift.Refusal() != nil) {
			continue
		}
		if item.Changes(action) || item.Drift.Reconcilable() {
			pending = append(pending, item)
		}
	}
	return pending
}

// Blocked is the Skills Apply would refuse to act on under decision, and that
// a decision or another command could still unblock.
func (plan *SyncPlan) Blocked(decision SyncDecision) []SyncPlanItem {
	var blocked []SyncPlanItem
	for _, item := range plan.Items {
		if item.Err != "" {
			continue
		}
		if action, _ := item.Resolve(decision); action == SyncActionSkip {
			blocked = append(blocked, item)
		}
	}
	return blocked
}

// Forceable reports whether --force would lift any block under decision.
// Other blocks — a missing Cache, a Skill removed upstream, an occupied rename
// target — each name their own way out.
func (plan *SyncPlan) Forceable(decision SyncDecision) bool {
	for _, item := range plan.Blocked(decision) {
		if item.Block == SyncBlockLocalDrift || item.Block == SyncBlockUnknownBaseline {
			return true
		}
	}
	return false
}

// Failed is the Skills whose observation itself did not succeed, and those
// Apply would reach but whose Availability it would refuse (ADR-0002). A
// refused Skill that is blocked under decision stays blocked: Apply never
// reaches its Availability.
func (plan *SyncPlan) Failed(decision SyncDecision) []SyncPlanItem {
	var failed []SyncPlanItem
	for _, item := range plan.Items {
		if item.Err != "" {
			failed = append(failed, item)
			continue
		}
		if action, _ := item.Resolve(decision); action != SyncActionSkip && (item.Drift.Refusal() != nil) {
			failed = append(failed, item)
		}
	}
	return failed
}

// SyncSummary is where a Scope stands against its Config: how many Skills it
// declares, how many a Sync would still change, refuses, or cannot act on,
// and whether --force would lift a refusal. A plan summarizes it before
// Apply, a SyncReport after. The CLI words it and picks the exit code
// (ADR-0002).
type SyncSummary struct {
	Configured int
	Pending    int
	Blocked    int
	// Failed counts Skills only, not the Scope state verdict.
	Failed    int
	Forceable bool
	// State is the Scope state verdict: StateFail when Baselines the Sync
	// needed could not be recorded.
	State StateVerdict
}

// Convergence is what the Sync leaves of its Scope: a failed Skill or an
// unrecorded Baseline leaves the work incomplete, and a Skill still to change
// or refused leaves the Scope unreconciled.
func (s SyncSummary) Convergence() Convergence {
	switch {
	case s.Failed > 0:
		return Incomplete
	case s.Pending > 0 || s.Blocked > 0:
		return max(Unreconciled, stateConvergence(s.State))
	default:
		return stateConvergence(s.State)
	}
}

// Converged reports whether the Scope matches its Config: nothing to change,
// nothing refused, nothing broken.
func (s SyncSummary) Converged() bool {
	return s.Convergence() == Converged
}

// Summary is where the Scope stands if Apply ran under decision.
func (plan *SyncPlan) Summary(decision SyncDecision) SyncSummary {
	return SyncSummary{
		Configured: len(plan.Names()),
		Pending:    len(plan.Pending(decision)),
		Blocked:    len(plan.Blocked(decision)),
		Failed:     len(plan.Failed(decision)),
		Forceable:  plan.Forceable(decision),
		State:      plan.StateVerdict(),
	}
}

// StateVerdict is what the Scope state the plan observed means for applying
// it (ADR-0002).
func (plan *SyncPlan) StateVerdict() StateVerdict {
	return plan.plannedBaselines().Verdict(plan.needsBaselines())
}

// needsBaselines reports whether applying the plan records or compares a
// Baseline: whether it declares a remote Skill.
func (plan *SyncPlan) needsBaselines() bool {
	return slices.ContainsFunc(plan.Items, func(item SyncPlanItem) bool { return item.Kind == config.SkillRemote })
}

// Names is every declared Skill in the plan, sorted.
func (plan *SyncPlan) Names() []string {
	names := make(map[string]struct{}, len(plan.Items))
	for _, item := range plan.Items {
		names[item.Name] = struct{}{}
	}
	return slices.Sorted(maps.Keys(names))
}

// SourceItems is the remote Skills declared for one Source, in plan order.
func (plan *SyncPlan) SourceItems(source string) []SyncPlanItem {
	var items []SyncPlanItem
	for _, item := range plan.Items {
		if item.Kind == config.SkillRemote && item.Source == source {
			items = append(items, item)
		}
	}
	return items
}

// LocalItems is the local symlink and command Skills, in plan order.
func (plan *SyncPlan) LocalItems() []SyncPlanItem {
	var items []SyncPlanItem
	for _, item := range plan.Items {
		if item.Kind != config.SkillRemote {
			items = append(items, item)
		}
	}
	return items
}
