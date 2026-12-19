package models

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// dumpAgents renders everything Scope.Agents answers for one Scope, with
// paths relative to home (or the Project root) and slash-separated, so a
// restructuring of the Agent tables can be checked to change nothing.
func dumpAgents(scope Scope, base string) string {
	agents := scope.Agents()
	rel := func(path string) string {
		r, err := filepath.Rel(base, path)
		if err != nil {
			return "!" + path
		}
		return filepath.ToSlash(r)
	}
	var b strings.Builder
	known := agents.KnownDirs()
	for _, name := range slices.Sorted(maps.Keys(known)) {
		fmt.Fprintf(&b, "known %s %s\n", name, rel(known[name]))
	}
	for _, name := range agents.Automatic() {
		fmt.Fprintf(&b, "automatic %s\n", name)
	}
	leftover := agents.LeftoverRoots()
	for _, name := range slices.Sorted(maps.Keys(leftover)) {
		fmt.Fprintf(&b, "leftover %s %s\n", name, rel(leftover[name]))
	}
	names := slices.Concat(slices.Collect(maps.Keys(known)), agents.Automatic(), slices.Collect(maps.Keys(leftover)))
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		if agents.IsReserved(name, "SYNCED") {
			fmt.Fprintf(&b, "reserved %s synced\n", name)
		}
	}
	return b.String()
}

var goldenAliases = []string{
	"aider", "antigravity", "autohand", "claude", "clawdbot", "codearts", "copilot",
	"cursor", "factory", "forge", "gemini", "hermes", "iflow", "kilocode", "kimi",
	"kimi-code", "kiro", "minimax", "moltbot", "muse", "opendevin", "posit",
	"positai", "qwen", "roo-code", "tabnine", "vibe", "zenflow", "universal",
}

func TestAgentsGolden(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, env := range []string{"CLAUDE_CONFIG_DIR", "HERMES_HOME", "XDG_CONFIG_HOME", "GROK_HOME", "AUTOHAND_HOME", "VIBE_HOME"} {
		t.Setenv(env, "")
	}
	project := t.TempDir()

	var b strings.Builder
	b.WriteString("[global]\n")
	b.WriteString(dumpAgents(Scope{}, home))
	b.WriteString("[project]\n")
	b.WriteString(dumpAgents(Scope{IsProject: true, Root: project}, project))
	b.WriteString("[aliases]\n")
	for _, alias := range goldenAliases {
		fmt.Fprintf(&b, "%s %s\n", alias, NormalizeAgentName(alias))
	}
	if got := b.String(); got != agentsGolden {
		t.Errorf("Agents changed:\n%s", got)
	}
}

const agentsGolden = `[global]
known adal .adal/skills
known aider-desk .aider-desk/skills
known astrbot .astrbot/data/skills
known bob .bob/skills
known claude-code .claude/skills
known codearts-agent .codeartsdoer/skills
known codebuddy .codebuddy/skills
known codemaker .codemaker/skills
known codestudio .codestudio/skills
known command-code .commandcode/skills
known continue .continue/skills
known cortex .snowflake/cortex/skills
known firebender .firebender/skills
known forgecode .forge/skills
known hermes-agent .hermes/skills
known iflow-cli .iflow/skills
known inference-sh .inferencesh/skills
known jazz .jazz/skills
known kimchi .config/kimchi/harness/skills
known kiro-cli .kiro/skills
known kode .kode/skills
known lingma .lingma/skills
known mcpjam .mcpjam/skills
known minimax-code .minimax/skills
known moxby .moxby/skills
known mux .mux/skills
known neovate .neovate/skills
known ona .ona/skills
known posit-assistant .posit/assistant/skills
known qoder .qoder/skills
known qoder-cn .qoder-cn/skills
known reasonix .reasonix/skills
known tabnine-cli .tabnine/agent/skills
known terramind .terramind/skills
known tinycloud .tinycloud/skills
known trae .trae/skills
known trae-cn .trae-cn/skills
known zcode .zcode/skills
known zencoder .zencoder/skills
automatic amp
automatic antigravity-cli
automatic augment
automatic autohand-code
automatic cline
automatic codex
automatic crush
automatic devin
automatic droid
automatic gemini-cli
automatic github-copilot
automatic goose
automatic grok
automatic junie
automatic kilo
automatic kimi-code-cli
automatic mistral-vibe
automatic muse-code
automatic openclaw
automatic opencode
automatic openhands
automatic pi
automatic pochi
automatic qwen-code
automatic roo
automatic rovodev
automatic warp
automatic windsurf
automatic zed
leftover amp .amp/skills
leftover antigravity-cli .gemini/antigravity-cli/skills
leftover augment .augment/skills
leftover autohand-code .autohand/skills
leftover cline .cline/skills
leftover codex .codex/skills
leftover crush .config/crush/skills
leftover cursor .cursor/skills
leftover devin .config/devin/skills
leftover droid .factory/skills
leftover gemini-cli .gemini/skills
leftover github-copilot .copilot/skills
leftover goose .config/goose/skills
leftover grok .grok/skills
leftover junie .junie/skills
leftover kilo .kilocode/skills
leftover mistral-vibe .vibe/skills
leftover muse-code .config/muse/skills
leftover openclaw .openclaw/skills
leftover opencode .config/opencode/skills
leftover openhands .openhands/skills
leftover pi .pi/agent/skills
leftover pochi .pochi/skills
leftover qwen-code .qwen/skills
leftover roo .roo/skills
leftover rovodev .rovodev/skills
leftover windsurf .codeium/windsurf/skills
leftover zed .config/zed/skills
reserved claude-code synced
[project]
known claude-code .claude/skills
known continue .continue/skills
known firebender .firebender/skills
automatic amp
automatic antigravity-cli
automatic augment
automatic autohand-code
automatic cline
automatic codex
automatic crush
automatic devin
automatic droid
automatic gemini-cli
automatic github-copilot
automatic goose
automatic grok
automatic junie
automatic kilo
automatic kimi-code-cli
automatic mistral-vibe
automatic muse-code
automatic openclaw
automatic opencode
automatic openhands
automatic pi
automatic pochi
automatic qwen-code
automatic replit
automatic roo
automatic rovodev
automatic warp
automatic windsurf
automatic zed
leftover cline .cline/skills
leftover codex .codex/skills
leftover grok .grok/skills
leftover roo .roo/skills
leftover windsurf .codeium/windsurf/skills
reserved claude-code synced
[aliases]
aider aider-desk
antigravity antigravity-cli
autohand autohand-code
claude claude-code
clawdbot openclaw
codearts codearts-agent
copilot github-copilot
cursor grok
factory droid
forge forgecode
gemini gemini-cli
hermes hermes-agent
iflow iflow-cli
kilocode kilo
kimi kimi-code-cli
kimi-code kimi-code-cli
kiro kiro-cli
minimax minimax-code
moltbot openclaw
muse muse-code
opendevin openhands
posit posit-assistant
positai posit-assistant
qwen qwen-code
roo-code roo
tabnine tabnine-cli
vibe mistral-vibe
zenflow zencoder
universal universal
`
