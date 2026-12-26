package cli

import (
	"fmt"

	"github.com/akunzai/skills-manager/internal/tui"
	"github.com/akunzai/skills-manager/internal/updater"
	"github.com/spf13/cobra"
)

var (
	selfUpdateNoticeIsTerminal = tui.IsTerminal
	selfUpdateNotice           updater.NoticeCheck
	selfUpdateNoticeCmd        *cobra.Command
)

func maybeNotifySelfUpdate(cmd *cobra.Command) {
	jsonOutput := false
	if flag, err := cmd.Flags().GetBool("json"); err == nil {
		jsonOutput = flag
	}
	line := selfUpdateNotice.Notice(updater.NoticeRequest{
		Terminal:   selfUpdateNoticeIsTerminal(),
		JSONOutput: jsonOutput,
		Command:    cmd.Name(),
	})
	if line != "" {
		fmt.Fprintln(cmd.ErrOrStderr(), line)
	}
}
