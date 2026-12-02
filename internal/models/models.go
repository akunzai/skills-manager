package models

import (
	"cmp"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Default paths resolved from environment or user home.
func UserHomeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return home
}

func ResolveEnvPath(envVar, defaultSubpath string) string {
	val := strings.TrimSpace(os.Getenv(envVar))
	if val != "" {
		return ExpandUser(val)
	}
	return ExpandUser(defaultSubpath)
}

func ExpandUser(path string) string {
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) || path == "~" {
		home := UserHomeDir()
		if path == "~" {
			return home
		}
		return filepath.Join(home, path[2:])
	}
	return path
}

func hasPrefixPath(path, prefix string) bool {
	if strings.HasPrefix(path, prefix) {
		return true
	}
	if runtime.GOOS == "windows" && len(path) >= len(prefix) && strings.EqualFold(path[:len(prefix)], prefix) {
		return true
	}
	return false
}

func equalPath(p1, p2 string) bool {
	if p1 == p2 {
		return true
	}
	if runtime.GOOS == "windows" && strings.EqualFold(p1, p2) {
		return true
	}
	return false
}

func toSlash(p string) string {
	return strings.ReplaceAll(filepath.ToSlash(p), "\\", "/")
}

// ToTildePath replaces the user's home directory prefix with ~ if applicable.
func ToTildePath(path string) string {
	if path == "" {
		return ""
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) || path == "~" {
		return "~" + toSlash(path[1:])
	}
	home := UserHomeDir()
	if home == "" || home == "." {
		return path
	}
	cleanPath := filepath.Clean(path)
	cleanHome := filepath.Clean(home)

	if equalPath(cleanPath, cleanHome) {
		return "~"
	}
	sep := string(filepath.Separator)
	if hasPrefixPath(cleanPath, cleanHome+sep) {
		rel := cleanPath[len(cleanHome):]
		return "~" + toSlash(rel)
	}
	if evalHome, err := filepath.EvalSymlinks(cleanHome); err == nil && evalHome != cleanHome {
		if equalPath(cleanPath, evalHome) {
			return "~"
		}
		if hasPrefixPath(cleanPath, evalHome+sep) {
			rel := cleanPath[len(evalHome):]
			return "~" + toSlash(rel)
		}
	}
	if evalPath, err := filepath.EvalSymlinks(cleanPath); err == nil && evalPath != cleanPath {
		if equalPath(evalPath, cleanHome) {
			return "~"
		}
		if hasPrefixPath(evalPath, cleanHome+sep) {
			rel := evalPath[len(cleanHome):]
			return "~" + toSlash(rel)
		}
	}
	return path
}

func DefaultAgentsDir() string {
	return ResolveEnvPath("AGENTS_HOME", "~/.agents")
}

func DefaultSkillsDir() string {
	return filepath.Join(DefaultAgentsDir(), "skills")
}

func DefaultConfigFile() string {
	return filepath.Join(DefaultAgentsDir(), "skills.json")
}

func DefaultCacheDir() string {
	if custom := os.Getenv("SKILLS_CACHE_DIR"); custom != "" {
		return ExpandUser(custom)
	}
	stateHome := ResolveEnvPath("XDG_STATE_HOME", "~/.local/state")
	return filepath.Join(stateHome, "skills-manager", "repo-cache")
}

// projectKnownAgents returns mapping of agent names to their project-level
// skills directory. Only Agents that do not read project .agents/skills
// directly belong here.
func projectKnownAgents(projectRoot string) map[string]string {
	return map[string]string{
		"claude-code": filepath.Join(projectRoot, ".claude", "skills"),
		"continue":    filepath.Join(projectRoot, ".continue", "skills"),
		"firebender":  filepath.Join(projectRoot, ".firebender", "skills"),
	}
}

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

// reservedAgentEntries names directories an Agent keeps in its own skills
// directory for itself. Claude Code downloads the account's claude.ai skills
// into synced/ and reserves the name in any capitalization
// (https://code.claude.com/docs/en/skills).
var reservedAgentEntries = map[string][]string{
	"claude-code": {"synced"},
}

// IsReserved reports whether name in agent's skills directory belongs to the
// Agent itself, so this tool neither reports nor touches it.
func (a Agents) IsReserved(agent, name string) bool {
	return slices.ContainsFunc(reservedAgentEntries[NormalizeAgentName(agent)], func(reserved string) bool {
		return strings.EqualFold(reserved, name)
	})
}

