package parser

import (
	"testing"

	"github.com/MadAppGang/dingo/pkg/ast"
	"github.com/MadAppGang/dingo/pkg/tokenizer"
)

func TestMatchKeepsSourceText(t *testing.T) {
	block := "{\n\t\tx++\n\t\tx += y % 2 // odd\n\t\tprintln(\"a  b\", x<<1)\n\t}"
	src := "match k {\n\tFoo if x<<1 > y%3 => " + block + ",\n\tBar => { x-- },\n}"

	p := NewPrattParser(tokenizer.New([]byte(src)))
	match, ok := p.ParseExpression(PrecLowest).(*ast.MatchExpr)
	if !ok || len(p.Errors()) > 0 {
		t.Fatalf("match not parsed: %v", p.Errors())
	}
	if len(match.Arms) != 2 {
		t.Fatalf("got %d arms, want 2", len(match.Arms))
	}
	if got, want := match.Arms[0].Guard.String(), "x<<1 > y%3"; got != want {
		t.Errorf("guard = %q, want %q", got, want)
	}
	if got := match.Arms[0].Body.String(); got != block {
		t.Errorf("body = %q, want %q", got, block)
	}
	if got, want := match.Arms[1].Body.String(), "{ x-- }"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}
