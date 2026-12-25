package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/akunzai/skills-manager/internal/config"
	"github.com/akunzai/skills-manager/internal/engine"
	"github.com/akunzai/skills-manager/internal/models"
	"github.com/akunzai/skills-manager/internal/presentation"
	"github.com/akunzai/skills-manager/internal/tui"
	"github.com/mattn/go-runewidth"
	"github.com/spf13/cobra"
)

// promptSyncUnknown asks whether to overwrite Project Skills without a local
// baseline, looping back after "Show details" until the person picks
// overwrite or cancel.
func promptSyncUnknown(p prompter, out io.Writer, skills []engine.SkillFreshness) (bool, error) {
	for {
		choice, err := p.Select("Replace Project Skills without a local baseline?", []tui.SelectOption{
			{Key: "overwrite", Title: "Overwrite"},
			{Key: "details", Title: "Show details"},
			{Key: "cancel", Title: "Cancel"},
		}, 2)
		if errors.Is(err, tui.ErrCancelled) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		switch choice {
		case "overwrite":
			return true, nil
		case "details":
			printUnknownDetails(out, skills)
		default:
			return false, nil
		}
	}
}

func newSyncCmd() *cobra.Command {
	var (
		flagForce  bool
		flagDryRun bool
	)

	cmd := &cobra.Command{
		Use:     "sync",
		Aliases: []string{"restore"},
		Short:   "Sync and restore all skills declared in skills.json",
		Long: `Reconcile the selected Scope from skills.json and the existing Cache.

Exits 0 when the Scope matches its Config, 1 when it does not — a blocked skill
or, with --dry-run, work still to do — and 2 when the work could not be
completed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Past flag parsing, every failure below is a runtime problem rather
			// than misuse, so reporting it with a usage dump would mislead.
			cmd.SilenceUsage = true
			out := cmd.OutOrStdout()
			scope := ResolveScope(cmd)
			cfg, err := config.LoadConfig(scope.ConfigPath)
			if err != nil {
				return err
			}

			plan, err := engine.PlanSync(cfg, scope)
			if err != nil {
				return err
			}
			decision := engine.SyncDecision{Force: flagForce}

			if flagDryRun {
				printSyncPlan(out, plan, decision, scopeFlagsOf(cmd, scope))
				return reportSyncOutcome(out, plan.Summary(decision), true, "sync", scopeFlagsOf(cmd, scope))
			}

			report, err := applySyncPlan(cmd, out, scope, plan, decision)
			if err != nil {
				return err
			}
			return reportSyncOutcome(out, report.Summary(), false, "sync", scopeFlagsOf(cmd, scope))
		},
	}

	cmd.Flags().BoolVar(&flagForce, "force", false, "Overwrite local drift and unknown baselines from the existing Cache")
	cmd.Flags().BoolVar(&flagDryRun, "dry-run", false, "Preview actions without making changes")

	return cmd
}

// applySyncPlan keeps ordinary Sync's decision, progress, and rendering together.
func applySyncPlan(cmd *cobra.Command, out io.Writer, scope Scope, plan *engine.SyncPlan, decision engine.SyncDecision) (*engine.SyncReport, error) {
	decision, err := decideSync(cmd, out, plan, decision)
	if err != nil {
		return nil, err
	}
	progress, stop := syncProgress(cmd, out, scope, plan)
	report, err := plan.Apply(decision, progress)
	stop()
	printSyncReport(out, scopeFlagsOf(cmd, scope), report)
	return report, err
}

// decideSync leaves unknown Skills blocked when confirmation is declined;
// other Skills still reconcile (ADR-0002).
func decideSync(cmd *cobra.Command, out io.Writer, plan *engine.SyncPlan, decision engine.SyncDecision) (engine.SyncDecision, error) {
	p := newPrompter(cmd)
	if !decision.Force && p.Interactive() {
		if unknown := plan.Unknown(); len(unknown) > 0 {
			allowUnknown, err := promptSyncUnknown(p, out, unknown)
			if err != nil {
				return decision, err
			}
			decision.AllowUnknown = allowUnknown
		}
	}
	return decision, nil
}

// syncProgress returns the event adapter and its cleanup. With no Skills a
// nil region shows no progress.
func syncProgress(cmd *cobra.Command, out io.Writer, scope Scope, plan *engine.SyncPlan) (func(engine.SyncEvent), func()) {
	var region *presentation.Region
	if n := len(plan.Items); n > 0 {
		region = presentation.StartRegion(cmd.ErrOrStderr(), "Syncing "+countOf(n, "Skill"), n)
	}
	return func(ev engine.SyncEvent) { showSyncProgress(region, out, ev, scopeFlagsOf(cmd, scope)) }, region.Stop
}

// printSyncReport renders after the progress region is stopped.
func printSyncReport(out io.Writer, scopeFlags string, report *engine.SyncReport) {
	for _, ev := range report.Events {
		if ev.Kind == engine.SyncStateUnreadable {
			printScopeStateWarning(out, ev.Err.Error(), scopeFlags)
		}
	}
	printMaterialized(out, report)
	printCopiedAvailability(out, report, scopeFlags)
	printNextCommands(out, scopeFlags, syncErrors(report.Events)...)
}

// printMaterialized names the Skills whose content Sync wrote, once the
// progress region is gone: the region's rows vanish, and without this a
// person cannot tell which Skills now read differently.
func printMaterialized(out io.Writer, report *engine.SyncReport) {
	if report == nil {
		return
	}
	width := presentation.LineWidth(out)
	for _, group := range []struct {
		verb   string
		skills []string
	}{{"Updated", report.Updated}, {"Restored", report.Restored}} {
		if len(group.skills) > 0 {
			fmt.Fprintf(out, "%s%s%s\n", colorGreen, materializedLine(group.verb, group.skills, width), colorReset)
		}
	}
}

// materializedLineFull is how many names a line always lists in full.
const materializedLineFull = 10

// materializedLine lists skills after verb. Past materializedLineFull names on
// a terminal it keeps to one line of width columns, naming as many as fit and
// counting the rest; everywhere else, as in a log, it names them all.
func materializedLine(verb string, skills []string, width int) string {
	head := verb + " " + countOf(len(skills), "skill")
	full := head + ": " + strings.Join(skills, ", ") + "."
	if len(skills) <= materializedLineFull || width <= 0 || runewidth.StringWidth(full) <= width {
		return full
	}
	line := head + "."
	for shown := 1; shown < len(skills); shown++ {
		candidate := fmt.Sprintf("%s: %s, and %d more.", head, strings.Join(skills[:shown], ", "), len(skills)-shown)
		if runewidth.StringWidth(candidate) > width {
			break
		}
		line = candidate
	}
	return line
}

// reportSyncOutcome states where the Scope stands and picks the exit code.
// Sync speaks the same three codes as outdated: 0 converged, 1 not converged,
// 2 the work could not be completed. next is the command that finishes
// pending work. A blocked Skill is a state to decide on,
// not an error, so it never reads as a failure.
func reportSyncOutcome(out io.Writer, summary engine.SyncSummary, dryRun bool, next, scopeFlags string) error {
	if summary.Convergence() == engine.Incomplete {
		message := fmt.Sprintf("Sync did not converge: %s, %s", countOf(summary.Failed, "failure"), countOf(summary.Blocked, "blocked skill"))
		if summary.State == engine.StateFail {
			message += ", Baselines not recorded"
		}
		return exitError{message: message, code: 2}
	}
	if summary.Blocked > 0 || summary.Pending > 0 {
		parts := make([]string, 0, 2)
		if summary.Pending > 0 {
			parts = append(parts, countOf(summary.Pending, "skill")+" to reconcile")
		}
		if summary.Blocked > 0 {
			parts = append(parts, countOf(summary.Blocked, "blocked skill"))
		}
		fmt.Fprintf(out, "%s%sSync did not converge. %s.%s\n", colorBold, colorYellow, strings.Join(parts, ", "), colorReset)
		if summary.Blocked > 0 && summary.Forceable {
			fmt.Fprintf(out, "Next: inspect the changes, then re-run with 'skills sync%s --force' to overwrite them.\n", scopeFlags)
		} else if summary.Blocked > 0 {
			fmt.Fprintf(out, "Next: follow the reason given for each skipped skill above.\n")
		} else {
			fmt.Fprintf(out, "Next: run 'skills %s%s'.\n", next, scopeFlags)
		}
		return exitError{message: "Scope does not match its Config", code: 1}
	}
	if dryRun {
		fmt.Fprintf(out, "%s%sScope already matches its Config. %d skills declared.%s\n", colorBold, colorGreen, summary.Configured, colorReset)
		return nil
	}
	fmt.Fprintf(out, "%s%sSkills sync complete. %d skills configured.%s\n", colorBold, colorGreen, summary.Configured, colorReset)
	return nil
}

func countOf(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func printUnknownDetails(out io.Writer, skills []engine.SkillFreshness) {
	for _, skill := range skills {
		fmt.Fprintf(out, "\n%s (%s)\n  Scope: %s\n  Cache: %s\n", skill.Name, skill.Source, models.ToTildePath(skill.ScopePath), models.ToTildePath(skill.CachePath))
		for _, group := range []struct {
			label string
			paths []string
		}{{"added", skill.Changes.Added}, {"removed", skill.Changes.Removed}, {"modified", skill.Changes.Modified}} {
			for _, path := range group.paths {
				fmt.Fprintf(out, "  %s: %s\n", group.label, path)
			}
		}
	}
}

// printSyncPlan renders what Sync would do, straight from the plan. Nothing
// here touches the filesystem or runs a Skill-supplied command.
func printSyncPlan(out io.Writer, plan *engine.SyncPlan, decision engine.SyncDecision, scopeFlag string) {
	switch plan.StateVerdict() {
	case engine.StateFail:
		fmt.Fprintf(out, "  %sSkipped : %s%s\n", colorYellow, plan.StateError, colorReset)
	case engine.StateWarn:
		printScopeStateWarning(out, plan.StateError, scopeFlag)
	}
	for _, source := range plan.Sources {
		items := plan.SourceItems(source)
		fmt.Fprintf(out, "Syncing Source: %s%s%s (%d skills)...\n", colorBold, source, colorReset, len(items))
		for _, item := range items {
			printSyncPlanItem(out, item, decision, scopeFlag)
		}
	}
	for _, item := range plan.LocalItems() {
		printSyncPlanItem(out, item, decision, scopeFlag)
	}
	var errs []error
	for _, item := range plan.Failed(decision) {
		errs = append(errs, item.Drift.Refusal())
	}
	printNextCommands(out, scopeFlag, errs...)
}

func printSyncPlanItem(out io.Writer, item engine.SyncPlanItem, decision engine.SyncDecision, scopeFlags string) {
	if item.Err != "" {
		fmt.Fprintf(out, "  %sFailed to fetch %s: %s%s\n", colorRed, item.Source, item.Err, colorReset)
		return
	}
	action, block := item.Resolve(decision)
	switch {
	case block == engine.SyncBlockSourceMissing:
		fmt.Fprintf(out, "  %sWarning: Local symlink source missing: %s (skill: %s)%s\n", colorYellow, models.ToTildePath(item.SourcePath), item.Name, colorReset)
		return
	case action == engine.SyncActionSkip:
		reason := string(block)
		if item.BlockReason != "" {
			reason += ": " + withNext(item.BlockReason, item.BlockNext, scopeFlags)
		}
		fmt.Fprintf(out, "  %sSkipped %s: %s%s\n", colorYellow, item.Name, reason, colorReset)
		return
	case action == engine.SyncActionRename && item.RenameTargetDeclared:
		fmt.Fprintf(out, "  [Dry-run] Would remove %s, renamed upstream to %s, which is already declared\n", item.Name, item.Freshness.RenamedTo)
		return
	case action == engine.SyncActionRename:
		fmt.Fprintf(out, "  [Dry-run] Would rename %s to %s as its Source declares: sync %s and remove %s\n", item.Name, item.Freshness.RenamedTo, item.Freshness.RenamedTo, item.Name)
		return
	case action == engine.SyncActionMaterialize:
		fmt.Fprintf(out, "  [Dry-run] Would sync %s from %s\n", item.Name, item.Source)
	case action == engine.SyncActionSymlink && item.Changes(action):
		fmt.Fprintf(out, "  [Dry-run] Would symlink %s -> %s\n", models.ToTildePath(item.LinkPath), models.ToTildePath(item.SourcePath))
	case action == engine.SyncActionCommand && item.Changes(action) && item.WritePath != "":
		fmt.Fprintf(out, "  [Dry-run] Would write %s from: %s\n", models.ToTildePath(item.WritePath), item.Declared.Command)
	case action == engine.SyncActionCommand && item.Changes(action):
		fmt.Fprintf(out, "  [Dry-run] Would execute: %s\n", item.Declared.Command)
	}
	if len(item.Drift.Missing) > 0 {
		fmt.Fprintf(out, "  [Dry-run] Would link %s to %s.\n", item.Name, strings.Join(item.Drift.Missing, ", "))
	}
	if len(item.Drift.Broken) > 0 {
		fmt.Fprintf(out, "  [Dry-run] Would repair broken availability for %s on %s.\n", item.Name, strings.Join(item.Drift.Broken, ", "))
	}
	if len(item.Drift.Unexpected) > 0 {
		fmt.Fprintf(out, "  [Dry-run] Would unlink %s from %s.\n", item.Name, strings.Join(item.Drift.Unexpected, ", "))
	}
	if err := item.Drift.Refusal(); err != nil {
		fmt.Fprintf(out, "  %s[Dry-run] Would fail %s: %s%s\n", colorRed, item.Name, errorReasons(err), colorReset)
	}
}

// printCopiedAvailability says once, after the per-Skill results, that
// Availability was applied by copying and why. Per-Skill it would be noise;
// omitted entirely, a Windows user has no way to tell that their Agent
// directories hold real files on purpose. Left unstyled on purpose: a copy is
// a working Availability by another mechanism (ADR-0003), not a warning, and
// Sync counts it towards neither blocked nor failed.
func printCopiedAvailability(out io.Writer, report *engine.SyncReport, scopeFlag string) {
	if report == nil {
		return
	}
	copied := 0
	for _, ev := range report.Events {
		if ev.Kind == engine.SyncAvailabilityCopied {
			copied += len(ev.Agents)
		}
	}
	if copied == 0 {
		return
	}
	fmt.Fprintln(out, "\n"+copiedAvailabilityNotice(copied, "", scopeFlag))
}

// showSyncProgress moves one Skill's row through the region. Only what stands
// in the way, or a rename, stays on screen; a line that just says a step went
// well would repeat the row it replaces.
func showSyncProgress(region *presentation.Region, out io.Writer, ev engine.SyncEvent, scopeFlags string) {
	switch ev.Kind {
	case engine.SyncItemStart:
		region.Start(presentation.Job{Name: ev.Skill, Phase: syncPhase(ev.Action)})
	case engine.SyncMaterialized:
		region.SetPhase(ev.Skill, "linking")
	case engine.SyncCommandStart:
		region.SetPhase(ev.Skill, "running installer")
	case engine.SyncItemDone:
		if ev.Outcome == engine.SyncDone {
			region.Done(ev.Skill)
		} else {
			region.Fail(ev.Skill)
		}
	default:
		if !syncEventIsProgress(ev.Kind) {
			region.Above(func() { printSyncEvent(out, ev, scopeFlags) })
		}
	}
}

func syncPhase(action engine.SyncAction) string {
	switch action {
	case engine.SyncActionMaterialize:
		return "materializing"
	case engine.SyncActionRename:
		return "renaming"
	case engine.SyncActionCommand:
		return "running installer"
	case engine.SyncActionSkip:
		return "checking"
	default:
		return "linking"
	}
}

// syncEventIsProgress is whether an event only says a step went well, which
// the progress region shows instead of a line: a Source or Skill starting,
// Materializing, linking, starting an installer, and the Availability-copied
// notice, which is summed up once afterwards.
func syncEventIsProgress(kind string) bool {
	switch kind {
	case engine.SyncRepoStart, engine.SyncMaterialized, engine.SyncSymlinked, engine.SyncCommandStart, engine.SyncAvailabilityCopied, engine.SyncItemStart, engine.SyncItemDone:
		return true
	default:
		return false
	}
}

// printSyncEvent words one Sync event that stays on screen: what stands in a
// Skill's way, or a rename. Add prints the events that say why a Skill was not
// applied through it too, so that reason reads the same whichever command
// applied the Skill. Events that only say a step went well have no words here;
// the progress region shows them.
func printSyncEvent(out io.Writer, ev engine.SyncEvent, scopeFlags string) {
	switch ev.Kind {
	case engine.SyncFetchFailed:
		fmt.Fprintf(out, "%sFailed to fetch %s: %s%s\n", colorRed, ev.Source, withNext(ev.Err.Error(), ev.Next, scopeFlags), colorReset)
	case engine.SyncPathMissing:
		fmt.Fprintf(out, "%sSkill path missing in Source: %s for %s%s\n", colorRed, ev.Path, ev.Skill, colorReset)
	case engine.SyncAvailabilityFailed:
		fmt.Fprintf(out, "%sFailed to apply availability for %s: %s%s\n", colorRed, ev.Skill, errorReasons(ev.Err), colorReset)
	case engine.SyncCopyFailed:
		fmt.Fprintf(out, "%sFailed to copy %s: %s%s\n", colorRed, ev.Skill, errorReasons(ev.Err), colorReset)
	case engine.SyncSourceMissing:
		fmt.Fprintf(out, "%sWarning: Local symlink source missing: %s (skill: %s)%s\n", colorYellow, models.ToTildePath(ev.Path), ev.Skill, colorReset)
	case engine.SyncSymlinkFailed:
		fmt.Fprintf(out, "%sFailed to symlink %s: %s%s\n", colorRed, ev.Skill, errorReasons(ev.Err), colorReset)
	case engine.SyncCheckFailed:
		fmt.Fprintf(out, "%sCommand check '%s' failed, skipping %s%s\n", colorDim, ev.Path, ev.Skill, colorReset)
	case engine.SyncCommandFailed:
		fmt.Fprintf(out, "%sFailed to run installer for %s: %s%s\n", colorRed, ev.Skill, errorReasons(ev.Err), colorReset)
	case engine.SyncCommandFallback:
		fmt.Fprintf(out, "%sWarning: no --description provided; falling back to skill name. Use --description to specify triggers and boundaries for agents.%s\n", colorYellow, colorReset)
	case engine.SyncRenamed:
		fmt.Fprintf(out, "%sRenamed %s%s%s to %s%s%s, as its Source declares.%s\n", colorGreen, colorBold, ev.Skill, colorReset+colorGreen, colorBold, ev.Target, colorReset+colorGreen, colorReset)
	case engine.SyncRenameFailed:
		fmt.Fprintf(out, "%sFailed to rename %s to %s: %s%s\n", colorRed, ev.Skill, ev.Target, errorReasons(ev.Err), colorReset)
	case engine.SyncSignerRecorded:
		fmt.Fprintf(out, "%sTrusting %s as the signer of %s, recorded in Config.%s\n", colorGreen, ev.Target, ev.Source, colorReset)
	case engine.SyncTrustedUnverified:
		fmt.Fprintf(out, "%sTrusted unverified: %s (%s)%s\n", colorYellow, ev.Skill, errorReasons(ev.Err), colorReset)
	case engine.SyncTrustRootFailed:
		fmt.Fprintf(out, "%sWarning: %s%s\n", colorYellow, withNext(ev.Err.Error(), ev.Next, scopeFlags), colorReset)
	case engine.SyncSignerFailed:
		fmt.Fprintf(out, "%sFailed to record %s as the signer of %s: %s%s\n", colorRed, ev.Target, ev.Source, errorReasons(ev.Err), colorReset)
	case engine.SyncSkipped:
		fmt.Fprintf(out, "%sSkipped %s: %s%s\n", colorYellow, ev.Skill, withNext(ev.Err.Error(), ev.Next, scopeFlags), colorReset)
	case engine.SyncStateUnreadable:
		// applySyncPlan warns once the region is gone, with the scope flag
		// its next action needs.
	case engine.SyncStateFailed:
		if ev.Skill == "" {
			printScopeStateUnreadable(out, ev.Err.Error())
			break
		}
		fmt.Fprintf(out, "%sFailed to record the baseline for %s: %s%s\n", colorRed, ev.Skill, errorReasons(ev.Err), colorReset)
	}
}

// printScopeStateWarning is the sentence for an unreadable Scope state that
// costs nothing, because the command had no Baseline to record, compare, or
// forget (ADR-0002).
func printScopeStateWarning(out io.Writer, reason, scopeFlag string) {
	fmt.Fprintf(out, "  %sScope state is unreadable: %s. Run 'skills doctor%s --fix' to reset it.%s\n", colorYellow, reason, scopeFlag, colorReset)
}

// printScopeStateUnreadable is the one sentence every command prints when the
// Scope state cannot be read and Baselines go unrecorded.
func printScopeStateUnreadable(out io.Writer, reason string) {
	fmt.Fprintf(out, "  %sFailed to read the Scope baseline: %s%s\n", colorRed, reason, colorReset)
}