// leftoverAgentSkillDirs returns skills directories that Automatically
// available agents may have had materialized for them. skills-manager never
// creates these — those agents read the master skills directory directly in
// every Scope they hold that status — but earlier versions and external setup
// scripts did, and links left behind there still have to be cleaned up when a
// skill goes away. An agent that is Automatically available in only one Scope
// (see universalAgentScopes) is a real, actively-managed known dir in the
// other, so it belongs in knownAgents/projectKnownAgents instead.
//
// These paths are conventions, not guarantees. Callers must only ever act on a
// symlink that resolves into the master skills directory, so a path that turns
// out to be wrong simply matches nothing.
func leftoverAgentSkillDirs(isProject bool, root string) map[string]string {
	if isProject {
		return map[string]string{
			"cline":    filepath.Join(root, ".cline", "skills"),
			"codex":    filepath.Join(root, ".codex", "skills"),
			"grok":     filepath.Join(root, ".grok", "skills"),
			"roo":      filepath.Join(root, ".roo", "skills"),
			"windsurf": filepath.Join(root, ".codeium", "windsurf", "skills"),
		}
	}
	xdgConfig := ResolveEnvPath("XDG_CONFIG_HOME", "~/.config")
	grokHome := ResolveEnvPath("GROK_HOME", "~/.grok")
	autohandHome := ResolveEnvPath("AUTOHAND_HOME", "~/.autohand")
	vibeHome := ResolveEnvPath("VIBE_HOME", "~/.vibe")

	openclawDir := ExpandUser("~/.openclaw/skills")
	if _, err := os.Stat(ExpandUser("~/.clawdbot")); err == nil {
		openclawDir = ExpandUser("~/.clawdbot/skills")
	} else if _, err := os.Stat(ExpandUser("~/.moltbot")); err == nil {
		openclawDir = ExpandUser("~/.moltbot/skills")
	}

	return map[string]string{
		"amp":             ExpandUser("~/.amp/skills"),
		"antigravity-cli": ExpandUser("~/.gemini/antigravity-cli/skills"),
		"augment":         ExpandUser("~/.augment/skills"),
		"autohand-code":   filepath.Join(autohandHome, "skills"),
		"cline":           ExpandUser("~/.cline/skills"),
		"codex":           ExpandUser("~/.codex/skills"),
		"crush":           ExpandUser("~/.config/crush/skills"),
		"cursor":          ExpandUser("~/.cursor/skills"),
		"devin":           filepath.Join(xdgConfig, "devin", "skills"),
		"droid":           ExpandUser("~/.factory/skills"),
		"gemini-cli":      ExpandUser("~/.gemini/skills"),
		"github-copilot":  ExpandUser("~/.copilot/skills"),
		"goose":           filepath.Join(xdgConfig, "goose", "skills"),
		"grok":            filepath.Join(grokHome, "skills"),
		"junie":           ExpandUser("~/.junie/skills"),
		"kilo":            ExpandUser("~/.kilocode/skills"),
		"mistral-vibe":    filepath.Join(vibeHome, "skills"),
		"muse-code":       filepath.Join(xdgConfig, "muse", "skills"),
		"openclaw":        openclawDir,
		"opencode":        filepath.Join(xdgConfig, "opencode", "skills"),
		"openhands":       ExpandUser("~/.openhands/skills"),
		"pi":              ExpandUser("~/.pi/agent/skills"),
		"pochi":           ExpandUser("~/.pochi/skills"),
		"qwen-code":       ExpandUser("~/.qwen/skills"),
		"roo":             ExpandUser("~/.roo/skills"),
		"rovodev":         ExpandUser("~/.rovodev/skills"),
		"windsurf":        ExpandUser("~/.codeium/windsurf/skills"),
		"zed":             filepath.Join(xdgConfig, "zed", "skills"),
	}
}

func automaticallyAvailableAgents(isProject bool) []string {
	want := scopeGlobal
	if isProject {
		want = scopeProject
	}
	agents := make([]string, 0, len(universalAgentScopes))
	for agent, scopes := range universalAgentScopes {
		if agent != "universal" && scopes&want != 0 {
			agents = append(agents, agent)
		}
	}
	slices.Sort(agents)
	return agents
}

