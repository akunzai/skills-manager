package engine

import (
	"testing"

	"github.com/akunzai/skills-manager/internal/config"
)

// A Skill shows the description an Agent reads: its SKILL.md's when it is on
// disk, and otherwise the one Materialize would give it.
func TestSkillDescription(t *testing.T) {
	printed := func(description string) config.LocalEntry {
		return config.LocalEntry{Type: config.SkillCommand, Command: "print-it", Output: config.CommandOutputStdout, Description: description}
	}
	installed := func(description string) config.LocalEntry {
		return config.LocalEntry{Type: config.SkillCommand, Command: "install-it", Description: description}
	}
	linked := func(description string) config.LocalEntry {
		return config.LocalEntry{Type: config.SkillSymlink, Source: "./src", Description: description}
	}
	remote := config.LocalEntry{}

	tests := []struct {
		name       string
		declared   config.LocalEntry
		written    string
		onDisk     bool
		shown      string
		overridden bool
		missing    bool
	}{
		// A stdout command writes its declared description into SKILL.md.
		{name: "stdout, declared, not on disk", declared: printed("First line\nsecond\tline"), shown: "First line second line", overridden: true},
		{name: "stdout, declared, written", declared: printed("First line\nsecond\tline"), written: "First line second line", onDisk: true, shown: "First line second line", overridden: true},
		{name: "stdout, declared, stale on disk", declared: printed("New desc"), written: "Old desc", onDisk: true, shown: "Old desc"},
		{name: "stdout, declared, on disk without one", declared: printed("New desc"), onDisk: true, shown: "New desc"},
		{name: "stdout, printed only", declared: printed(""), written: "Printed", onDisk: true, shown: "Printed"},
		{name: "stdout, neither, fell back to name", declared: printed(""), written: "demo", onDisk: true, shown: "demo", missing: true},
		{name: "stdout, neither, not on disk", declared: printed(""), missing: true},

		// An installer owns its SKILL.md; the declared description is a fallback.
		{name: "installer, declared, not on disk", declared: installed("Declared"), shown: "Declared"},
		{name: "installer, both", declared: installed("Declared"), written: "Written", onDisk: true, shown: "Written"},
		{name: "installer, declared only on disk", declared: installed("Declared"), onDisk: true, shown: "Declared"},
		{name: "installer, written only", declared: installed(""), written: "Written", onDisk: true, shown: "Written"},
		{name: "installer, neither", declared: installed(""), onDisk: true, missing: true},

		// A local symlink's directory is the user's; the same fallback.
		{name: "symlink, both", declared: linked("Declared"), written: "Written", onDisk: true, shown: "Written"},
		{name: "symlink, declared only", declared: linked("Declared"), onDisk: true, shown: "Declared"},
		{name: "symlink, not on disk", declared: linked("Declared"), shown: "Declared"},

		// A remote or Untracked Skill declares no description.
		{name: "remote, written", declared: remote, written: "Written", onDisk: true, shown: "Written"},
		{name: "remote, repeats its name", declared: remote, written: "demo", onDisk: true, shown: "demo", missing: true},
		{name: "remote, not on disk", declared: remote, missing: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := skillDescription("demo", tt.declared, tt.written, tt.onDisk)
			if got.shown != tt.shown || got.overridden != tt.overridden || got.missing != tt.missing {
				t.Errorf("skillDescription = %+v; want shown %q, overridden %v, missing %v", got, tt.shown, tt.overridden, tt.missing)
			}
		})
	}
}
