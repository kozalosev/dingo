package transpiler

import (
	"strings"
	"testing"
)

func TestTernaryTypes(t *testing.T) {
	tests := map[string]string{
		"x := ok ? c : c2; _ = x.Name":                                      "var x *Config",
		"x := ok ? xs[0] : \"none\"; _ = x + \"\"":                          "var x string",
		"x := ok ? \"none\" : xs[0]; _ = x + \"\"":                          "var x string",
		"x := ok ? 1 : 2.5; _ = x / 2":                                      "var x float64",
		"x := ok ? nil : c; _ = x.Name":                                     "var x *Config",
		"x := ok ? 'a' : 'b'; _ = string(x)":                                "var x rune",
		"x := ok ? len(xs) > 1 : false; _ = !x":                             "var x bool",
		"x := ok ? 1 : \"a\"; _ = x":                                        "var x any",
		"x := ok ? os.Stdin : os.Stdout; _ = x.Name()":                      "var x *os.File",
		"x := ok ? \"a\" : c.DB.Host != \"\" ? \"b\" : xs[0]; _ = x + \"\"": "var x string",
		"use(ok ? 1 : 2, nil)":                                              "func() int64",
		"use(1, ok ? os.Stdin : strings.NewReader(\"\"))":                   "func() io.Reader",
		"use(1, nil, ok ? 1 : \"a\", ok ? 1 : 2)":                           "func() any",
		"var x int64 = ok ? 1 : 2; _ = x":                                   "func() int64",
		"var x int64; x = ok ? 1 : (ok ? 2 : 3); _ = x":                     "func() int64",
		"_ = Config{Name: ok ? \"a\" : \"b\"}":                              "func() string",
		"_ = m[\"a\"] + (ok ? 1 : 2)":                                       "func() int",
		"_ = int64(m[\"a\"]) + (ok ? 1 : 2)":                                "func() int64",
		"_ = dgo.Map(ok ? xs : nil, |x| x + \"!\")":                         "func(x string) string",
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

func TestNullCoalesceTypes(t *testing.T) {
	tests := map[string]string{
		"x := c.Nick ?? xs[0]; _ = x + \"\"":            "return *v",
		"x := c.Nick ?? c2.Nick; _ = *x":                "return v",
		"x := c.Nick ?? c2.Nick ?? \"z\"; _ = x + \"\"": "return *v",
		"x := c ?? c2; _ = x.Name":                      "func() *Config",
		"x := c.Tags ?? []string{\"t\"}; _ = x[0]":      "func() []string",
		"x := c.DB.User ?? \"root\"; _ = x + \"\"":      "return v.MustSome()",
		"x := load() ?? 5; _ = x + 1":                   "return v.MustOk()",
		"x := c?.Name ?? \"d\"; _ = x + \"\"":           "x = c.Name",
		"x := c?.Nick ?? xs[0]; _ = x + \"\"":           "x = *c.Nick",
		"x := c?.DB?.Host ?? xs[0]; _ = x + \"\"":       "x = c.DB.Host",
		"x := c?.DB?.Port ?? 5; _ = x + 1":              "x = *c.DB.Port",
		"x := c?.DB?.User ?? \"root\"; _ = x + \"\"":    "x = c.DB.User.MustSome()",
		"x := c?.Get() ?? xs[0]; _ = x + \"\"":          "return tmp.Get()",
		"x := c?.Next()?.Name ?? \"n\"; _ = x + \"\"":   "return \"n\"",
		"_ = (c?.Name ?? \"d\") + \"!\"":                "return tmp.Name",
		"v := \"x\"; _ = (c.Nick ?? v) + \"!\"":         "return *v1",
	}
	for body, want := range tests {
		t.Run(body, func(t *testing.T) {
			out := transpileAndCheck(t, inferredTypesHeader+strings.ReplaceAll(body, "; ", "\n\t")+"\n}\n")
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in:\n%s", want, out)
			}
			if strings.Contains(out, "__dingo") {
				t.Errorf("unresolved placeholder in:\n%s", out)
			}
		})
	}
}
