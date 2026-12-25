package tui

import (
	"fmt"
	"strings"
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
// draws the buttons where the terminal says the cursor is, and falls back to
// the plain suffix when it does not say.
func runConfirm(s *session, suffix string, defaultYes bool) (bool, error) {
	yes, no := confirmButtons(defaultYes)
	buttons := yes + buttonGap + no
	var typed []byte
	var early []event // keys typed before the choices are on screen
	drawn := false
	row, column := 0, 0
	drawPlain := func() {
		row = 0 // no buttons to click
		fmt.Fprintf(s, "%s%s", suffix, typed)
		drawn = true
	}

	s.locate()
	for {
		var e event
		if drawn && len(early) > 0 {
			e, early = early[0], early[1:]
		} else {
			e = s.next()
		}
		switch e.kind {
		case eventError:
			return false, e.err
		case eventResize:
			// Reflow can move the buttons, so draw them again on a new line.
			fmt.Fprint(s, "\r\n")
			drawn = false
			s.locate()
		case eventNoMouse:
			drawPlain()
		case eventLocated:
			if len(buttons)+2+maxTyped >= s.width {
				// The mouse stays on: a wider window has room for buttons.
				drawPlain()
				continue
			}
			row, column = e.y, e.x+1
			if e.x+len(buttons)+2+maxTyped >= s.width {
				fmt.Fprint(s, "\r\n")
				row, column = min(e.y+1, s.height), 1
			} else {
				fmt.Fprint(s, " ")
			}
			fmt.Fprintf(s, "%s: %s", buttons, typed)
			drawn = true
		case eventClick:
			answer := buttonAt(yes, no, e.x-column+1)
			if e.y != row || answer < 0 {
				continue
			}
			fmt.Fprint(s, strings.Repeat("\b \b", len(typed)))
			fmt.Fprintf(s, "%s\r\n", []string{"yes", "no"}[answer])
			return answer == 0, nil
		case eventKey:
			if e.key == keyInterrupt {
				fmt.Fprint(s, "\r\n")
				return false, fmt.Errorf("interrupted")
			}
			if !drawn {
				early = append(early, e)
				continue
			}
			switch c := e.char; {
			case c == '\r' || c == '\n' || c == 4: // Enter, Ctrl+D
				fmt.Fprint(s, "\r\n")
				return confirmAnswer(string(typed), defaultYes), nil
			case c == 8 || c == 127: // Backspace
				if len(typed) > 0 {
					typed = typed[:len(typed)-1]
					fmt.Fprint(s, "\b \b")
				}
			case c >= 0xc0:
				// One mark per non-ASCII character: it must not read as an
				// empty response, which would take the default.
				c = '?'
				fallthrough
			case c >= ' ' && c < 127:
				if len(typed) < maxTyped {
					typed = append(typed, c)
					fmt.Fprintf(s, "%c", c)
				}
			}
		}
	}
}
