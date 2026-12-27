package codegen

import (
	"reflect"
	"strings"
	"testing"
)

// The trailing ? keeps go/parser from reading the source, as in real Dingo files.
func TestInferReturnTypesWithTypeLiteralsInSignature(t *testing.T) {
	tests := []struct {
		name, src string
		want      []string
	}{
		{"interface parameter", "func f(v interface{}, s string) (int, error) {\n\tn := g(s)?\n}", []string{"0"}},
		{"interface result", "func f(s string) (interface{}, string, error) {\n\tn := g(s)?\n}", []string{"nil", `""`}},
		{"struct parameter", "func f(v struct{ a, b int }) (bool, error) {\n\tn := g(s)?\n}", []string{"false"}},
		{"interface with methods", "func f(v interface{ M() struct{} }) (int, error) {\n\tn := g(s)?\n}", []string{"0"}},
		{"closure", "func f() {\n\th := func(v interface{}) (int, error) {\n\t\tn := g(s)?\n\t}\n}", []string{"0"}},
		{"void closure", "func f() (int, error) {\n\th := func() {\n\t\tn := g(s)?\n\t}\n}", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := "package p\n\n" + tt.src + "\n"
			got := InferReturnTypes([]byte(src), strings.Index(src, "g(s)"))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExtractFunctionSignaturesWithTypeLiterals(t *testing.T) {
	got := extractFunctionSignatures([]byte("package p\n\nfunc a(v interface{}) (int, error) {\n\tx := g()?\n}\n\nfunc b(s struct{ n int }) error {\n}\n"))
	for _, want := range []string{"func a(v interface{}) (int, error)  {}", "func b(s struct{ n int }) error  {}"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
