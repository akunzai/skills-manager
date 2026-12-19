package models

import (
	"cmp"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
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