// knownAgentSkillDirTemplates lists agents whose global skills directory is a
// fixed path under the user's home directory: pure data, expanded with
// ExpandUser and nothing else. Agents that need a per-agent environment
// override, an XDG_CONFIG_HOME-relative path, or filesystem probing carry
// that logic explicitly in knownAgents instead of hiding it in this table.
var knownAgentSkillDirTemplates = map[string]string{
	"adal":            "~/.adal/skills",
	"aider-desk":      "~/.aider-desk/skills",
	"astrbot":         "~/.astrbot/data/skills",
	"bob":             "~/.bob/skills",
	"codearts-agent":  "~/.codeartsdoer/skills",
	"codebuddy":       "~/.codebuddy/skills",
	"codemaker":       "~/.codemaker/skills",
	"codestudio":      "~/.codestudio/skills",
	"command-code":    "~/.commandcode/skills",
	"continue":        "~/.continue/skills",
	"cortex":          "~/.snowflake/cortex/skills",
	"firebender":      "~/.firebender/skills",
	"forgecode":       "~/.forge/skills",
	"iflow-cli":       "~/.iflow/skills",
	"inference-sh":    "~/.inferencesh/skills",
	"jazz":            "~/.jazz/skills",
	"kimchi":          "~/.config/kimchi/harness/skills",
	"kiro-cli":        "~/.kiro/skills",
	"kode":            "~/.kode/skills",
	"lingma":          "~/.lingma/skills",
	"mcpjam":          "~/.mcpjam/skills",
	"minimax-code":    "~/.minimax/skills",
	"moxby":           "~/.moxby/skills",
	"mux":             "~/.mux/skills",
	"neovate":         "~/.neovate/skills",
	"ona":             "~/.ona/skills",
	"posit-assistant": "~/.posit/assistant/skills",
	"qoder":           "~/.qoder/skills",
	"qoder-cn":        "~/.qoder-cn/skills",
	"reasonix":        "~/.reasonix/skills",
	"tabnine-cli":     "~/.tabnine/agent/skills",
	"terramind":       "~/.terramind/skills",
	"tinycloud":       "~/.tinycloud/skills",
	"trae":            "~/.trae/skills",
	"trae-cn":         "~/.trae-cn/skills",
	"zcode":           "~/.zcode/skills",
	"zencoder":        "~/.zencoder/skills",
}

func knownAgents() map[string]string {
	claudeHome := ResolveEnvPath("CLAUDE_CONFIG_DIR", "~/.claude")
	hermesHome := ResolveEnvPath("HERMES_HOME", "~/.hermes")

	known := make(map[string]string, len(knownAgentSkillDirTemplates)+2)
	for agent, template := range knownAgentSkillDirTemplates {
		known[agent] = ExpandUser(template)
	}

	known["claude-code"] = filepath.Join(claudeHome, "skills")
	known["hermes-agent"] = filepath.Join(hermesHome, "skills")

	return known
}

// agentScope is which Scope(s) an Automatically available Agent holds that
// status in. An Agent absent from universalAgentScopes needs a linkable
// directory (knownAgents / projectKnownAgents) in every Scope instead.
type agentScope int

const (
	scopeGlobal agentScope = 1 << iota
	scopeProject
)

const scopeBoth = scopeGlobal | scopeProject

