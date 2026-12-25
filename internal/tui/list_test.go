package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/akunzai/skills-manager/internal/presentation"
)

const (
	enter  = "\r"
	escape = "\x1b"
	down   = "\x1b[B"
)

func TestSelectByKeyboard(t *testing.T) {
	options := []SelectOption{{Key: "a", Title: "Alpha"}, {Key: "b", Title: "Beta"}}
	for _, tt := range []struct {
		name, input, want string
		err               error
	}{
		{"Enter picks the default", enter, "a", nil},
		{"Down then Enter picks the second", down + enter, "b", nil},
		{"Esc cancels", escape, "", ErrCancelled},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			var err error
			out := typed(tt.input, func(s *session) {
				got, err = runSelect("Choose a scope:", options, 0, presentation.Style{}, s)
			})
			if got != tt.want || err != tt.err {
				t.Fatalf("got %q, %v; want %q, %v", got, err, tt.want, tt.err)
			}
			for _, shown := range []string{"Choose a scope:", "Alpha", "Beta"} {
				if !strings.Contains(out, shown) {
					t.Fatalf("%q is missing from the output: %q", shown, out)
				}
			}
		})
	}
}

// Choosing nothing is an answer; backing out is ErrCancelled.
func TestMultiSelectByKeyboard(t *testing.T) {
	flat := func(items ...SelectOption) func(*session) ([]string, error) {
		return func(s *session) ([]string, error) {
			return runMultiSelect("pick", items, presentation.Style{}, s)
		}
	}
	grouped := func(items ...SelectOption) func(*session) ([]string, error) {
		return func(s *session) ([]string, error) {
			return runGroupedMultiSelect("pick", GroupedItems{"repo": items}, nil, presentation.Style{}, s)
		}
	}
	alpha, beta := SelectOption{Key: "alpha"}, SelectOption{Key: "beta"}
	for _, tt := range []struct {
		name, input string
		prompt      func(*session) ([]string, error)
		want        []string
		cancelled   bool
	}{
		{"flat Space adds to what was selected", " " + enter, flat(alpha, SelectOption{Key: "beta", Selected: true}), []string{"alpha", "beta"}, false},
		{"grouped Space on a header selects the group", " " + enter, grouped(alpha, beta), []string{"alpha", "beta"}, false},
		{"flat empty choice", enter, flat(alpha), nil, false},
		{"grouped empty choice", enter, grouped(alpha), nil, false},
		{"flat cancel", escape, flat(alpha), nil, true},
		{"grouped cancel", escape, grouped(alpha), nil, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			var err error
			typed(tt.input, func(s *session) { got, err = tt.prompt(s) })
			if errors.Is(err, ErrCancelled) != tt.cancelled || (err != nil && !tt.cancelled) {
				t.Fatalf("err = %v; want cancelled = %v", err, tt.cancelled)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v; want %v", got, tt.want)
			}
		})
	}
}
