package tui

import (
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/term"
)

const (
	pollInterval = 25 * time.Millisecond
	// escapeTimeout is how long an unfinished escape sequence is waited for
	// before a lone ESC counts as the Esc key.
	escapeTimeout = 80 * time.Millisecond
	// locateTimeout is how long the terminal has to say where the cursor is.
	locateTimeout = 250 * time.Millisecond
	// doubleClickInterval is the usual desktop default; terminals report only
	// single presses, so the prompt pairs them itself.
	doubleClickInterval = 500 * time.Millisecond

	mouseOn     = "\x1b[?1000h\x1b[?1006h" // presses, with SGR coordinates
	mouseOff    = "\x1b[?1000l\x1b[?1006l"
	askPosition = "\x1b[6n"
)

// ErrCancelled is how a list reports that the user backed out of it, as
// opposed to choosing nothing.
var ErrCancelled = errors.New("cancelled")

// ListOptions applies to one prompt; keyboard interaction is always available.
type ListOptions struct{ NoMouse bool }

// screen is a terminal with what outlives one prompt on it.
type screen struct {
	terminal
	// unanswered counts position queries across prompts. A reply does not say
	// which query it answers, and one meant for an earlier prompt or window
	// size would put the click targets in the wrong place, so only the reply
	// to the latest query counts as a position.
	unanswered int
	// clickSubmit is when a click last submitted a prompt. Consecutive prompts
	// draw at the same place, so the second press of a double-click on a
	// button would otherwise answer the next prompt before the user has read
	// it.
	clickSubmit time.Time
}

var ttyScreen = &screen{terminal: tty{}}

type eventKind int

const (
	// eventIdle is input that means nothing to a prompt; next never returns it.
	eventIdle eventKind = iota
	eventKey
	// eventClick is a left press, eventWheel a wheel step. Both come only
	// while the prompt is located.
	eventClick
	eventWheel
	// eventLocated answers locate with the cursor's position.
	eventLocated
	// eventNoMouse says the terminal did not answer locate, so there will be
	// no clicks.
	eventNoMouse
	// eventResize says the window changed, so the prompt must be drawn and
	// located again.
	eventResize
	eventError
)

type event struct {
	kind eventKind
	key  keyType
	char byte // the raw byte of a key, zero for an escape sequence
	x, y int
	down bool // the wheel's direction
	err  error
}

// session is one prompt's conversation with the terminal. It owns mouse
// reporting, finding the prompt on screen, window size changes, and the
// timing of all of them, and hands the prompt settled events.
//
// The prompt draws itself, calls locate with the cursor where it wants the
// position of, and loops on next. runSession closes the session.
type session struct {
	*screen
	mouse     bool // clicks are wanted and the terminal may still report them
	reporting bool
	located   bool
	locating  bool
	deadline  time.Time // when locating gives up

	width, height int
	pending       []byte
	escapeAt      time.Time
	held          []event
	clicked       bool // the last event handed over was a click
}

func newSession(s *screen, mouse bool) *session {
	width, height, _ := s.size()
	return &session{screen: s, mouse: mouse, width: width, height: height}
}

// wantsMouse reports whether a prompt with these options takes clicks.
func wantsMouse(options []ListOptions) bool {
	return (len(options) == 0 || !options[0].NoMouse) && term.IsTerminal(int(os.Stdout.Fd()))
}

// runSession puts the process's terminal in raw mode for one prompt.
func runSession(mouse bool, run func(*session) error) error {
	fd := int(os.Stdin.Fd())
	restoreOutput, err := enableVTOutput()
	if err != nil {
		return err
	}
	defer restoreOutput()
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	defer func() {
		_ = term.Restore(fd, oldState)
		fmt.Fprint(os.Stdout, showCursor)
	}()
	s := newSession(ttyScreen, mouse)
	defer s.close()
	return run(s)
}

// locate asks where the cursor is. The answer is an eventLocated, or an
// eventNoMouse when there is none.
func (s *session) locate() {
	s.located = false
	s.locating = true
	s.deadline = s.now()
	if !s.mouse {
		return
	}
	if !s.reporting {
		s.reporting = true
		fmt.Fprint(s, mouseOn)
	}
	s.askPosition()
}

func (s *session) askPosition() {
	s.deadline = s.now().Add(locateTimeout)
	s.unanswered++
	fmt.Fprint(s, askPosition)
}

