package transpiler

import (
	"strings"
	"testing"
)

func TestMatchConstantPatterns(t *testing.T) {
	const src = `package main

import "net/http"

func status(code int) string {
	return match code {
		http.StatusOK => "ok",
		http.StatusNotFound => "not found",
		-1 => "unknown",
		_ => "other",
	}
}

func kind(r rune) string {
	k := match r {
		'a' => "letter",
		'\n' => "newline",
		_ => "other",
	}
	return k
}
`
	out, err := PureASTTranspile([]byte(src), "test.dingo")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"case http.StatusOK:",
		"case http.StatusNotFound:",
		"case -1:",
		"case 'a':",
		`case '\n':`,
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s in:\n%s", want, out)
		}
	}
}
