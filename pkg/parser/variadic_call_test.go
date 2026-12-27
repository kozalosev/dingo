package parser

import (
	"testing"

	"github.com/MadAppGang/dingo/pkg/tokenizer"
)

func TestVariadicSpreadInCall(t *testing.T) {
	for _, src := range []string{"f(xs...)", "fmt.Println(a, g(b...), xs...)"} {
		p := NewPrattParser(tokenizer.New([]byte(src)))
		expr := p.ParseExpression(PrecLowest)
		if len(p.Errors()) > 0 {
			t.Errorf("%s: %v", src, p.Errors())
		} else if expr == nil || expr.String() != src {
			t.Errorf("got %v, want %s", expr, src)
		}
	}
}
