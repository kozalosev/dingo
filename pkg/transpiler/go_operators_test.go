package transpiler

import (
	"strings"
	"testing"
)

// Dingo expressions can contain any Go expression.
func TestGoExpressionsInTernary(t *testing.T) {
	tests := []struct{ expr, want string }{
		{"n % 2 == 0 ? 1 : n << 3", "if n % 2 == 0 { return 1 } return n << 3"},
		{"a &^ b != 0 ? a ^ b : a | b", "if a &^ b != 0 { return a ^ b } return a | b"},
		{"n & 0x1F > 0 ? 1e9 : 0b1010_1010", "if n & 0x1F > 0 { return 1e9 } return 0b1010_1010"},
		{"!ok ? 1.5e-3 : ^n", "if !ok { return 1.5e-3 } return ^n"},
		{"ok ? &P{n: 1} : &P{}", "if ok { return &P{n: 1} } return &P{}"},
		{"ok ? pkg.P{1} : List[int]{2}", "if ok { return pkg.P{1} } return List[int]{2}"},
		{"ok ? []byte(s) : []byte{1, 2}", "if ok { return []byte(s) } return []byte{1, 2}"},
		{"ok ? map[string]int{\"a\": 1} : nil", "if ok { return map[string]int{\"a\": 1} } return nil"},
		{"ok ? func() int { return 1 } : func() int { return 2 }", "if ok { return func() int { return 1 } } return func() int { return 2 }"},
		{"ok ? 'a' : 'b'", "if ok { return 'a' } return 'b'"},
		{"ok ? <-ch : s[1:n]", "if ok { return <-ch } return s[1:n]"},
	}
	normalize := func(s string) string { return strings.Join(strings.Fields(s), "") }
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			src := "package main\n\nfunc f() any {\n\treturn " + tt.expr + "\n}\n"
			out, err := PureASTTranspile([]byte(src), "test.dingo")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(normalize(string(out)), normalize(tt.want)) {
				t.Errorf("missing %q in:\n%s", tt.want, out)
			}
		})
	}
}