// universalAgentScopes lists, per Agent, the Scope(s) confirmed (against each
// tool's own documentation or source) to read the master skills directory
// directly: Global ~/.agents/skills, Project .agents/skills. An Agent that reads
// its own dedicated directory instead — in either Scope — is not listed for
// that Scope, even if some other tool with a similar name is.
//
// replit is Scope-split because the same Agent's Global and Project behavior
// differ:
//   - replit: confirmed only for Project (docs.replit.com); Replit Agent runs
//     in the cloud with no local Global skills directory to read.
//
// Authoritative references for scopeBoth additions beyond the original set:
//   - antigravity-cli: github.com/google-antigravity/antigravity-cli/releases/tag/1.5.16
//   - augment: docs.augmentcode.com/cli/skills
//   - autohand-code: github.com/autohandai/code-cli/blob/main/docs/agent-skills.md
//   - cline: github.com/cline/cline/blob/main/apps/vscode/src/core/storage/skill-directories.ts
//   - crush: github.com/charmbracelet/crush/blob/main/internal/config/load.go
//   - devin & windsurf (Devin Desktop): docs.devin.ai/cli/extensibility/skills/overview,
//     docs.devin.ai/desktop/devin-desktop-faq, docs.devin.ai/desktop/devin-local/customizations
//   - droid: docs.factory.ai/cli/configuration/skills
//   - grok: Grok Build 1.0.97 `grok inspect --json` lists ~/.agents/skills and,
//     in a trusted project, ./.agents/skills; docs.grok.com/build/features/skills-plugins-marketplaces
//     documents the Global path. Cursor became Grok Build, which reads
//     ~/.cursor/skills by default, so "cursor" is an alias of grok and its
//     directory only a leftover root.
//   - goose: github.com/block/goose/blob/main/documentation/docs/guides/context-engineering/using-skills.md
//   - junie: junie.jetbrains.com/docs/agent-skills.html
//   - kilo: github.com/Kilo-Org/kilocode/blob/main/packages/kilo-docs/pages/customize/skills.md
//   - mistral-vibe: github.com/mistralai/mistral-vibe (vibe/core/config/harness_files/_harness_manager.py,
//     vibe/core/paths/_local_config_files.py)
//   - muse-code: dev.meta.ai/docs/muse-code/extending/
//   - openclaw: github.com/openclaw/openclaw/blob/main/docs/tools/skills.md
//   - openhands: github.com/OpenHands/software-agent-sdk/blob/main/openhands-sdk/openhands/sdk/skills/skill.py
//   - pi: github.com/badlogic/pi-mono/blob/main/packages/coding-agent/docs/skills.md
//   - pochi: github.com/TabbyML/pochi/blob/main/packages/docs/content/docs/skills.mdx
//   - qwen-code: github.com/QwenLM/qwen-code/blob/main/docs/users/features/skills.md
//   - roo: github.com/RooCodeInc/Roo-Code/blob/main/apps/docs/docs/features/skills.mdx
//   - rovodev: support.atlassian.com/rovo/docs/extend-rovo-dev-cli-with-agent-skills/
var universalAgentScopes = map[string]agentScope{
	"amp":             scopeBoth,
	"antigravity-cli": scopeBoth,
	"augment":         scopeBoth,
	"autohand-code":   scopeBoth,
	"cline":           scopeBoth,
	"codex":           scopeBoth,
	"crush":           scopeBoth,
	"devin":           scopeBoth,
	"droid":           scopeBoth,
	"gemini-cli":      scopeBoth,
	"github-copilot":  scopeBoth,
	"goose":           scopeBoth,
	"grok":            scopeBoth,
	"junie":           scopeBoth,
	"kilo":            scopeBoth,
	"kimi-code-cli":   scopeBoth,
	"mistral-vibe":    scopeBoth,
	"muse-code":       scopeBoth,
	"openclaw":        scopeBoth,
	"opencode":        scopeBoth,
	"openhands":       scopeBoth,
	"pi":              scopeBoth,
	"pochi":           scopeBoth,
	"qwen-code":       scopeBoth,
	"replit":          scopeProject,
	"roo":             scopeBoth,
	"rovodev":         scopeBoth,
	"warp":            scopeBoth,
	"windsurf":        scopeBoth,
	"zed":             scopeBoth,
	"universal":       scopeBoth,
}

var agentAliases = map[string]string{
	// Non-universal aliases
	"claude":   "claude-code",
	"hermes":   "hermes-agent",
	"aider":    "aider-desk",
	"codearts": "codearts-agent",
	"iflow":    "iflow-cli",
	"kiro":     "kiro-cli",
	"minimax":  "minimax-code",
	"posit":    "posit-assistant",
	"positai":  "posit-assistant",
	"tabnine":  "tabnine-cli",
	"forge":    "forgecode",
	"zenflow":  "zencoder",
	// Universal aliases
	"antigravity": "antigravity-cli",
	"autohand":    "autohand-code",
	"clawdbot":    "openclaw",
	"cursor":      "grok",
	"copilot":     "github-copilot",
	"factory":     "droid",
	"gemini":      "gemini-cli",
	"kilocode":    "kilo",
	"kimi":        "kimi-code-cli",
	"kimi-code":   "kimi-code-cli",
	"moltbot":     "openclaw",
	"muse":        "muse-code",
	"opendevin":   "openhands",
	"qwen":        "qwen-code",
	"roo-code":    "roo",
	"vibe":        "mistral-vibe",
}

