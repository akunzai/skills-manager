package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akunzai/skills-manager/internal/config"
	"github.com/akunzai/skills-manager/internal/tui"
)

// Backing out of a command's picker and confirming it with nothing selected
// are different answers. Both change nothing and exit 0 (ADR-0002).
func TestCLIPickerTellsCancelledFromNothingSelected(t *testing.T) {
	for _, command := range []struct{ name, title, empty string }{
		{"rm", "Select skills to remove:", "No skills selected. Aborted."},
		{"adopt", "Select skills to adopt:", "No skills selected. Aborted."},
		{"prune", "Select items to prune:", "No items selected. Aborted."},
	} {
		for _, answer := range []struct {
			name string
			err  error
			want string
		}{
			{"cancelled", tui.ErrCancelled, "Operation cancelled."},
			{"nothing selected", nil, command.empty},
		} {
			t.Run(command.name+" "+answer.name, func(t *testing.T) {
				home := isolateHome(t)
				configFile := filepath.Join(home, ".agents", "skills.json")
				skillsDir := filepath.Join(home, ".agents", "skills")
				untracked := filepath.Join(skillsDir, "untracked", "SKILL.md")
				if err := os.MkdirAll(filepath.Dir(untracked), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(untracked, []byte("# Untracked\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := config.SaveConfig(config.DefaultConfig(), configFile); err != nil {
					t.Fatal(err)
				}
				useFakePrompter(t, &fakePrompter{interactive: true, answers: []fakeAnswer{
					{title: command.title, kind: "GroupedMultiSelect", err: answer.err},
				}})

				out, err := runCLI(t, command.name, "--config", configFile, "--skills-dir", skillsDir)
				if err != nil {
					t.Fatalf("%s: %v\n%s", command.name, err, out)
				}
				if !strings.Contains(out, answer.want) {
					t.Fatalf("output does not say %q:\n%s", answer.want, out)
				}
				if _, err := os.Stat(untracked); err != nil {
					t.Fatalf("the Skill was touched: %v", err)
				}
			})
		}
	}
}
