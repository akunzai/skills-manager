# Lessons Learned & Gotchas

Key development insights, architectural gotchas, and environment nuances discovered during the development of `skills-manager`.

## Terminal & UI

- **`[tty/raw-escape-sequences]`**: In raw terminal mode, multi-byte ANSI escape sequences (e.g. arrow keys `\x1b[A`, `Home` `\x1b[H`) arrive in packets. Rather than reading single bytes sequentially, read into a buffer (e.g. `os.File.Read(buf)` with length check) and inspect byte patterns to reliably distinguish standalone `Esc` keypresses from navigation escapes without timing jitter.

## Configuration & File System

- **`[config/symlinks]`**: `skills.json` is often a symlink into synced storage. In-place edits such as `sed -i ''` (macOS/BSD) fail on it with `in-place editing only works for regular files`, and a temp-file-and-rename write silently replaces the link with a regular file. Write through the link with `os.WriteFile` on the original path, as `SaveConfig` does; `TestSaveConfigKeepsSymlink` guards this.
- **`[macos/bsd-sed-word-boundary]`**: BSD `sed` (macOS default) does not support `\b`, so a bulk rename like `sed -i '' 's/\bfoo\b/Bar/g' *.go` matches nothing and exits 0 — the rename silently no-ops, and `go build` still passes because the untouched code is still valid. Nothing downstream catches it. Use `python3`/`perl` for word-boundary rewrites, and verify a rename landed by grepping for the old identifier rather than trusting the exit code.

## Windows & Platform Compatibility

- **`[powershell/windowsapps-stub]`**: On Windows, Microsoft Store App Execution Aliases can create 0-byte stub executables in `PATH`. This causes `Get-Command` to return truthy while execution fails with exit code 9009. When locating external binaries in PowerShell installer scripts, test execution with error suppression (`2>$null`), check `$LASTEXITCODE -eq 0`, and validate output rather than relying solely on `Get-Command`.
- **`[agents/symlink-discovery-unconfirmed]`**: Codex and the GitHub Copilot CLI are confirmed to follow symlinks for Skill discovery; Claude Code is not — no documentation states it, and a report exists of a half-working state where the model loads a symlinked Skill while the listing command does not show it. So "my skill does not appear" against a `skills doctor` that exits 0 is upstream behaviour to confirm before it is treated as a skills-manager defect.
