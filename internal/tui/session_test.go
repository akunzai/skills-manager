package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/akunzai/skills-manager/internal/presentation"
)

// at is the terminal's reply that the cursor is at row y, column x. A list's
// frame on a 24-row window is 23 rows, so with the cursor at 24;1 the first
// item is on row 5 and the Confirm and Cancel buttons on row 4.
func at(y, x int) string { return fmt.Sprintf("\x1b[%d;%dR", y, x) }

// press is a mouse press: button 0 is left, 2 right, 64 and 65 the wheel.
func press(button, x, y int) string { return fmt.Sprintf("\x1b[<%d;%d;%dM", button, x, y) }
func click(x, y int) string         { return press(0, x, y) }

var plain = presentation.Style{}

func pickMany(keys ...string) func(*session) string {
	return func(s *session) string {
		var items []SelectOption
		for _, key := range keys {
			items = append(items, SelectOption{Key: key})
		}
		got, err := runMultiSelect("Choose skills", items, plain, s)
		return fmt.Sprintf("%v %v", got, err)
	}
}

func pickGrouped(groups GroupedItems) func(*session) string {
	return func(s *session) string {
		got, err := runGroupedMultiSelect("Choose skills", groups, nil, plain, s)
		return fmt.Sprintf("%v %v", got, err)
	}
}

func pickOne(s *session) string {
	got, err := runSelect("Choose scope", []SelectOption{{Key: "alpha"}, {Key: "beta"}}, 0, plain, s)
	return fmt.Sprintf("%v %v", got, err)
}

func ask(s *session) string {
	got, err := runConfirm(s, " [y/N]: ", false)
	return fmt.Sprintf("%v %v", got, err)
}

func numbered(prefix string, n int) (keys []string) {
	for i := range n {
		keys = append(keys, fmt.Sprintf("%s-%02d", prefix, i))
	}
	return keys
}

