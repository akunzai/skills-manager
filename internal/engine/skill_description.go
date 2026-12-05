package engine

import (
	"cmp"

	"github.com/akunzai/skills-manager/internal/config"
)

// shownDescription is the description a Skill shows, as an Agent reads it.
type shownDescription struct {
	shown string
	// overridden is true when the description shown is the one Config
	// declares for a stdout command, written over what the command prints.
	overridden bool
	// missing is true when the description tells an Agent nothing: empty,
	// or only the Skill's name, which is what a stdout command without one
	// falls back to.
	missing bool
}

// skillDescription decides which description the Skill name shows, given its
// declaration (zero for a remote or Untracked Skill) and the description its
// SKILL.md carries when one is on disk.
//
// On disk, the SKILL.md is what an Agent reads, so it wins. A stdout
// command's declared description overrides only once Sync has written it
// there: a SKILL.md written before Config changed shows its own description
// until the next Sync. For any other Skill kind the declared description is
// only a fallback, since this tool does not write that SKILL.md. Off disk,
// the Skill shows what Materialize would give it.
func skillDescription(name string, declared config.LocalEntry, written string, onDisk bool) shownDescription {
	var d shownDescription
	writes := declared.Type == config.SkillCommand && declared.Output == config.CommandOutputStdout && declared.Description != ""
	switch {
	case !onDisk && writes:
		d.shown, d.overridden = displayable(frontmatterDescription(declared.Description)), true
	case !onDisk:
		d.shown = declared.Description
	default:
		d.shown = cmp.Or(written, declared.Description)
		d.overridden = writes && written == displayable(frontmatterDescription(declared.Description))
	}
	d.missing = d.shown == "" || d.shown == name
	return d
}