func NormalizeAgentName(name string) string {
	low := strings.ToLower(strings.TrimSpace(name))
	if canonical, ok := agentAliases[low]; ok {
		return canonical
	}
	return low
}

type ParsedRepoSource struct {
	SourceKey string `json:"sourceKey"`
	URL       string `json:"url"`
	RepoType  string `json:"repoType"` // "github", "gitlab", "git"
	Branch    string `json:"branch,omitempty"`
	Subpath   string `json:"subpath,omitempty"`
}

var sshURLRegex = regexp.MustCompile(`^git@([^:]+):(.+?)(?:\.git)?$`)

// gistHost serves GitHub Gists; a Gist is the git repository
// https://gist.github.com/<id>.git.
const gistHost = "gist.github.com"

var gistIDRegex = regexp.MustCompile(`^[0-9a-fA-F]+$`)

// ParseGistSource reads raw as a GitHub Gist: https://gist.github.com/<id>
// or /<user>/<id>, gist:<id>, or git@gist.github.com:<id>.git. A Gist is
// keyed gist.github.com/<id>, never by its owner, so it neither changes
// with an owner's rename nor shares the GitHub owner/repo namespace; that
// key implies its HTTPS clone URL. ok reports whether raw names a Gist at
// all, and err a Gist form this tool does not read, such as a revision or
// raw-file URL. A bare id is not taken for a Gist.
func ParseGistSource(raw string) (source ParsedRepoSource, ok bool, err error) {
	raw = strings.TrimSpace(raw)
	var id, sshURL string
	lower := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(lower, "gist:"):
		id = raw[len("gist:"):]
	case strings.HasPrefix(lower, "git@"+gistHost+":"):
		id = strings.TrimSuffix(raw[len("git@"+gistHost+":"):], ".git")
		sshURL = raw
	case strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "http://"):
		u, perr := url.Parse(raw)
		if perr != nil || !strings.EqualFold(u.Hostname(), gistHost) {
			return ParsedRepoSource{}, false, nil
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) > 2 {
			return ParsedRepoSource{}, true, fmt.Errorf("%s is not a Gist this tool reads; use https://gist.github.com/<id> or gist:<id>, which follow the Gist's latest revision", raw)
		}
		id = strings.TrimSuffix(parts[len(parts)-1], ".git")
	default:
		return ParsedRepoSource{}, false, nil
	}
	if !gistIDRegex.MatchString(id) {
		return ParsedRepoSource{}, true, fmt.Errorf("%s does not name a Gist id; use https://gist.github.com/<id> or gist:<id>", raw)
	}
	id = strings.ToLower(id)
	return ParsedRepoSource{
		SourceKey: gistHost + "/" + id,
		URL:       cmp.Or(sshURL, "https://"+gistHost+"/"+id+".git"),
		RepoType:  "git",
	}, true, nil
}

