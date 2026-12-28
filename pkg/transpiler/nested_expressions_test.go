package transpiler

import (
	"strings"
	"testing"
)

func TestNestedExpressions(t *testing.T) {
	tests := map[string]string{
		"_ = dgo.Map(xs, |x| x == \"\" ? 1 : 2)":                                 "func(x string) int",
		"_ = dgo.Map([]*Config{c}, |q| q?.Name ?? \"d\")":                        "func(q *Config) string",
		"_ = dgo.Map(xs, |x| match x { \"\" => 1.5, _ => 2.5 })":                 "func(x string) float64",
		"g := |x: int| x % 2 == 0 ? x : -x; _ = g(1) + 1":                        "func(x int) int",
		"x := ok ? match xs[0] { \"\" => 1, _ => 2 } : 3; _ = x + 1":             "var x int",
		"x := match xs[0] { \"\" => c.Nick ?? \"d\", _ => \"e\" }; _ = x + \"\"": "return *v",
		"x := match xs[0] { \"\" => 1, _ => 2.5 }; _ = x / 2":                    "func() float64",
		"if ok ? xs[0] == \"\" : false {; }":                                     "func() bool",
		"switch ok ? 1 : 2 {; case 1:; }":                                        "switch func() int",
	}
	for body, want := range tests {
		t.Run(body, func(t *testing.T) {
			out := transpileAndCheck(t, inferredTypesHeader+strings.ReplaceAll(body, "; ", "\n\t")+"\n}\n")
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in:\n%s", want, out)
			}
		})
	}
}
