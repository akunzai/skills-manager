package tui

import (
	"io"
	"strings"
	"time"
)

// scriptTerminal is a terminal a test scripts. Its clock moves only while a
// prompt waits for input, so nothing here sleeps.
type scriptTerminal struct {
	out           strings.Builder
	width, height int
	clock         time.Time
	steps         []any
	idleUntil     time.Time
	drained       time.Time
	// answers replies to position queries, in order, as the terminal would:
	// before anything scripted later. "" leaves a query unanswered.
	answers []string
	queries int
}

// Steps of a script: a string is input arriving in one read, a time.Duration
// is a pause, a [2]int is the window's new width and height, and a func runs
// as the prompt waits, to look at the output so far.

// resizeTyping is a step where input arrives as the window changes.
type resizeTyping struct {
	width, height int
	input         string
}

func newScriptTerminal(steps ...any) *scriptTerminal {
	return &scriptTerminal{width: 80, height: 24, clock: time.Unix(1_000_000, 0), steps: steps}
}

func (t *scriptTerminal) Write(p []byte) (int, error) {
	for range strings.Count(string(p), askPosition) {
		if t.queries < len(t.answers) && t.answers[t.queries] != "" {
			t.steps = append([]any{t.answers[t.queries]}, t.steps...)
		}
		t.queries++
	}
	return t.out.Write(p)
}

func (t *scriptTerminal) size() (int, int, error) { return t.width, t.height, nil }
func (t *scriptTerminal) now() time.Time          { return t.clock }

func (t *scriptTerminal) read(timeout time.Duration) ([]byte, error) {
	if t.clock.Before(t.idleUntil) {
		t.clock = t.clock.Add(timeout)
		return nil, nil
	}
	if len(t.steps) == 0 {
		// A prompt still waiting long after its script ended would hang.
		if t.drained.IsZero() {
			t.drained = t.clock
		}
		if t.clock.Sub(t.drained) > 5*time.Second {
			return nil, io.EOF
		}
		t.clock = t.clock.Add(timeout)
		return nil, nil
	}
	step := t.steps[0]
	t.steps = t.steps[1:]
	switch step := step.(type) {
	case string:
		return []byte(step), nil
	case time.Duration:
		t.idleUntil = t.clock.Add(step)
	case [2]int:
		t.width, t.height = step[0], step[1]
	case resizeTyping:
		t.width, t.height = step.width, step.height
		return []byte(step.input), nil
	case func():
		step()
	}
	return nil, nil
}

// prompt runs one prompt on the terminal, as runSession does on the real one.
func (t *scriptTerminal) prompt(s *screen, mouse bool, run func(*session)) {
	session := newSession(s, mouse)
	defer session.close()
	run(session)
}

// typed runs run on a terminal without a mouse where the user types input.
func typed(input string, run func(*session)) string {
	t := newScriptTerminal(input)
	t.prompt(&screen{terminal: t}, false, run)
	return t.out.String()
}
