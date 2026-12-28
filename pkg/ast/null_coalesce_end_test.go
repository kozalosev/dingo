package ast

import "testing"

func TestNullCoalesceBoundaries(t *testing.T) {
	tests := map[string]string{
		"x := a ?? []string{\"t\"}\nf()":         "a ?? []string{\"t\"}",
		"x := a ?? &P{1}\nf()":                   "a ?? &P{1}",
		"x := a ?? -1\nf()":                      "a ?? -1",
		"x := a ?? map[string]int{}[\"k\"]\nf()": "a ?? map[string]int{}[\"k\"]",
		"x := a ??\n\tb.c(1).d\nf()":             "a ??\n\tb.c(1).d",
		"x := a ?? b ?? true\nf()":               "a ?? b ?? true",
		"if a ?? b {\n}":                         "a ?? b",
		"x := a ?? b == c":                       "a ?? b",
	}
	for src, want := range tests {
		locs, err := FindDingoExpressions([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if len(locs) != 1 {
			t.Errorf("%q: got %d expressions, want 1", src, len(locs))
		} else if got := src[locs[0].Start:locs[0].End]; got != want {
			t.Errorf("%q: got %q, want %q", src, got, want)
		}
	}
}