func TestPromptMouse(t *testing.T) {
	collapsing := make(GroupedItems)
	for i := range 5 {
		collapsing[fmt.Sprintf("g%d", i)] = []SelectOption{{Key: fmt.Sprintf("g%d-skill", i)}}
	}
	collapsing["g3"] = nil
	for _, key := range numbered("child", 8) {
		collapsing["g3"] = append(collapsing["g3"], SelectOption{Key: key})
	}
	const wait = 700 * time.Millisecond // longer than a double-click

	for _, tt := range []struct {
		name    string
		height  int
		prompt  func(*session) string
		located string
		steps   []any
		want    string
	}{
		{name: "a click toggles a row", prompt: pickMany("alpha", "beta"), located: at(24, 1),
			steps: []any{click(10, 6), enter}, want: "[beta] <nil>"},
		{name: "a click only focuses a single-select row", prompt: pickOne, located: at(24, 1),
			steps: []any{click(10, 6), wait, enter}, want: "beta <nil>"},
		{name: "a double-click picks a row", prompt: pickOne, located: at(24, 1),
			steps: []any{click(10, 6), click(10, 6)}, want: "beta <nil>"},
		{name: "clicks on two rows are no double-click", prompt: pickOne, located: at(24, 1),
			steps: []any{click(10, 5), click(10, 6), escape}, want: " cancelled"},
		{name: "slow clicks are no double-click", prompt: pickOne, located: at(24, 1),
			steps: []any{click(10, 6), wait, click(10, 6), escape}, want: " cancelled"},
		{name: "Confirm button", prompt: pickOne, located: at(24, 1),
			steps: []any{click(10, 6), click(1, 4)}, want: "beta <nil>"},
		{name: "Cancel button", prompt: pickMany("alpha"), located: at(24, 1),
			steps: []any{click(10, 5), click(14, 4)}, want: "[] cancelled"},
		{name: "the gap between buttons and a right click do nothing", prompt: pickOne, located: at(24, 1),
			steps: []any{click(12, 4), press(2, 1, 4), press(2, 14, 4), down, enter}, want: "beta <nil>"},
		{name: "only a left press on a row toggles it", prompt: pickMany("alpha", "beta"), located: at(24, 1),
			steps: []any{press(2, 10, 5), press(4, 10, 5), press(32, 10, 5), "\x1b[<0;10;5m", click(10, 1), click(10, 7), enter}, want: "[] <nil>"},
		{name: "an event split across reads, and several in one read", prompt: pickMany("alpha", "beta"), located: at(24, 1),
			steps: []any{"\x1b[<0;", 30 * time.Millisecond, "10;6M", "\x1b[A " + enter}, want: "[alpha beta] <nil>"},
		{name: "the wheel scrolls", height: 10, prompt: pickMany(numbered("item", 10)...), located: at(10, 1),
			steps: []any{press(65, 10, 5) + " " + enter}, want: "[item-03] <nil>"},
		{name: "a group opens without being selected", prompt: pickGrouped(GroupedItems{"fixture": {{Key: "master"}, {Key: "child", DependsOn: "master"}, {Key: "beta"}}}), located: at(24, 1),
			// Selecting master covers child, which a click cannot deselect.
			steps: []any{click(7, 5), click(12, 6), click(12, 7), enter}, want: "[master] <nil>"},
		{name: "collapsing a scrolled group moves the rows back", height: 12, prompt: pickGrouped(collapsing), located: at(12, 1),
			// The focused fourth header scrolls to row 5. Once collapsed, the
			// five groups fit: row 7 is g2, and row 10 is blank.
			steps: []any{click(7, 8), press(65, 10, 5), click(7, 5), click(10, 7), click(10, 10), enter}, want: "[g2-skill] <nil>"},

		// The question ends at column 10, so yes covers 12-20 and no 23-30.
		{name: "yes button", prompt: ask, located: at(24, 11),
			steps: []any{click(20, 24)}, want: "true <nil>"},
		{name: "no button after typing", prompt: ask, located: at(24, 11),
			steps: []any{"y", click(23, 24)}, want: "false <nil>"},
		{name: "a click beside the answers or a right click does nothing", prompt: ask, located: at(24, 11),
			steps: []any{click(21, 24), click(12, 23), press(2, 12, 24), enter}, want: "false <nil>"},
		{name: "a typed answer with a correction", prompt: ask, located: at(24, 11),
			steps: []any{"n\x7fyes" + enter}, want: "true <nil>"},
		{name: "a non-ASCII answer is not the default", prompt: func(s *session) string {
			got, err := runConfirm(s, " [Y/n]: ", true)
			return fmt.Sprintf("%v %v", got, err)
		}, located: at(24, 11),
			steps: []any{"é" + enter}, want: "false <nil>"},
		{name: "Ctrl+C", prompt: ask, located: at(24, 11),
			steps: []any{"\x03"}, want: "false interrupted"},
		{name: "buttons with no room beside the question move down a row", height: 24, prompt: ask, located: at(10, 70),
			steps: []any{click(3, 10), click(3, 11)}, want: "true <nil>"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			term := newScriptTerminal(tt.steps...)
			if tt.height > 0 {
				term.height = tt.height
			}
			term.answers = []string{tt.located, at(1, 1)}
			var got string
			term.prompt(&screen{terminal: term}, true, func(s *session) { got = tt.prompt(s) })
			if got != tt.want {
				t.Fatalf("got %q; want %q\n%q", got, tt.want, term.out.String())
			}
		})
	}
}

// A terminal that never says where the cursor is gets no clicks, so a prompt
// stops asking for them at once and works from the keyboard.
func TestPromptWithoutAPositionTurnsTheMouseOff(t *testing.T) {
	for _, tt := range []struct {
		name   string
		prompt func(*session) string
		input  string
		want   string
	}{
		{"list", pickMany("alpha", "beta"), "j " + enter, "[beta] <nil>"},
		{"question", ask, "y" + enter, "true <nil>"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var term *scriptTerminal
			term = newScriptTerminal(locateTimeout+2*pollInterval, pollInterval, func() {
				if !strings.Contains(term.out.String(), mouseOff) {
					t.Errorf("mouse reporting is still on: %q", term.out.String())
				}
			}, tt.input)
			var got string
			term.prompt(&screen{terminal: term}, true, func(s *session) { got = tt.prompt(s) })
			if got != tt.want {
				t.Fatalf("got %q; want %q", got, tt.want)
			}
		})
	}
}