func ParseRepoSource(raw string) ParsedRepoSource {
	raw = strings.TrimSpace(raw)

	// 0. A GitHub Gist. A form ParseGistSource refuses falls through;
	// ParseSource refuses it for a raw Source string before it is parsed
	// here.
	if gist, ok, err := ParseGistSource(raw); ok && err == nil {
		return gist
	}

	// 1. Prefix: gitlab:group/project
	if strings.HasPrefix(strings.ToLower(raw), "gitlab:") {
		repoPath := strings.Trim(strings.TrimPrefix(raw, raw[:7]), "/")
		return ParsedRepoSource{
			SourceKey: "gitlab.com/" + repoPath,
			URL:       "https://gitlab.com/" + repoPath + ".git",
			RepoType:  "gitlab",
		}
	}

	// Prefix: github:owner/repo
	if strings.HasPrefix(strings.ToLower(raw), "github:") {
		repoPath := strings.Trim(strings.TrimPrefix(raw, raw[:7]), "/")
		return ParsedRepoSource{
			SourceKey: repoPath,
			URL:       "https://github.com/" + repoPath + ".git",
			RepoType:  "github",
		}
	}

	// 2. SSH URLs: git@host:group/project.git or ssh://git@host/...
	if strings.HasPrefix(raw, "git@") || strings.HasPrefix(raw, "ssh://") {
		if strings.HasPrefix(raw, "git@") {
			match := sshURLRegex.FindStringSubmatch(raw)
			if match != nil {
				host := match[1]
				path := strings.Trim(match[2], "/")
				isGitHub := strings.EqualFold(host, "github.com") || strings.EqualFold(host, "github")
				repoType := "git"
				if isGitHub {
					repoType = "github"
				} else if strings.Contains(strings.ToLower(host), "gitlab") {
					repoType = "gitlab"
				}
				sourceKey := host + "/" + path
				if repoType == "github" {
					sourceKey = path
				}
				return ParsedRepoSource{
					SourceKey: sourceKey,
					URL:       raw,
					RepoType:  repoType,
				}
			}
		} else if strings.HasPrefix(raw, "ssh://") {
			u, err := url.Parse(raw)
			if err == nil {
				host := u.Hostname()
				if host == "" {
					host = "git"
				}
				path := strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), ".git")
				isGitHub := strings.Contains(strings.ToLower(host), "github")
				repoType := "git"
				if isGitHub {
					repoType = "github"
				} else if strings.Contains(strings.ToLower(host), "gitlab") {
					repoType = "gitlab"
				}
				sourceKey := host + "/" + path
				if repoType == "github" {
					sourceKey = path
				}
				return ParsedRepoSource{
					SourceKey: sourceKey,
					URL:       raw,
					RepoType:  repoType,
				}
			}
		}
	}

	// 3. HTTP / HTTPS URLs
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		u, err := url.Parse(raw)
		if err == nil {
			host := strings.ToLower(u.Host)
			path := strings.Trim(u.Path, "/")
			repoType := "git"
			if strings.Contains(host, "github") {
				repoType = "github"
			} else if strings.Contains(host, "gitlab") {
				repoType = "gitlab"
			}

			if strings.Contains(host, "github.com") {
				parts := strings.Split(path, "/")
				if len(parts) >= 4 && (parts[2] == "tree" || parts[2] == "blob") {
					owner := parts[0]
					repo := parts[1]
					branch := parts[3]
					var subpath string
					if len(parts) > 4 {
						subpath = strings.Join(parts[4:], "/")
					}
					return ParsedRepoSource{
						SourceKey: owner + "/" + repo,
						URL:       "https://" + host + "/" + owner + "/" + repo + ".git",
						RepoType:  repoType,
						Branch:    branch,
						Subpath:   subpath,
					}
				}
				cleanPath := strings.TrimSuffix(path, ".git")
				return ParsedRepoSource{
					SourceKey: cleanPath,
					URL:       "https://" + host + "/" + cleanPath + ".git",
					RepoType:  repoType,
				}
			} else if strings.Contains(host, "gitlab") {
				if strings.Contains(path, "/-/tree/") || strings.Contains(path, "/-/blob/") {
					sep := "/-/tree/"
					if strings.Contains(path, "/-/blob/") {
						sep = "/-/blob/"
					}
					parts := strings.SplitN(path, sep, 2)
					basePart := strings.TrimSuffix(parts[0], ".git")
					restParts := strings.Split(parts[1], "/")
					branch := restParts[0]
					var subpath string
					if len(restParts) > 1 {
						subpath = strings.Join(restParts[1:], "/")
					}
					return ParsedRepoSource{
						SourceKey: host + "/" + basePart,
						URL:       "https://" + host + "/" + basePart + ".git",
						RepoType:  repoType,
						Branch:    branch,
						Subpath:   subpath,
					}
				} else if strings.Contains(path, "/tree/") || strings.Contains(path, "/blob/") {
					sep := "/tree/"
					if strings.Contains(path, "/blob/") {
						sep = "/blob/"
					}
					parts := strings.SplitN(path, sep, 2)
					basePart := strings.TrimSuffix(parts[0], ".git")
					restParts := strings.Split(parts[1], "/")
					branch := restParts[0]
					var subpath string
					if len(restParts) > 1 {
						subpath = strings.Join(restParts[1:], "/")
					}
					return ParsedRepoSource{
						SourceKey: host + "/" + basePart,
						URL:       "https://" + host + "/" + basePart + ".git",
						RepoType:  repoType,
						Branch:    branch,
						Subpath:   subpath,
					}
				}
				cleanPath := strings.TrimSuffix(path, ".git")
				return ParsedRepoSource{
					SourceKey: host + "/" + cleanPath,
					URL:       "https://" + host + "/" + cleanPath + ".git",
					RepoType:  repoType,
				}
			} else {
				cleanPath := strings.TrimSuffix(path, ".git")
				protocol := "https"
				if strings.HasPrefix(raw, "http://") {
					protocol = "http"
				}
				return ParsedRepoSource{
					SourceKey: host + "/" + cleanPath,
					URL:       protocol + "://" + host + "/" + cleanPath + ".git",
					RepoType:  repoType,
				}
			}
		}
	}

	// 4. Plain shorthand: e.g. "owner/repo" or "gitlab.com/group/project"
	cleanRaw := strings.Trim(strings.TrimSuffix(raw, ".git"), "/")
	if strings.HasPrefix(cleanRaw, "gitlab.com/") {
		return ParsedRepoSource{
			SourceKey: cleanRaw,
			URL:       "https://" + cleanRaw + ".git",
			RepoType:  "gitlab",
		}
	} else if strings.Contains(cleanRaw, "/") && !strings.HasPrefix(cleanRaw, "github.com/") {
		parts := strings.Split(cleanRaw, "/")
		if strings.Contains(parts[0], ".") {
			host := parts[0]
			repoType := "git"
			if strings.Contains(strings.ToLower(host), "gitlab") {
				repoType = "gitlab"
			}
			return ParsedRepoSource{
				SourceKey: cleanRaw,
				URL:       "https://" + cleanRaw + ".git",
				RepoType:  repoType,
			}
		}
		if len(parts) >= 2 {
			sourceKey := strings.Join(parts[:2], "/")
			subpath := ""
			if len(parts) > 2 {
				subpath = strings.Join(parts[2:], "/")
			}
			return ParsedRepoSource{
				SourceKey: sourceKey,
				URL:       "https://github.com/" + sourceKey + ".git",
				RepoType:  "github",
				Subpath:   subpath,
			}
		}
		return ParsedRepoSource{
			SourceKey: cleanRaw,
			URL:       "https://github.com/" + cleanRaw + ".git",
			RepoType:  "github",
		}
	}

	cleanKey := strings.TrimPrefix(cleanRaw, "github.com/")
	return ParsedRepoSource{
		SourceKey: cleanKey,
		URL:       "https://github.com/" + cleanKey + ".git",
		RepoType:  "github",
	}
}

