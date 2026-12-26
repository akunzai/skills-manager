package updater

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNoticeCheckGating(t *testing.T) {
	baseNow := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		skipEnv   string
		req       NoticeRequest
		lastStamp string
		lastAt    time.Time
		wantCheck bool
		wantLine  string
	}{
		{
			name:      "first TTY command of the day",
			req:       NoticeRequest{Terminal: true, Command: "ls"},
			wantCheck: true,
			wantLine:  "Self-update 0.13.0 is available. Run: skills self-update",
		},
		{
			name:      "skip env",
			skipEnv:   "1",
			req:       NoticeRequest{Terminal: true, Command: "ls"},
			wantCheck: false,
		},
		{
			name:      "non-TTY",
			req:       NoticeRequest{Terminal: false, Command: "ls"},
			wantCheck: false,
		},
		{
			name:      "json output",
			req:       NoticeRequest{Terminal: true, JSONOutput: true, Command: "ls"},
			wantCheck: false,
		},
		{
			name:      "self-update command",
			req:       NoticeRequest{Terminal: true, Command: "self-update"},
			wantCheck: false,
		},
		{
			name:      "within 24h",
			req:       NoticeRequest{Terminal: true, Command: "ls"},
			lastAt:    baseNow.Add(-23 * time.Hour),
			wantCheck: false,
		},
		{
			name:      "after 24h",
			req:       NoticeRequest{Terminal: true, Command: "ls"},
			lastAt:    baseNow.Add(-24 * time.Hour),
			wantCheck: true,
			wantLine:  "Self-update 0.13.0 is available. Run: skills self-update",
		},
		{
			name:      "invalid stamp treated as never checked",
			req:       NoticeRequest{Terminal: true, Command: "ls"},
			lastStamp: "not-a-time\n",
			wantCheck: true,
			wantLine:  "Self-update 0.13.0 is available. Run: skills self-update",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(SkipSelfUpdateCheckEnv, tt.skipEnv)
			stampPath := filepath.Join(t.TempDir(), "skills-manager", "self-update-check")
			if tt.lastStamp != "" {
				if err := os.MkdirAll(filepath.Dir(stampPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(stampPath, []byte(tt.lastStamp), 0o644); err != nil {
					t.Fatal(err)
				}
			} else if !tt.lastAt.IsZero() {
				if err := writeCheckStamp(stampPath, tt.lastAt); err != nil {
					t.Fatal(err)
				}
			}

			checked := false
			nc := NoticeCheck{
				Now:       func() time.Time { return baseNow },
				StampPath: stampPath,
				Check: func() (*SelfUpdateInfo, error) {
					checked = true
					return &SelfUpdateInfo{LatestVersion: "0.13.0", UpdateAvailable: true}, nil
				},
				ExecutablePath: func() string { return "/home/tester/.local/bin/skills" },
				GOOS:           "linux",
			}

			got := nc.Notice(tt.req)
			if checked != tt.wantCheck {
				t.Fatalf("checked = %v; want %v", checked, tt.wantCheck)
			}
			if got != tt.wantLine {
				t.Fatalf("Notice = %q; want %q", got, tt.wantLine)
			}
		})
	}
}

func TestNoticeCheckWritesStampEvenOnError(t *testing.T) {
	t.Setenv(SkipSelfUpdateCheckEnv, "")
	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	stampPath := filepath.Join(t.TempDir(), "self-update-check")

	nc := NoticeCheck{
		Now:       func() time.Time { return now },
		StampPath: stampPath,
		Check: func() (*SelfUpdateInfo, error) {
			return nil, errors.New("network down")
		},
		ExecutablePath: func() string { return "/home/tester/.local/bin/skills" },
		GOOS:           "linux",
	}

	if got := nc.Notice(NoticeRequest{Terminal: true, Command: "ls"}); got != "" {
		t.Fatalf("Notice = %q; want empty on error", got)
	}
	if stamp := readCheckStamp(stampPath); !stamp.Equal(now) {
		t.Fatalf("stamp = %v; want %v written after failed check", stamp, now)
	}

	checkedAgain := false
	nc.Check = func() (*SelfUpdateInfo, error) {
		checkedAgain = true
		return &SelfUpdateInfo{LatestVersion: "0.13.0", UpdateAvailable: true}, nil
	}
	if got := nc.Notice(NoticeRequest{Terminal: true, Command: "ls"}); got != "" || checkedAgain {
		t.Fatalf("expected second check within 24h to be throttled (got=%q, checkedAgain=%v)", got, checkedAgain)
	}
}

func TestNoticeCheckSilentWhenCurrent(t *testing.T) {
	t.Setenv(SkipSelfUpdateCheckEnv, "")
	stampPath := filepath.Join(t.TempDir(), "self-update-check")
	nc := NoticeCheck{
		StampPath: stampPath,
		Check: func() (*SelfUpdateInfo, error) {
			return &SelfUpdateInfo{LatestVersion: Version, UpdateAvailable: false}, nil
		},
		ExecutablePath: func() string { return "/home/tester/.local/bin/skills" },
		GOOS:           "linux",
	}
	if got := nc.Notice(NoticeRequest{Terminal: true, Command: "ls"}); got != "" {
		t.Fatalf("Notice = %q; want empty when current", got)
	}
}

func TestNoticeCheckSelectsPackageManagerCommand(t *testing.T) {
	t.Setenv(SkipSelfUpdateCheckEnv, "")
	stampPath := filepath.Join(t.TempDir(), "self-update-check")
	nc := NoticeCheck{
		StampPath: stampPath,
		Check: func() (*SelfUpdateInfo, error) {
			return &SelfUpdateInfo{LatestVersion: "0.13.0", UpdateAvailable: true}, nil
		},
		ExecutablePath: func() string { return "/opt/homebrew/Cellar/skills-manager/0.18.0/bin/skills" },
		GOOS:           "darwin",
	}
	got := nc.Notice(NoticeRequest{Terminal: true, Command: "ls"})
	want := "Self-update 0.13.0 is available. Run: " + HomebrewUpgradeCommand
	if got != want {
		t.Fatalf("Notice = %q; want %q", got, want)
	}
}

func TestNoticeCheckHonorsXDGStateHome(t *testing.T) {
	t.Setenv(SkipSelfUpdateCheckEnv, "")
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)

	nc := NoticeCheck{
		Now: func() time.Time { return now },
		Check: func() (*SelfUpdateInfo, error) {
			return &SelfUpdateInfo{LatestVersion: "0.13.0", UpdateAvailable: true}, nil
		},
		ExecutablePath: func() string { return "/home/tester/.local/bin/skills" },
		GOOS:           "linux",
	}
	_ = nc.Notice(NoticeRequest{Terminal: true, Command: "ls"})

	wantPath := filepath.Join(state, "skills-manager", "self-update-check")
	if got := readCheckStamp(wantPath); !got.Equal(now) {
		t.Fatalf("stamp at %s = %v; want %v", wantPath, got, now)
	}
}
