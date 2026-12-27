package tokenizer

import "testing"

func TestSkipType(t *testing.T) {
	tests := map[string]string{
		"int rest":                             "int",
		"*P|":                                  "*P",
		"**pkg.P)":                             "**pkg.P",
		"[]int, b":                             "[]int",
		"[4]string)":                           "[4]string",
		"map[string][]int|":                    "map[string][]int",
		"map[string]func(a, b int) (n int) =>": "map[string]func(a, b int) (n int)",
		"func() =>":                            "func()",
		"func(int) error =>":                   "func(int) error",
		"Option[int]|":                         "Option[int]",
		"dgo.Result[*P, error] =>":             "dgo.Result[*P, error]",
		"<-chan int)":                          "<-chan int",
		"chan<- struct{}|":                     "chan<- struct{}",
		"interface{ Read(p []byte) (int, error) }|": "interface{ Read(p []byte) (int, error) }",
		"(func())|": "(func())",
		"x[0]":      "x",
		"+ 1":       "",
		"map{":      "",
	}
	for src, want := range tests {
		tokens, err := New([]byte(src)).Tokenize()
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if end := SkipType(tokens, 0); end > 0 {
			got = src[tokens[0].BytePos():tokens[end-1].ByteEnd()]
		}
		if got != want {
			t.Errorf("SkipType(%q) = %q, want %q", src, got, want)
		}
	}
}

func TestGoOperatorsAndNumbers(t *testing.T) {
	const src = "a % b ^ c << d >> e &^ f & 0x1F + 0b1_0 - 1e9 * 1.5e-3 / 0x1p-2 - 2i"
	want := []TokenKind{
		IDENT, PERCENT, IDENT, CARET, IDENT, SHL, IDENT, SHR, IDENT, AND_NOT, IDENT, AMPERSAND, INT,
		PLUS, INT, MINUS, FLOAT, STAR, FLOAT, SLASH, FLOAT, MINUS, FLOAT, EOF,
	}
	tokens, err := New([]byte(src)).Tokenize()
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens) != len(want) {
		t.Fatalf("got %d tokens, want %d: %v", len(tokens), len(want), tokens)
	}
	for i, tok := range tokens {
		if tok.Kind != want[i] {
			t.Errorf("token %d (%s): got %v, want %v", i, tok.Lit, tok.Kind, want[i])
		}
	}
}