// InventoryKind is how Inventory classified a row: by the Skill kind Config
// declares it with, or, for occupancy Config does not declare, by its shape
// on the skills directory.
type InventoryKind int

const (
	InventoryRemote InventoryKind = iota
	InventorySymlink
	InventoryCommand
	// InventoryUntracked is a real directory or file Config does not declare.
	InventoryUntracked
	// InventoryUntrackedLink is a symlink Config does not declare.
	InventoryUntrackedLink
)

// SkillItem is one Skill as Inventory classified it against a Scope's Config
// and skills directory. It is an engine row, not a wire format: a frontend
// that needs JSON (ls --json) defines its own typed DTO and picks its own
// presentation, such as a tilde path or a Scope label (ADR-0008).
type SkillItem struct {
	Name string
	Kind InventoryKind
	// RepoType is a remote Skill's Source type: "github", "gitlab", "git", or
	// "well-known".
	RepoType string
	Source   string
	Subpath  string
	// InstalledPath is always set: the Skill's path on the skills directory
	// if it is on disk, otherwise the path it would take there.
	InstalledPath         string
	IsInstalled           bool
	IsValidSkill          bool
	Agents                []string
	Description           string
	DescriptionMissing    bool
	DescriptionOverridden bool
	// Status is how the Skill's entry on the Scope skills directory was
	// classified, one of the SkillStatus values.
	Status SkillStatus
	// Signed is whether a remote Skill's copy verified against a signature
	// when Sync last applied it.
	Signed bool
	// Unverified is whether a remote Skill's copy was applied as Trusted
	// content although its signature does not verify.
	Unverified bool
}

// SkillStatus is how Inventory classifies one Skill against the Scope skills
// directory, so every reader, Doctor and ls alike, agrees on it.
type SkillStatus string

const (
	SkillStatusMissing       SkillStatus = "missing"
	SkillStatusPresent       SkillStatus = "present"
	SkillStatusInvalid       SkillStatus = "invalid"
	SkillStatusStub          SkillStatus = "stub"
	SkillStatusIllegalLocal  SkillStatus = "illegal-local"
	SkillStatusUntracked     SkillStatus = "untracked"
	SkillStatusUntrackedLink SkillStatus = "untracked-link"
)
