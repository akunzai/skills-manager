package models

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestStoreLocalSourceGlobalScopeUsesTildePath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGENTS_HOME", filepath.Join(home, ".agents"))

	globalSkills := filepath.Join(home, ".agents", "skills")
	absSource := filepath.Join(home, "code", "my-skill")

	if got, want := (Scope{SkillsDir: globalSkills, Root: home}).StoreLocalSource(absSource), "~/code/my-skill"; got != want {
		t.Errorf("StoreLocalSource(global) = %q; want %q", got, want)
	}
}

func TestStoreLocalSourceProjectScopeInsideProjectIsRelative(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGENTS_HOME", filepath.Join(home, ".agents"))

	projectRoot := filepath.Join(home, "workspace", "demo")
	skillsDir := filepath.Join(projectRoot, ".agents", "skills")
	absSource := filepath.Join(projectRoot, "my-skill")

	if got, want := (Scope{SkillsDir: skillsDir, IsProject: true, Root: projectRoot}).StoreLocalSource(absSource), "my-skill"; got != want {
		t.Errorf("StoreLocalSource(inside project) = %q; want %q", got, want)
	}
}

func TestStoreLocalSourceProjectScopeOutsideProjectUsesTildePath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGENTS_HOME", filepath.Join(home, ".agents"))

	projectRoot := filepath.Join(home, "workspace", "demo")
	skillsDir := filepath.Join(projectRoot, ".agents", "skills")
	absSource := filepath.Join(home, "elsewhere", "my-skill")

	if got, want := (Scope{SkillsDir: skillsDir, IsProject: true, Root: projectRoot}).StoreLocalSource(absSource), "~/elsewhere/my-skill"; got != want {
		t.Errorf("StoreLocalSource(outside project) = %q; want %q", got, want)
	}
}

func TestLocalSymlinkTargetProjectScopeInsideProjectIsRelative(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGENTS_HOME", filepath.Join(home, ".agents"))

	projectRoot := filepath.Join(home, "workspace", "demo")
	skillsDir := filepath.Join(projectRoot, ".agents", "skills")
	absSource := filepath.Join(projectRoot, "my-skill")

	if got, want := (Scope{SkillsDir: skillsDir, IsProject: true, Root: projectRoot}).LocalSymlinkTarget(absSource), filepath.Join("..", "..", "my-skill"); got != want {
		t.Errorf("LocalSymlinkTarget(inside project) = %q; want %q", got, want)
	}
}

func TestLocalSymlinkTargetGlobalScopeStaysAbsolute(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGENTS_HOME", filepath.Join(home, ".agents"))

	globalSkills := filepath.Join(home, ".agents", "skills")
	absSource := filepath.Join(home, "code", "my-skill")

	if got := (Scope{SkillsDir: globalSkills, Root: home}).LocalSymlinkTarget(absSource); got != absSource {
		t.Errorf("LocalSymlinkTarget(global) = %q; want %q", got, absSource)
	}
}

func TestResolveLocalSourceAbsoluteSourceReturnedAsIs(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "my-skill")
	if got := (Scope{IsProject: true, Root: "/anything"}).ResolveLocalSource(abs); got != abs {
		t.Errorf("ResolveLocalSource(absolute) = %q; want %q", got, abs)
	}
}

func TestResolveLocalSourceRelativeSourceResolvesAgainstProjectRoot(t *testing.T) {
	projectRoot := filepath.Join(t.TempDir(), "demo")
	got := (Scope{IsProject: true, Root: projectRoot}).ResolveLocalSource("my-skill")
	want := filepath.Join(projectRoot, "my-skill")
	if got != want {
		t.Errorf("ResolveLocalSource(relative) = %q; want %q", got, want)
	}
}

func TestResolveLocalSourceTildeSourceExpandsToHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	got := (Scope{IsProject: true, Root: "/anything"}).ResolveLocalSource("~/elsewhere/my-skill")
	want := filepath.Join(home, "elsewhere", "my-skill")
	if got != want {
		t.Errorf("ResolveLocalSource(tilde) = %q; want %q", got, want)
	}
}

func TestLocalSourceInsideSkillsDir(t *testing.T) {
	skillsDir := filepath.Join(t.TempDir(), ".agents", "skills")
	inside := filepath.Join(skillsDir, "mine")
	nested := filepath.Join(skillsDir, "mine", "nested")
	sibling := skillsDir + "-backup"
	outside := filepath.Join(filepath.Dir(skillsDir), "local-skills", "mine")

	if !LocalSourceInsideSkillsDir(skillsDir, skillsDir) {
		t.Error("the skills directory itself is inside")
	}
	if !LocalSourceInsideSkillsDir(inside, skillsDir) {
		t.Error("a Skill directory on the skills directory is inside")
	}
	if !LocalSourceInsideSkillsDir(nested, skillsDir) {
		t.Error("a nested path under the skills directory is inside")
	}
	if LocalSourceInsideSkillsDir(outside, skillsDir) {
		t.Error("a sibling of the skills directory is not inside")
	}
	if LocalSourceInsideSkillsDir(sibling, skillsDir) {
		t.Errorf("%q must not count as inside %q", sibling, skillsDir)
	}
	if LocalSourceInsideSkillsDir("", skillsDir) || LocalSourceInsideSkillsDir(inside, "") {
		t.Error("empty paths are not inside")
	}
}

