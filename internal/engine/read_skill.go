package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/akunzai/skills-manager/internal/config"
	"github.com/akunzai/skills-manager/internal/models"
)

// SkillUnreadableError reports that a Skill exists in the Scope's Inventory
// but its SKILL.md cannot be read from the Scope skills directory, naming the
// subcommand that clears the state.
type SkillUnreadableError struct {
	Name  string
	State string
	Next  string
}

func (e SkillUnreadableError) Error() string {
	return fmt.Sprintf("%s %s", e.Name, e.State)
}

// ReadSkillBody reads the SKILL.md of a named Skill from the Scope skills
// directory, the exact copy Agents read. It returns a SkillUnreadableError
// when the Skill is declared or present in Inventory but cannot be read on
// disk, and a plain error when no Skill has that name in the Scope.
func ReadSkillBody(cfg *config.Config, scope models.Scope, name string) ([]byte, error) {
	inv, err := LoadInventory(cfg, scope)
	if err != nil {
		return nil, err
	}
	var item models.SkillItem
	found := false
	for _, candidate := range inv.SkillItems(nil) {
		if candidate.Name == name {
			item = candidate
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("no Skill %s in this Scope", name)
	}
	switch item.Status {
	case models.SkillStatusPresent, models.SkillStatusUntracked, models.SkillStatusUntrackedLink:
	case models.SkillStatusMissing:
		return nil, SkillUnreadableError{
			Name:  name,
			State: "is declared but not on the skills directory",
			Next:  "sync",
		}
	default:
		return nil, SkillUnreadableError{
			Name:  name,
			State: fmt.Sprintf("is %s on the skills directory", item.Status),
			Next:  "doctor",
		}
	}
	// An Untracked file, or a directory without one, has no SKILL.md.
	if info, err := os.Stat(item.InstalledPath); err != nil || !info.IsDir() {
		return nil, SkillUnreadableError{
			Name:  name,
			State: "has no SKILL.md",
			Next:  "doctor",
		}
	}
	body, err := os.ReadFile(filepath.Join(item.InstalledPath, "SKILL.md"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, SkillUnreadableError{
			Name:  name,
			State: "has no SKILL.md",
			Next:  "doctor",
		}
	}
	if err != nil {
		return nil, err
	}
	return body, nil
}
