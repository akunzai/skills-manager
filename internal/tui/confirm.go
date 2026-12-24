package tui

import (
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

// maxTyped is longer than any answer and keeps the line from wrapping.
const maxTyped = 8

// confirmButtons label the answers with the letters that type them; the
// default is the uppercase one, as in the plain [y/N] suffix.
func confirmButtons(defaultYes bool) (yes, no string) {
	if defaultYes {
		return "[ (Y)es ]", "[ (n)o ]"
	}
	return "[ (y)es ]", "[ (N)o ]"
}

func confirmAnswer(response string, defaultYes bool) bool {
	response = strings.TrimSpace(strings.ToLower(response))
	if response == "" {
		return defaultYes
	}
	return response == "y" || response == "yes"
}

// runConfirm reads the answer after a question that is already on screen. It
// asks the terminal where the cursor is, draws the buttons there, and falls
// back to the plain suffix when no position arrives.
func runConfirm(session *listSession, suffix string, defaultYes bool) (bool, error) {
	yes, no := confirmButtons(defaultYes)
	buttons := yes + buttonGap + no
	out := os.Stdout
	session.startMouse()
	defer session.stopMouse()

	var typed []byte
	var early []inputEvent
	column := 0
	session.width, session.height, _ = term.GetSize(int(out.Fd()))
	session.query()
	waiting := true
	for {
		var e inputEvent
		if !waiting && len(early) > 0 {
			e, early = early[0], early[1:]
		} else {
			e = session.next()
		}
		if e.err != nil {
			return false, e.err
		}
		width, height, err := term.GetSize(int(out.Fd()))
		if err == nil && (width != session.width || height != session.height) {
			// Reflow can move the buttons, so draw them again on a new line.
			session.width, session.height = width, height
			fmt.Fprint(out, "\r\n")
			session.query()
			waiting = true
			if e.mouse || e.position {
				continue
			}
		}
		if waiting {
			switch {
			case e.key == keyInterrupt:
				fmt.Fprint(out, "\r\n")
				return false, fmt.Errorf("interrupted")
			case e.position && len(buttons)+2+maxTyped < session.width:
				column, session.origin = e.x+1, e.y
				if e.x+len(buttons)+2+maxTyped >= session.width {
					fmt.Fprint(out, "\r\n")
					column, session.origin = 1, min(e.y+1, session.height)
				} else {
					fmt.Fprint(out, " ")
				}
				fmt.Fprintf(out, "%s: %s", buttons, typed)
				waiting = false
			case e.position || time.Now().After(session.queryUntil):
				session.mouse = e.position
				fmt.Fprintf(out, "%s%s", suffix, typed)
				waiting = false
			}
			if e.char != 0 {
				early = append(early, e)
			}
			continue
		}
		if e.mouse {
			if e.button != 0 || session.origin == 0 || e.y != session.origin || repeatsSubmit() {
				continue
			}
			answer := buttonAt(yes, no, e.x-column+1)
			if answer < 0 {
				continue
			}
			lastClickSubmit = time.Now()
			fmt.Fprint(out, strings.Repeat("\b \b", len(typed)))
			fmt.Fprintf(out, "%s\r\n", []string{"yes", "no"}[answer])
			return answer == 0, nil
		}
		switch c := e.char; {
		case c == 3:
			fmt.Fprint(out, "\r\n")
			return false, fmt.Errorf("interrupted")
		case c == '\r' || c == '\n' || c == 4: // Enter, Ctrl+D
			fmt.Fprint(out, "\r\n")
			return confirmAnswer(string(typed), defaultYes), nil
		case c == 8 || c == 127: // Backspace
			if len(typed) > 0 {
				typed = typed[:len(typed)-1]
				fmt.Fprint(out, "\b \b")
			}
		case c >= 0xc0:
			// One mark per non-ASCII character: it must not read as an
			// empty response, which would take the default.
			c = '?'
			fallthrough
		case c >= ' ' && c < 127:
			if len(typed) < maxTyped {
				typed = append(typed, c)
				fmt.Fprintf(out, "%c", c)
			}
		}
	}
}