// Scope kind is the flag choice (ADR-0012): a Global Scope whose skills
// directory was moved with --skills-dir still links its home's Agent
// directories and stores local Sources as it would at the default path.
func TestGlobalScopeWithMovedSkillsDirStaysGlobal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGENTS_HOME", filepath.Join(home, ".agents"))
	work := filepath.Join(home, "work")
	scope := NewGlobalScope("", filepath.Join(work, "skills"), "")

	if got, want := scope.Agents().KnownDirs()["claude-code"], filepath.Join(home, ".claude", "skills"); got != want {
		t.Errorf("claude-code dir = %q, want %q", got, want)
	}
	if got, want := scope.StoreLocalSource(filepath.Join(work, "my-skill")), "~/work/my-skill"; got != want {
		t.Errorf("StoreLocalSource = %q, want %q", got, want)
	}
	if scope.Root != home {
		t.Errorf("Root = %q, want %q", scope.Root, home)
	}
}

// A Project Scope whose skills directory was moved with --skills-dir keeps
// its Agent directories and relative Sources in the project it runs in.
func TestProjectScopeWithMovedSkillsDirStaysInItsProject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGENTS_HOME", filepath.Join(home, ".agents"))
	project := filepath.Join(home, "workspace", "demo")
	scope := NewProjectScope(project, "", filepath.Join(home, ".agents", "skills"), "")

	if got, want := scope.Agents().KnownDirs()["claude-code"], filepath.Join(project, ".claude", "skills"); got != want {
		t.Errorf("claude-code dir = %q, want %q", got, want)
	}
	if got, want := scope.StoreLocalSource(filepath.Join(project, "my-skill")), "my-skill"; got != want {
		t.Errorf("StoreLocalSource = %q, want %q", got, want)
	}
	if scope.Root != project {
		t.Errorf("Root = %q, want %q", scope.Root, project)
	}
}

func TestProjectScopeWithoutRootPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("RootDir of a Project Scope with no Root must panic, not resolve against the working directory")
		}
	}()
	(Scope{IsProject: true}).RootDir()
}

// A Source inside the skills directory is Illegal-local only while it is
// there to keep; one a self-link replaced, or one that is gone, is missing.
func TestLocalSourceIsIllegal(t *testing.T) {
	skillsDir := filepath.Join(t.TempDir(), ".agents", "skills")
	kept := filepath.Join(skillsDir, "kept")
	if err := os.MkdirAll(kept, 0o755); err != nil {
		t.Fatal(err)
	}
	loop := filepath.Join(skillsDir, "loop")
	if err := os.Symlink("loop", loop); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	outside := filepath.Join(filepath.Dir(skillsDir), "local-skills", "mine")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}

	if !LocalSourceIsIllegal(kept, skillsDir) {
		t.Error("a directory on the skills directory is Illegal-local")
	}
	if LocalSourceIsIllegal(loop, skillsDir) {
		t.Error("a self-link left no directory to keep; its Source is missing")
	}
	if LocalSourceIsIllegal(filepath.Join(skillsDir, "gone"), skillsDir) {
		t.Error("a Source that is gone is missing, not Illegal-local")
	}
	if LocalSourceIsIllegal(outside, skillsDir) {
		t.Error("a Source outside the skills directory is not Illegal-local")
	}
}

func TestFindProjectRoot(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGENTS_HOME", filepath.Join(home, ".agents"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	mkdir := func(parts ...string) string {
		t.Helper()
		dir := filepath.Join(append([]string{home}, parts...)...)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	write := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitInit := func(dir string) {
		t.Helper()
		if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
			t.Fatalf("git init %s: %v\n%s", dir, err, out)
		}
	}

	// A checkout whose Config sits at its top, run from two levels down.
	repo := mkdir("code", "repo")
	gitInit(repo)
	write(filepath.Join(repo, ".agents", "skills.json"))
	deep := mkdir("code", "repo", "src", "app")

	// A checkout with a nested package holding a root-level skills.json.
	mono := mkdir("code", "mono")
	gitInit(mono)
	pkg := mkdir("code", "mono", "packages", "web")
	write(filepath.Join(pkg, "skills.json"))
	pkgSrc := mkdir("code", "mono", "packages", "web", "src")

	// A checkout with no Config yet.
	bare := mkdir("code", "bare")
	gitInit(bare)
	bareSub := mkdir("code", "bare", "docs")

	// A Config above the checkout must not be taken.
	write(filepath.Join(home, "code", ".agents", "skills.json"))

	// A dotfiles checkout at home holds the Global Config.
	gitInit(home)
	write(filepath.Join(home, ".agents", "skills.json"))
	homeSub := mkdir("notes")

	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, cwd, want string
	}{
		{"subdirectory finds the Config at the top", deep, repo},
		{"top of the checkout", repo, repo},
		{"nearest Config wins", pkgSrc, pkg},
		{"a Config below cwd is not looked for", mono, mono},
		{"no Config falls back to the checkout top", bareSub, bare},
		{"never takes the Global Config", homeSub, home},
		{"outside git keeps the working directory", outside, outside},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := FindProjectRoot(tc.cwd); got != tc.want {
				t.Errorf("FindProjectRoot(%q) = %q; want %q", tc.cwd, got, tc.want)
			}
		})
	}
}
