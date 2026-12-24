package tui

import "time"

// doubleClickInterval is the usual desktop default; terminals report only
// single presses, so the prompt pairs them itself.
const doubleClickInterval = 500 * time.Millisecond

const (
	confirmButton = "[ Confirm ]"
	cancelButton  = "[ Cancel ]"
	buttonGap     = "  "
	listButtons   = confirmButton + buttonGap + cancelButton + buttonGap
)

// lastClickSubmit is when a click last submitted a prompt. Consecutive prompts
// draw at the same place, so the second press of a double-click on a button
// would otherwise answer the next prompt before the user has read it.
var lastClickSubmit time.Time

func repeatsSubmit() bool {
	return time.Since(lastClickSubmit) <= doubleClickInterval
}

// buttonAt returns which of two buttons, drawn buttonGap apart from column 1,
// covers column x: 0, 1, or -1 for neither.
func buttonAt(first, second string, x int) int {
	start := len(first) + len(buttonGap) + 1
	switch {
	case x >= 1 && x <= len(first):
		return 0
	case x >= start && x < start+len(second):
		return 1
	}
	return -1
}

func listButtonAt(x int) keyType {
	switch buttonAt(confirmButton, cancelButton, x) {
	case 0:
		return keyEnter
	case 1:
		return keyEscape
	}
	return keyUnknown
}
