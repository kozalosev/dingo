package tokenizer

// SkipType returns the index of the token after the Go type that starts at
// tokens[i], or -1 if there is no type there. Types can't be separated from what
// follows by looking for a delimiter, since they contain most of them:
// map[string]func(a, b int) (int, error).
func SkipType(tokens []Token, i int) int {
	if i < 0 || i >= len(tokens) {
		return -1
	}
	switch tokens[i].Kind {
	case STAR:
		return SkipType(tokens, i+1)

	case LPAREN:
		if i = SkipType(tokens, i+1); kindAt(tokens, i) == RPAREN {
			return i + 1
		}
		return -1

	case LBRACKET: // []T, [N]T, [...]T
		if i = SkipBalanced(tokens, i); i < 0 {
			return -1
		}
		return SkipType(tokens, i)

	case MAP:
		if kindAt(tokens, i+1) != LBRACKET {
			return -1
		}
		if i = SkipType(tokens, i+2); kindAt(tokens, i) != RBRACKET {
			return -1
		}
		return SkipType(tokens, i+1)

	case CHAN_ARROW: // <-chan T
		if kindAt(tokens, i+1) != CHAN {
			return -1
		}
		return SkipType(tokens, i+2)

	case CHAN:
		i++
		if kindAt(tokens, i) == CHAN_ARROW {
			i++
		}
		return SkipType(tokens, i)

	case FUNC:
		if kindAt(tokens, i+1) != LPAREN {
			return -1
		}
		if i = SkipBalanced(tokens, i+1); i < 0 {
			return -1
		}
		if kindAt(tokens, i) == LPAREN {
			return SkipBalanced(tokens, i)
		}
		if end := SkipType(tokens, i); end > 0 {
			return end
		}
		return i

	case STRUCT, INTERFACE:
		if kindAt(tokens, i+1) != LBRACE {
			return -1
		}
		return SkipBalanced(tokens, i+1)

	case IDENT:
		i++
		if kindAt(tokens, i) == DOT && kindAt(tokens, i+1) == IDENT {
			i += 2
		}
		if kindAt(tokens, i) != LBRACKET {
			return i
		}
		// Type arguments. x[0] and x[] aren't types.
		for next := i + 1; ; next++ {
			if next = SkipType(tokens, next); next < 0 {
				return i
			}
			switch kindAt(tokens, next) {
			case COMMA:
			case RBRACKET:
				return next + 1
			default:
				return i
			}
		}
	}
	return -1
}

// LambdaArrow returns the index of => in a TypeScript-style lambda that starts
// with the parenthesis at tokens[i]: (params) => or (params): T =>, where the
// colon is optional. Returns -1 if it isn't a lambda.
func LambdaArrow(tokens []Token, i int) int {
	if kindAt(tokens, i) != LPAREN {
		return -1
	}
	if i = SkipBalanced(tokens, i); i < 0 {
		return -1
	}
	if kindAt(tokens, i) == ARROW {
		return i
	}
	if kindAt(tokens, i) == COLON {
		i++
	}
	if i = SkipType(tokens, i); kindAt(tokens, i) == ARROW {
		return i
	}
	return -1
}

// LambdaPipe returns the index of the closing | of the parameters of a Rust-style
// lambda that starts at tokens[i]: |a, b: T|, where the colon is optional.
// Returns -1 if it isn't a lambda.
func LambdaPipe(tokens []Token, i int) int {
	if kindAt(tokens, i) != PIPE {
		return -1
	}
	if i > 0 && endsOperand(tokens[i-1].Kind) {
		return -1 // a | b | c
	}
	for i++; ; i++ {
		i = skipNewlines(tokens, i)
		if k := kindAt(tokens, i); k == PIPE {
			return i
		} else if k != IDENT && k != UNDERSCORE {
			return -1
		}
		i = skipNewlines(tokens, i+1)
		if k := kindAt(tokens, i); k != COMMA && k != PIPE {
			if k == COLON {
				i++
			}
			if i = SkipType(tokens, i); i < 0 {
				return -1
			}
			i = skipNewlines(tokens, i)
		}
		switch kindAt(tokens, i) {
		case PIPE:
			return i
		case COMMA:
		default:
			return -1
		}
	}
}

func skipNewlines(tokens []Token, i int) int {
	for kindAt(tokens, i) == NEWLINE {
		i++
	}
	return i
}

func kindAt(tokens []Token, i int) TokenKind {
	if i < 0 || i >= len(tokens) {
		return EOF
	}
	return tokens[i].Kind
}

// SkipBalanced returns the index after the bracket that closes tokens[i], or -1.
func SkipBalanced(tokens []Token, i int) int {
	depth := 0
	for ; i < len(tokens); i++ {
		switch tokens[i].Kind {
		case LPAREN, LBRACKET, LBRACE:
			depth++
		case RPAREN, RBRACKET, RBRACE:
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

// endsOperand reports whether an operand can end with a token of this kind.
func endsOperand(kind TokenKind) bool {
	switch kind {
	case IDENT, INT, FLOAT, STRING, CHAR, TRUE, FALSE, NIL, IOTA, RPAREN, RBRACKET:
		return true
	}
	return false
}
