package tui

import (
	"reflect"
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
	for _, tt := range []struct{ name, input, want string }{
		{"Enter picks the default", enter, "a"},
		{"Down then Enter picks the second", down + enter, "b"},
		{"Esc cancels", escape, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			var err error
			out := typed(tt.input, func(s *session) {
				got, err = runSelect("Choose a scope:", options, 0, presentation.Style{}, s)
			})
			requireNoError(t, err)
			if got != tt.want {
				t.Fatalf("got %q; want %q", got, tt.want)
			}
			for _, shown := range []string{"Choose a scope:", "Alpha", "Beta"} {
				if !strings.Contains(out, shown) {
					t.Fatalf("%q is missing from the output: %q", shown, out)
				}
			}
		})
	}
}

// Callers tell a cancelled prompt from an empty choice by nil alone.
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
	}{
		{"flat Space adds to what was selected", " " + enter, flat(alpha, SelectOption{Key: "beta", Selected: true}), []string{"alpha", "beta"}},
		{"grouped Space on a header selects the group", " " + enter, grouped(alpha, beta), []string{"alpha", "beta"}},
		{"flat empty choice", enter, flat(alpha), []string{}},
		{"grouped empty choice", enter, grouped(alpha), []string{}},
		{"flat cancel", escape, flat(alpha), nil},
		{"grouped cancel", escape, grouped(alpha), nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			var err error
			typed(tt.input, func(s *session) { got, err = tt.prompt(s) })
			requireNoError(t, err)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v; want %#v", got, tt.want)
			}
		})
	}
}
