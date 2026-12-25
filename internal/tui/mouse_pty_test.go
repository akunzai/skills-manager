package tui_test

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/akunzai/skills-manager/internal/tui"
)

// TestPromptMousePTY covers what a scripted terminal cannot: raw mode, its
// restoration, real window size changes, and what reaches the shell. How the
// prompts read the mouse is tested in session_test.go.
func TestPromptMousePTY(t *testing.T) {
	if os.Getenv("SKILLS_MOUSE_HELPER") == "1" {
		if strings.HasPrefix(os.Getenv("SKILLS_MOUSE_SCENARIO"), "confirm-") {
			answer, err := tui.PromptConfirm("Overwrite?", false)
			fmt.Printf("RESULT:%v:%v\n", answer, err)
			return
		}
		selected, err := tui.PromptMultiSelect("Choose skills", []tui.SelectOption{{Key: "alpha"}, {Key: "beta"}})
		fmt.Printf("RESULT:%v:%v\n", selected, err)
		return
	}
	if runtime.GOOS == "windows" {
		t.Skip("PTY driver requires POSIX")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	for _, scenario := range []string{"multi", "resize", "escape", "timeout", "confirm-yes", "confirm-timeout", "confirm-release"} {
		t.Run(scenario, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), python, "testdata/mouse_pty.py", os.Args[0], scenario)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("PTY prompt: %v\n%s", err, out)
			}
		})
	}
}
