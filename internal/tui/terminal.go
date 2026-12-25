package tui

import (
	"io"
	"os"
	"time"

	"golang.org/x/term"
)

// terminal is what a prompt session needs of the terminal: raw input bytes,
// output, the window size, and the clock its timeouts run on.
type terminal interface {
	io.Writer
	// read waits up to timeout for input; none in time is no bytes, no error.
	read(timeout time.Duration) ([]byte, error)
	size() (width, height int, err error)
	now() time.Time
}

// tty is the process's own terminal.
type tty struct{}

func (tty) Write(p []byte) (int, error)                { return os.Stdout.Write(p) }
func (tty) read(timeout time.Duration) ([]byte, error) { return readInput(timeout) }
func (tty) size() (int, int, error)                    { return term.GetSize(int(os.Stdout.Fd())) }
func (tty) now() time.Time                             { return time.Now() }
