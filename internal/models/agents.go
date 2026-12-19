package models

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Agents is the Agent directory knowledge for one Scope: linkable known
// directories, Automatically available Agents, and leftover roots earlier
// versions may have written.
type Agents struct {
	known     map[string]string
	automatic []string
	leftover  map[string]string
}

func (a Agents) KnownDirs() map[string]string {
	return maps.Clone(a.known)
}

func (a Agents) Automatic() []string {
	return slices.Clone(a.automatic)
}

func (a Agents) IsAutomatic(name string) bool {
	return slices.Contains(a.automatic, NormalizeAgentName(name))
}

func (a Agents) LeftoverRoots() map[string]string {
	return maps.Clone(a.leftover)
}

// IsReserved reports whether name in agent's skills directory belongs to the
// Agent itself, so this tool neither reports nor touches it.
func (a Agents) IsReserved(agent, name string) bool {
	return slices.ContainsFunc(agentRegistry[NormalizeAgentName(agent)].reserved, func(reserved string) bool {
		return strings.EqualFold(reserved, name)
	})
}

// agentScope is which Scope(s) an Agent is Automatically available in.
type agentScope int

const (
	scopeGlobal agentScope = 1 << iota
	scopeProject
)

const scopeBoth = scopeGlobal | scopeProject

// agentSpec is everything this tool knows about one Agent.
//
// An Agent's own skills directory in a Scope is a known directory, linked per
// Skill, unless the Agent is Automatically available there. Then it reads the
// master skills directory (Global ~/.agents/skills, Project .agents/skills)
// directly, skills-manager never links into its own directory, and that
// directory is only a leftover root: earlier versions and external setup
// scripts did link there, and links left behind still have to be cleaned up
// when a Skill goes away. So reclassifying an Agent changes automatic alone.
//
// Directories are conventions, not guarantees. Callers only ever act on a
// symlink that resolves into the master skills directory, so a path that
// turns out to be wrong simply matches nothing.
type agentSpec struct {
	// global is the Agent's own Global skills directory; nil when none is
	// recorded.
	global func() string
	// project is the Agent's own Project skills directory, relative to the
	// Project root; empty when none is recorded.
	project string
	// automatic is the Scope(s) the Agent is confirmed, against its own
	// documentation or source, to read the master skills directory in. An
	// Agent that reads its own dedicated directory in a Scope is not
	// automatic there, even if another tool with a similar name is.
	automatic agentScope
	// aliases are other names that resolve to this Agent.
	aliases []string
	// reserved names directories the Agent keeps in its own skills directory
	// for itself.
	reserved []string
	// legacyGlobal is Global directories, by label, that an Agent this one
	// replaced read. They are always leftover roots.
	legacyGlobal map[string]func() string
}

// home is a fixed path under the user's home directory.
func home(path string) func() string {
	return func() string { return ExpandUser(path) }
}

// envHome is sub under the directory env names, or under fallback.
func envHome(env, fallback, sub string) func() string {
	return func() string { return filepath.Join(ResolveEnvPath(env, fallback), sub) }
}

// xdgConfig is a path under XDG_CONFIG_HOME, or ~/.config.
func xdgConfig(parts ...string) func() string {
	return envHome("XDG_CONFIG_HOME", "~/.config", filepath.Join(parts...))
}

// openclawDir is ~/.openclaw/skills, unless a predecessor's home exists.
func openclawDir() string {
	if _, err := os.Stat(ExpandUser("~/.clawdbot")); err == nil {
		return ExpandUser("~/.clawdbot/skills")
	}
	if _, err := os.Stat(ExpandUser("~/.moltbot")); err == nil {
		return ExpandUser("~/.moltbot/skills")
	}
	return ExpandUser("~/.openclaw/skills")
}