// dropMouse stops mouse reporting for the rest of the session: the terminal
// did not say where the prompt is, or the prompt cannot take clicks there.
func (s *session) dropMouse() {
	s.mouse, s.located, s.locating = false, false, false
	if s.reporting {
		s.reporting = false
		fmt.Fprint(s, mouseOff)
	}
}

// next waits for the next event the prompt has to act on.
func (s *session) next() event {
	for {
		e := s.settle()
		if e.kind != eventIdle {
			s.clicked = e.kind == eventClick
			return e
		}
	}
}

// settle reads one event and decides what it means now: a window change or a
// missed deadline comes before the key it was noticed with, and a click or
// position that no longer applies is dropped.
func (s *session) settle() event {
	var e event
	if len(s.held) > 0 {
		e, s.held = s.held[0], s.held[1:]
	} else {
		e = s.read()
	}
	if e.kind == eventError {
		return e
	}
	if width, height, err := s.size(); err == nil && (width != s.width || height != s.height) {
		s.width, s.height = width, height
		s.located, s.locating = false, false
		s.hold(e)
		return event{kind: eventResize}
	}
	if s.locating && s.now().After(s.deadline) {
		s.dropMouse()
		s.hold(e)
		return event{kind: eventNoMouse}
	}
	switch e.kind {
	case eventLocated:
		if !s.locating {
			return event{}
		}
		s.located, s.locating = true, false
	case eventClick, eventWheel:
		if !s.located || s.now().Sub(s.clickSubmit) <= doubleClickInterval {
			return event{}
		}
	}
	return e
}

// hold keeps a key for the next call. Mouse events and positions are not
// kept: the prompt is about to move.
func (s *session) hold(e event) {
	if e.kind == eventKey {
		s.held = append([]event{e}, s.held...)
	}
}

// close ends the session. With reporting on, it turns it off and reads until
// the terminal confirms having done so: a slow terminal may still be sending
// the release of the click that submitted, which would otherwise reach the
// next prompt or the user's shell.
func (s *session) close() {
	if s.clicked {
		s.clickSubmit = s.now()
	}
	if !s.reporting {
		return
	}
	s.reporting = false
	fmt.Fprint(s, mouseOff)
	s.askPosition()
	for s.now().Before(s.deadline) {
		if e := s.read(); e.kind == eventLocated || e.kind == eventError {
			return
		}
	}
}

// read parses one event from the terminal, or eventIdle when nothing arrived
// within pollInterval.
func (s *session) read() event {
	for {
		if len(s.pending) > 0 {
			b := s.pending
			if b[0] != 27 {
				s.pending = b[1:]
				return event{kind: eventKey, key: parseKey(b[:1]), char: b[0]}
			}
			if len(b) > 1 && b[1] != '[' && b[1] != 'O' {
				s.pending = b[1:]
				return event{kind: eventKey, key: keyEscape}
			}
			for i := 2; i < len(b); i++ {
				if b[i] >= 0x40 && b[i] <= 0x7e {
					s.pending = b[i+1:]
					s.escapeAt = time.Time{}
					return s.parseSequence(b[:i+1])
				}
			}
			if s.escapeAt.IsZero() {
				s.escapeAt = s.now()
			}
			if s.now().Sub(s.escapeAt) > escapeTimeout {
				s.pending = nil
				s.escapeAt = time.Time{}
				if len(b) == 1 {
					return event{kind: eventKey, key: keyEscape}
				}
				return event{}
			}
		}
		b, err := s.terminal.read(pollInterval)
		if err != nil {
			return event{kind: eventError, err: err}
		}
		if len(b) == 0 {
			return event{}
		}
		s.pending = append(s.pending, b...)
	}
}

func (s *session) parseSequence(sequence []byte) event {
	var e event
	switch sequence[len(sequence)-1] {
	case 'R':
		if _, err := fmt.Sscanf(string(sequence), "\x1b[%d;%dR", &e.y, &e.x); err != nil {
			return event{}
		}
		s.unanswered = max(0, s.unanswered-1)
		if s.unanswered > 0 {
			return event{}
		}
		e.kind = eventLocated
		return e
	case 'M':
		var button int
		if _, err := fmt.Sscanf(string(sequence), "\x1b[<%d;%d;%dM", &button, &e.x, &e.y); err != nil {
			return event{}
		}
		switch button {
		case 0:
			e.kind = eventClick
		case 64, 65:
			e.kind, e.down = eventWheel, button == 65
		default:
			return event{}
		}
		return e
	}
	return event{kind: eventKey, key: parseKey(sequence)}
}
