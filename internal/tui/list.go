package tui

import (
	"fmt"

	"github.com/akunzai/skills-manager/internal/presentation"
)

type loopResult int

const (
	loopContinue loopResult = iota
	loopRedraw
	loopDone
)

type listKeyHandler func(k keyType, cursor, visible int, scrollable bool) (newCursor int, result loopResult, err error)

type listLoop struct {
	title        string
	style        presentation.Style
	cursorIdx    int
	click        func(row, column int) keyType
	total        func() int
	instructions func(scrollable bool) [2]string
	extraHeader  func(windowStart int, scrollable bool) string
	rowLine      func(i, cursorIdx, width int) string
	footer       func(windowStart, windowEnd, total int, scrollable bool) string
	handle       listKeyHandler
}

func selectFooter(windowStart, windowEnd, total int, _ bool) string {
	remaining := total - windowEnd
	if remaining > 0 {
		return fmt.Sprintf("  ▼ (%d more below)", remaining)
	}
	if windowStart > 0 {
		return fmt.Sprintf("  ▲ (%d more above)", windowStart)
	}
	return ""
}

func groupedFooter(_, windowEnd, total int, scrollable bool) string {
	if !scrollable {
		return ""
	}
	remaining := total - windowEnd
	if remaining > 0 {
		return fmt.Sprintf("  ▼ (%d more below)", remaining)
	}
	return ""
}

func blankHeader(_ int, _ bool) string { return "" }

// run draws the list and handles events until handle is done. A window too
// small for the list at the start is an error; one that becomes too small
// suspends it.
func (l listLoop) run(s *session) error {
	contentWidth, maxVisible, frameLines, ok := promptViewport(s.width, s.height)
	if !ok {
		return fmt.Errorf("terminal is too small for interactive selection")
	}
	cursorIdx := l.cursorIdx
	windowStart := 0
	visibleCount := 0
	isScrollable := false
	rendered := false
	suspended := false
	origin := 0 // the frame's first row, once the terminal has located it
	style := l.style

	render := func() {
		fmt.Fprint(s, redrawPrefix(rendered, frameLines))
		total := l.total()
		var windowEnd int
		windowStart, visibleCount, windowEnd, isScrollable = viewportWindow(cursorIdx, windowStart, total, maxVisible)
		instructions := l.instructions(isScrollable)
		fmt.Fprintf(s, "%s%s%s%s\r\n", style.Bold, style.Cyan, clipLine(l.title, contentWidth), style.Reset)
		fmt.Fprintf(s, "%s%s%s%s\r\n", clearLine, style.Dim, clipLine(instructions[0], contentWidth), style.Reset)
		fmt.Fprintf(s, "%s%s%s%s\r\n", clearLine, style.Dim, clipLine(instructions[1], contentWidth), style.Reset)
		header := l.extraHeader(windowStart, isScrollable)
		if origin > 0 {
			header = listButtons + header
		}
		fmt.Fprintf(s, "%s%s\r\n", clearLine, clipLine(header, contentWidth))
		for i := windowStart; i < windowEnd; i++ {
			fmt.Fprintf(s, "%s%s\r\n", clearLine, clipLine(l.rowLine(i, cursorIdx, contentWidth), contentWidth))
		}
		for i := visibleCount; i < maxVisible; i++ {
			fmt.Fprintf(s, "%s\r\n", clearLine)
		}
		fmt.Fprintf(s, "%s%s\r\n", clearLine, clipLine(l.footer(windowStart, windowEnd, total, isScrollable), contentWidth))
		rendered = true
	}

	fmt.Fprint(s, hideCursor)
	render()
	s.locate()
	for {
		e := s.next()
		k := e.key
		// The row under the pointer, -1 for the buttons above the first.
		row := e.y - origin - 4
		onList := e.x >= 1 && e.x <= contentWidth && row >= -1 && row < visibleCount
		switch e.kind {
		case eventError:
			return e.err
		case eventResize:
			// Reflow can move the old frame. Start afresh rather than erasing
			// unrelated output using an obsolete relative cursor anchor.
			origin = 0
			rendered = false
			fmt.Fprint(s, "\r\n")
			width, visible, frame, ok := promptViewport(s.width, s.height)
			suspended = !ok
			if suspended {
				fmt.Fprintf(s, "%s\r\n", clipLine("Enlarge the terminal to continue; Esc to cancel.", max(s.width-1, 0)))
				continue
			}
			contentWidth, maxVisible, frameLines = width, visible, frame
			render()
			s.locate()
			continue
		case eventNoMouse:
			continue
		case eventLocated:
			// The cursor is on the line after the frame.
			if e.x != 1 || e.y <= frameLines || e.y > s.height {
				s.dropMouse()
				continue
			}
			origin = e.y - frameLines
			render()
			continue
		case eventWheel:
			if !onList || row < 0 {
				continue
			}
			delta := -3
			if e.down {
				delta = 3
			}
			windowStart = max(0, min(windowStart+delta, l.total()-visibleCount))
			cursorIdx = max(windowStart, min(cursorIdx, windowStart+visibleCount-1))
			render()
			continue
		case eventClick:
			switch {
			case !onList:
				continue
			case row < 0:
				k = listButtonAt(e.x)
			default:
				cursorIdx = windowStart + row
				k = l.click(cursorIdx, e.x)
				render()
			}
		case eventKey:
			if suspended && k != keyEscape && k != keyInterrupt {
				continue
			}
		}
		newCursor, result, err := l.handle(k, cursorIdx, visibleCount, isScrollable)
		cursorIdx = newCursor
		switch result {
		case loopDone:
			fmt.Fprint(s, "\r\n")
			return err
		case loopRedraw:
			render()
		}
	}
}