var agentRegistry = map[string]agentSpec{
	"adal":       {global: home("~/.adal/skills")},
	"aider-desk": {global: home("~/.aider-desk/skills"), aliases: []string{"aider"}},
	"amp":        {global: home("~/.amp/skills"), automatic: scopeBoth},
	// github.com/google-antigravity/antigravity-cli/releases/tag/1.5.16
	"antigravity-cli": {global: home("~/.gemini/antigravity-cli/skills"), automatic: scopeBoth, aliases: []string{"antigravity"}},
	"astrbot":         {global: home("~/.astrbot/data/skills")},
	// docs.augmentcode.com/cli/skills
	"augment": {global: home("~/.augment/skills"), automatic: scopeBoth},
	// github.com/autohandai/code-cli/blob/main/docs/agent-skills.md
	"autohand-code": {global: envHome("AUTOHAND_HOME", "~/.autohand", "skills"), automatic: scopeBoth, aliases: []string{"autohand"}},
	"bob":           {global: home("~/.bob/skills")},
	// Claude Code downloads the account's claude.ai skills into synced/ and
	// reserves the name in any capitalization
	// (https://code.claude.com/docs/en/skills).
	"claude-code": {
		global:   envHome("CLAUDE_CONFIG_DIR", "~/.claude", "skills"),
		project:  ".claude/skills",
		aliases:  []string{"claude"},
		reserved: []string{"synced"},
	},
	// github.com/cline/cline/blob/main/apps/vscode/src/core/storage/skill-directories.ts
	"cline":          {global: home("~/.cline/skills"), project: ".cline/skills", automatic: scopeBoth},
	"codearts-agent": {global: home("~/.codeartsdoer/skills"), aliases: []string{"codearts"}},
	"codebuddy":      {global: home("~/.codebuddy/skills")},
	"codemaker":      {global: home("~/.codemaker/skills")},
	"codestudio":     {global: home("~/.codestudio/skills")},
	"codex":          {global: home("~/.codex/skills"), project: ".codex/skills", automatic: scopeBoth},
	"command-code":   {global: home("~/.commandcode/skills")},
	"continue":       {global: home("~/.continue/skills"), project: ".continue/skills"},
	"cortex":         {global: home("~/.snowflake/cortex/skills")},
	// github.com/charmbracelet/crush/blob/main/internal/config/load.go
	"crush": {global: home("~/.config/crush/skills"), automatic: scopeBoth},
	// Devin and windsurf (Devin Desktop): docs.devin.ai/cli/extensibility/skills/overview,
	// docs.devin.ai/desktop/devin-desktop-faq, docs.devin.ai/desktop/devin-local/customizations
	"devin": {global: xdgConfig("devin", "skills"), automatic: scopeBoth},
	// docs.factory.ai/cli/configuration/skills
	"droid":          {global: home("~/.factory/skills"), automatic: scopeBoth, aliases: []string{"factory"}},
	"firebender":     {global: home("~/.firebender/skills"), project: ".firebender/skills"},
	"forgecode":      {global: home("~/.forge/skills"), aliases: []string{"forge"}},
	"gemini-cli":     {global: home("~/.gemini/skills"), automatic: scopeBoth, aliases: []string{"gemini"}},
	"github-copilot": {global: home("~/.copilot/skills"), automatic: scopeBoth, aliases: []string{"copilot"}},
	// github.com/block/goose/blob/main/documentation/docs/guides/context-engineering/using-skills.md
	"goose": {global: xdgConfig("goose", "skills"), automatic: scopeBoth},
	// Grok Build 1.0.97 `grok inspect --json` lists ~/.agents/skills and, in a
	// trusted project, ./.agents/skills;
	// docs.grok.com/build/features/skills-plugins-marketplaces documents the
	// Global path. Cursor became Grok Build, which reads ~/.cursor/skills by
	// default, so "cursor" is an alias of grok and its directory only a
	// leftover root.
	"grok": {
		global:       envHome("GROK_HOME", "~/.grok", "skills"),
		project:      ".grok/skills",
		automatic:    scopeBoth,
		aliases:      []string{"cursor"},
		legacyGlobal: map[string]func() string{"cursor": home("~/.cursor/skills")},
	},
	"hermes-agent": {global: envHome("HERMES_HOME", "~/.hermes", "skills"), aliases: []string{"hermes"}},
	"iflow-cli":    {global: home("~/.iflow/skills"), aliases: []string{"iflow"}},
	"inference-sh": {global: home("~/.inferencesh/skills")},
	"jazz":         {global: home("~/.jazz/skills")},
	// junie.jetbrains.com/docs/agent-skills.html
	"junie": {global: home("~/.junie/skills"), automatic: scopeBoth},
	// github.com/Kilo-Org/kilocode/blob/main/packages/kilo-docs/pages/customize/skills.md
	"kilo":          {global: home("~/.kilocode/skills"), automatic: scopeBoth, aliases: []string{"kilocode"}},
	"kimchi":        {global: home("~/.config/kimchi/harness/skills")},
	"kimi-code-cli": {automatic: scopeBoth, aliases: []string{"kimi", "kimi-code"}},
	"kiro-cli":      {global: home("~/.kiro/skills"), aliases: []string{"kiro"}},
	"kode":          {global: home("~/.kode/skills")},
	"lingma":        {global: home("~/.lingma/skills")},
	"mcpjam":        {global: home("~/.mcpjam/skills")},
	"minimax-code":  {global: home("~/.minimax/skills"), aliases: []string{"minimax"}},
	// github.com/mistralai/mistral-vibe (vibe/core/config/harness_files/_harness_manager.py,
	// vibe/core/paths/_local_config_files.py)
	"mistral-vibe": {global: envHome("VIBE_HOME", "~/.vibe", "skills"), automatic: scopeBoth, aliases: []string{"vibe"}},
	"moxby":        {global: home("~/.moxby/skills")},
	// dev.meta.ai/docs/muse-code/extending/
	"muse-code": {global: xdgConfig("muse", "skills"), automatic: scopeBoth, aliases: []string{"muse"}},
	"mux":       {global: home("~/.mux/skills")},
	"neovate":   {global: home("~/.neovate/skills")},
	"ona":       {global: home("~/.ona/skills")},
	// github.com/openclaw/openclaw/blob/main/docs/tools/skills.md
	"openclaw": {global: openclawDir, automatic: scopeBoth, aliases: []string{"clawdbot", "moltbot"}},
	"opencode": {global: xdgConfig("opencode", "skills"), automatic: scopeBoth},
	// github.com/OpenHands/software-agent-sdk/blob/main/openhands-sdk/openhands/sdk/skills/skill.py
	"openhands": {global: home("~/.openhands/skills"), automatic: scopeBoth, aliases: []string{"opendevin"}},
	// github.com/badlogic/pi-mono/blob/main/packages/coding-agent/docs/skills.md
	"pi": {global: home("~/.pi/agent/skills"), automatic: scopeBoth},
	// github.com/TabbyML/pochi/blob/main/packages/docs/content/docs/skills.mdx
	"pochi":           {global: home("~/.pochi/skills"), automatic: scopeBoth},
	"posit-assistant": {global: home("~/.posit/assistant/skills"), aliases: []string{"posit", "positai"}},
	"qoder":           {global: home("~/.qoder/skills")},
	"qoder-cn":        {global: home("~/.qoder-cn/skills")},
	// github.com/QwenLM/qwen-code/blob/main/docs/users/features/skills.md
	"qwen-code": {global: home("~/.qwen/skills"), automatic: scopeBoth, aliases: []string{"qwen"}},
	"reasonix":  {global: home("~/.reasonix/skills")},
	// Confirmed only for Project (docs.replit.com); Replit Agent runs in the
	// cloud with no local Global skills directory to read.
	"replit": {automatic: scopeProject},
	// github.com/RooCodeInc/Roo-Code/blob/main/apps/docs/docs/features/skills.mdx
	"roo": {global: home("~/.roo/skills"), project: ".roo/skills", automatic: scopeBoth, aliases: []string{"roo-code"}},
	// support.atlassian.com/rovo/docs/extend-rovo-dev-cli-with-agent-skills/
	"rovodev":     {global: home("~/.rovodev/skills"), automatic: scopeBoth},
	"tabnine-cli": {global: home("~/.tabnine/agent/skills"), aliases: []string{"tabnine"}},
	"terramind":   {global: home("~/.terramind/skills")},
	"tinycloud":   {global: home("~/.tinycloud/skills")},
	"trae":        {global: home("~/.trae/skills")},
	"trae-cn":     {global: home("~/.trae-cn/skills")},
	"warp":        {automatic: scopeBoth},
	// See devin.
	"windsurf": {global: home("~/.codeium/windsurf/skills"), project: ".codeium/windsurf/skills", automatic: scopeBoth},
	"zcode":    {global: home("~/.zcode/skills")},
	"zed":      {global: xdgConfig("zed", "skills"), automatic: scopeBoth},
	"zencoder": {global: home("~/.zencoder/skills"), aliases: []string{"zenflow"}},
}

