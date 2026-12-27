package parser

import (
	"testing"

	"github.com/MadAppGang/dingo/pkg/tokenizer"
)

func TestSafeNavigationCallArguments(t *testing.T) {
	for _, src := range []string{"c?.Get()", "c?.Get(1)", "c?.Get(1, x)", "c?.Next()?.Get() ?? d"} {
		p := NewPrattParser(tokenizer.New([]byte(src)))
		if expr := p.ParseExpression(PrecLowest); expr == nil || len(p.Errors()) > 0 {
			t.Errorf("%s: %v", src, p.Errors())
		}
	}
}
