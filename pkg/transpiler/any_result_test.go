package transpiler

import (
	"strings"
	"testing"
)

// The type of a function that returns different types must stay any.
func TestAnyResultIsKept(t *testing.T) {
	for _, body := range []string{
		"g := func() any {\n\t\tif ok {\n\t\t\treturn 1\n\t\t}\n\t\treturn \"a\"\n\t}\n\t_ = g()",
		"_ = func() any {\n\t\tif ok {\n\t\t\treturn 1\n\t\t}\n\t\treturn \"a\"\n\t}()",
	} {
		out := transpileAndCheck(t, inferredTypesHeader+body+"\n}\n")
		if !strings.Contains(out, "func() any {") {
			t.Errorf("lost any in:\n%s", out)
		}
	}
}