// agentAliases maps each alias in agentRegistry to its Agent.
var agentAliases = func() map[string]string {
	aliases := make(map[string]string)
	for agent, spec := range agentRegistry {
		for _, alias := range spec.aliases {
			aliases[alias] = agent
		}
	}
	return aliases
}()

func NormalizeAgentName(name string) string {
	low := strings.ToLower(strings.TrimSpace(name))
	if canonical, ok := agentAliases[low]; ok {
		return canonical
	}
	return low
}

// agentsIn derives one Scope's Agents from agentRegistry.
func agentsIn(isProject bool, root string) Agents {
	want := scopeGlobal
	if isProject {
		want = scopeProject
	}
	agents := Agents{known: map[string]string{}, leftover: map[string]string{}}
	for name, spec := range agentRegistry {
		automatic := spec.automatic&want != 0
		if automatic {
			agents.automatic = append(agents.automatic, name)
		}
		var dir string
		switch {
		case isProject && spec.project != "":
			dir = filepath.Join(root, filepath.FromSlash(spec.project))
		case !isProject && spec.global != nil:
			dir = spec.global()
		}
		if dir != "" {
			if automatic {
				agents.leftover[name] = dir
			} else {
				agents.known[name] = dir
			}
		}
		if !isProject {
			for label, legacy := range spec.legacyGlobal {
				agents.leftover[label] = legacy()
			}
		}
	}
	slices.Sort(agents.automatic)
	return agents
}
