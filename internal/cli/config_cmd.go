package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/akunzai/skills-manager/internal/config"
	"github.com/akunzai/skills-manager/internal/engine"
	"github.com/akunzai/skills-manager/internal/models"
	"github.com/spf13/cobra"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect and change skills configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			scope := ResolveScope(cmd)
			cfg, err := config.LoadConfig(scope.ConfigPath)
			if err != nil {
				return err
			}
			label := "Global"
			if scope.IsProject {
				label = "Project"
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Scope: %s\nConfig: %s\n", label, models.ToTildePath(scope.ConfigPath))
			fmt.Fprintf(out, "Default agents: %s (%s)\n", displayList(cfg.Settings.DefaultAgents), models.ToTildePath(scope.ConfigPath))
			if len(cfg.Settings.Availability) == 0 {
				fmt.Fprintln(out, "Availability overrides: none")
			} else {
				fmt.Fprintln(out, "Availability overrides:")
				for _, name := range slices.Sorted(maps.Keys(cfg.Settings.Availability)) {
					override := cfg.Settings.Availability[name]
					fmt.Fprintf(out, "  %s: include [%s]; exclude [%s]\n", name, strings.Join(override.Include, ", "), strings.Join(override.Exclude, ", "))
				}
			}
			return nil
		},
	}
	cmd.AddCommand(newConfigGetCmd(), newConfigSetCmd(), newConfigEditCmd())
	return cmd
}

func newConfigGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <key>",
		Short: "Read a configuration value",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Only an unknown key is misuse; every other failure is a runtime
			// problem a usage dump would mislead about.
			cmd.SilenceUsage = true
			configPath := ResolveScope(cmd).ConfigPath
			cfg, err := config.LoadConfig(configPath)
			if err != nil {
				return err
			}
			var value any
			switch {
			case args[0] == "defaultAgents":
				value = cfg.Settings.DefaultAgents
			case strings.HasPrefix(args[0], "availability."):
				value = cfg.Settings.Availability[strings.TrimPrefix(args[0], "availability.")]
			default:
				cmd.SilenceUsage = false
				return fmt.Errorf("unknown config key %q", args[0])
			}
			data, err := json.Marshal(value)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), string(data))
			return nil
		},
	}
}

func newConfigSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <key> <values...>",
		Short: "Set a configuration value",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Only a missing value or an unknown key is misuse; every other
			// failure is a runtime problem a usage dump would mislead about.
			cmd.SilenceUsage = true
			scope := ResolveScope(cmd)
			configPath := scope.ConfigPath
			cfg, err := config.LoadConfig(configPath)
			if err != nil {
				return err
			}
			availability := engine.NewAvailability(cfg, scope)
			values := splitValues(args[1:])
			switch args[0] {
			case "defaultAgents":
				// No value is misuse; an explicit "" declares no default
				// Agents, leaving Skills to the shared directory.
				if len(args) < 2 {
					cmd.SilenceUsage = false
					return fmt.Errorf("defaultAgents requires at least one agent, or \"\" for none")
				}
				normalized, err := availability.ValidateManagedAgents(values)
				if err != nil {
					return err
				}
				config.SetDefaultAgents(cfg, normalized)
			default:
				cmd.SilenceUsage = false
				return fmt.Errorf("unknown config key %q", args[0])
			}
			if err := config.SaveConfig(cfg, configPath); err != nil {
				return err
			}
			// defaultAgents is the only key, and it moves every Skill that
			// follows it.
			outcomes := availability.Reconcile()
			fmt.Fprintf(cmd.OutOrStdout(), "Set %s in %s.\n", args[0], models.ToTildePath(configPath))
			return reportReconciled(cmd.OutOrStdout(), outcomes, scopeFlagsOf(cmd, scope))
		},
	}
}

func newConfigEditCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "edit",
		Short: "Open the active configuration in an editor",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			configPath := ResolveScope(cmd).ConfigPath
			if _, err := os.Stat(configPath); os.IsNotExist(err) {
				if err := config.SaveConfig(config.DefaultConfig(), configPath); err != nil {
					return err
				}
			}
			editor := strings.TrimSpace(os.Getenv("VISUAL"))
			if editor == "" {
				editor = strings.TrimSpace(os.Getenv("EDITOR"))
			}
			if editor == "" {
				if runtime.GOOS == "windows" {
					editor = "notepad"
				} else {
					editor = "vi"
				}
			}
			process := editorCommand(editor, configPath)
			process.Stdin = cmd.InOrStdin()
			process.Stdout = cmd.OutOrStdout()
			process.Stderr = cmd.ErrOrStderr()
			return process.Run()
		},
	}
}

func editorCommand(editor, configPath string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		// On Windows, treat the configured value as an executable path. This
		// preserves paths containing spaces without attempting cmd.exe quoting.
		return exec.Command(editor, configPath)
	}
	// VISUAL and EDITOR conventionally allow arguments (for example,
	// "code --wait"). Pass the config path separately so the shell cannot
	// reinterpret it.
	return exec.Command("sh", "-c", editor+` "$1"`, "skills-config", configPath)
}

func splitValues(values []string) []string {
	var out []string
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

func displayList(values []string) string {
	if len(values) == 0 {
		return "none"
	}
	return strings.Join(values, ", ")
}