func TestPromptResize(t *testing.T) {
	t.Run("a click waits for the new position", func(t *testing.T) {
		term := newScriptTerminal(click(10, 6), [2]int{60, 12}, click(10, 5), at(12, 1), enter)
		term.answers = []string{at(24, 1), "", at(1, 1)}
		var got string
		term.prompt(&screen{terminal: term}, true, func(s *session) { got = pickMany("alpha", "beta")(s) })
		if got != "[beta] <nil>" {
			t.Fatalf("got %q; want only beta selected", got)
		}
	})
	t.Run("a window too small takes no answer", func(t *testing.T) {
		term := newScriptTerminal(" ", [2]int{15, 5}, click(10, 5)+" "+enter, [2]int{60, 12}, enter)
		term.answers = []string{at(24, 1), at(12, 1), at(1, 1)}
		var got string
		term.prompt(&screen{terminal: term}, true, func(s *session) { got = pickMany("alpha", "beta")(s) })
		if got != "[alpha] <nil>" || !strings.Contains(term.out.String(), "Enlarge") {
			t.Fatalf("got %q; want alpha, answered after enlarging\n%q", got, term.out.String())
		}
	})
	t.Run("a question gets its buttons back once there is room", func(t *testing.T) {
		term := newScriptTerminal([2]int{25, 24}, pollInterval, click(12, 24), [2]int{80, 24}, pollInterval, click(3, 24))
		term.answers = []string{at(24, 11), at(24, 1), at(24, 1), at(1, 1)}
		var got string
		term.prompt(&screen{terminal: term}, true, func(s *session) { got = ask(s) })
		if got != "true <nil>" || !strings.Contains(term.out.String(), "[y/N]") {
			t.Fatalf("got %q; want the click on Yes taken after widening\n%q", got, term.out.String())
		}
	})
	t.Run("a key typed as the window changes is kept", func(t *testing.T) {
		term := newScriptTerminal(resizeTyping{60, 12, " "}, enter)
		term.answers = []string{at(24, 1), at(12, 1), at(1, 1)}
		var got string
		term.prompt(&screen{terminal: term}, true, func(s *session) { got = pickMany("alpha", "beta")(s) })
		if got != "[alpha] <nil>" {
			t.Fatalf("got %q; want alpha selected", got)
		}
	})
	t.Run("only the reply to the last query places a question's buttons", func(t *testing.T) {
		term := newScriptTerminal([2]int{70, 24}, pollInterval, [2]int{60, 24}, pollInterval,
			at(10, 11)+at(11, 1)+at(12, 1), click(14, 11), click(14, 12))
		term.answers = []string{"", "", "", at(1, 1)}
		var got string
		term.prompt(&screen{terminal: term}, true, func(s *session) { got = ask(s) })
		if got != "false <nil>" {
			t.Fatalf("got %q; want the click on No taken", got)
		}
	})
}

// Prompts follow each other on one screen, so what one leaves behind must not
// answer the next.
func TestConsecutivePrompts(t *testing.T) {
	t.Run("a double-click on Confirm answers one prompt", func(t *testing.T) {
		term := newScriptTerminal(click(1, 4), click(1, 4), 700*time.Millisecond, click(10, 6), click(1, 4))
		term.answers = []string{at(24, 1), at(24, 1), at(24, 1), at(24, 1)}
		screen := &screen{terminal: term}
		var first, second string
		term.prompt(screen, true, func(s *session) { first = pickMany("alpha")(s) })
		term.prompt(screen, true, func(s *session) { second = pickOne(s) })
		if first != "[] <nil>" || second != "beta <nil>" {
			t.Fatalf("got %q then %q; want the second press ignored", first, second)
		}
	})
	t.Run("a late position reply does not place the next prompt", func(t *testing.T) {
		// The list is answered before its reply arrives, and its closing
		// query times out; both replies reach the question.
		term := newScriptTerminal(enter, locateTimeout+pollInterval, at(24, 1)+at(24, 1)+at(24, 11), click(3, 24), click(12, 24))
		term.answers = []string{"", "", "", at(1, 1)}
		screen := &screen{terminal: term}
		var answer string
		term.prompt(screen, true, func(s *session) { pickMany("alpha")(s) })
		term.prompt(screen, true, func(s *session) { answer = ask(s) })
		if answer != "true <nil>" {
			t.Fatalf("got %q; want only the click on Yes taken", answer)
		}
	})
	t.Run("the release of the answering click is read before the prompt ends", func(t *testing.T) {
		term := newScriptTerminal(click(12, 24), "\x1b[<0;12;24m"+at(24, 1), "left for the shell")
		term.answers = []string{at(24, 11), ""}
		term.prompt(&screen{terminal: term}, true, func(s *session) { ask(s) })
		if len(term.steps) != 1 {
			t.Fatalf("%d reads left; want the release read and nothing after it", len(term.steps))
		}
	})
}
