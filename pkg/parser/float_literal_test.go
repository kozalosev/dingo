package parser

import (
	"testing"

	"github.com/MadAppGang/dingo/pkg/ast"
	"github.com/MadAppGang/dingo/pkg/tokenizer"
)

func TestFloatLiterals(t *testing.T) {
	for _, src := range []string{"1.5", "0.0", "x + 1.5", "f(0.5, x)", "ok ? 1.5 : 2.5"} {
		p := NewPrattParser(tokenizer.New([]byte(src)))
		expr := p.ParseExpression(PrecLowest)
		if len(p.Errors()) > 0 {
			t.Errorf("%s: %v", src, p.Errors())
		} else if expr == nil || expr.String() == "" {
			t.Errorf("%s: no expression parsed", src)
		}
	}

	p := NewPrattParser(tokenizer.New([]byte("match k { Foo => 0.0, Bar => 1.5, }")))
	match, ok := p.ParseExpression(PrecLowest).(*ast.MatchExpr)
	if !ok || len(p.Errors()) > 0 {
		t.Fatalf("match not parsed: %v", p.Errors())
	}
	if len(match.Arms) != 2 || match.Arms[0].Body.String() != "0.0" || match.Arms[1].Body.String() != "1.5" {
		t.Errorf("unexpected arms: %s", match)
	}
}
