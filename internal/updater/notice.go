package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/akunzai/skills-manager/internal/models"
)

const SkipSelfUpdateCheckEnv = "SKILLS_SKIP_SELF_UPDATE_CHECK"

const NoticeCheckTimeoutSec = 2

const noticeCheckInterval = 24 * time.Hour

// NoticeRequest is what the CLI knows about the current invocation for the
// daily Self-update notice.
type NoticeRequest struct {
	Terminal   bool
	JSONOutput bool
	Command    string
}

// NoticeCheck evaluates the daily TTY Self-update notice (ADR-0006, ADR-0011).
// Zero fields default to production behaviour.
type NoticeCheck struct {
	Now            func() time.Time
	StampPath      string
	Check          func() (*SelfUpdateInfo, error)
	ExecutablePath func() string
	GOOS           string
}

// Notice returns the daily TTY Self-update notice line when an update is
// available, or "" when skipped, throttled, up to date, or unreachable.
func (c NoticeCheck) Notice(req NoticeRequest) string {
	nowFn := c.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	stampPath := c.StampPath
	if stampPath == "" {
		stampPath = checkStampPath()
	}
	checkFn := c.Check
	if checkFn == nil {
		checkFn = func() (*SelfUpdateInfo, error) {
			return CheckSelfUpdateWithTimeout("", NoticeCheckTimeoutSec)
		}
	}
	execPathFn := c.ExecutablePath
	if execPathFn == nil {
		execPathFn = GetCurrentExecutablePath
	}
	goos := c.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}

	last := readCheckStamp(stampPath)
	if !allowSelfUpdateNotice(skipSelfUpdateCheck(), req.Terminal, req.JSONOutput, req.Command, nowFn(), last) {
		return ""
	}
	info, err := checkFn()
	_ = writeCheckStamp(stampPath, nowFn())
	if err != nil || info == nil || !info.UpdateAvailable {
		return ""
	}
	command := "skills self-update"
	if pkgMgr := ClassifyExecutablePath(execPathFn(), goos); pkgMgr != nil {
		command = pkgMgr.Command
	}
	return noticeLine(info.LatestVersion, command)
}

// noticeLine is the daily TTY notice. command is normally "skills
// self-update"; a caller whose executable a package manager owns passes
// that package manager's upgrade command instead (see
// ClassifyExecutablePath), the one command that works whether or not
// self-update runs it (ADR-0011).
func noticeLine(latestVersion, command string) string {
	return fmt.Sprintf("Self-update %s is available. Run: %s", latestVersion, command)
}

func skipSelfUpdateCheck() bool {
	return os.Getenv(SkipSelfUpdateCheckEnv) != ""
}

func allowSelfUpdateNotice(skipEnv, terminal, jsonOutput bool, command string, now, last time.Time) bool {
	if skipEnv || !terminal || jsonOutput || command == "self-update" {
		return false
	}
	if last.IsZero() {
		return true
	}
	return now.Sub(last) >= noticeCheckInterval
}

func checkStampPath() string {
	stateHome := models.ResolveEnvPath("XDG_STATE_HOME", "~/.local/state")
	return filepath.Join(stateHome, "skills-manager", "self-update-check")
}

func readCheckStamp(path string) time.Time {
	data, err := os.ReadFile(path)
	if err != nil {
		return time.Time{}
	}
	unix, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(unix, 0)
}

func writeCheckStamp(path string, at time.Time) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strconv.FormatInt(at.Unix(), 10)+"\n"), 0o644)
}
