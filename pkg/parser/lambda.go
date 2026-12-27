package parser

import (
	"github.com/MadAppGang/dingo/pkg/ast"
	"github.com/MadAppGang/dingo/pkg/tokenizer"
)

// parseLambda is the main entry point for lambda parsing
// Called from parsePrefix when we detect a lambda starting token
func (p *PrattParser) parseLambda() ast.Expr {
	// Detect style based on current token
	if p.curTokenIs(tokenizer.PIPE) {
		return p.parseRustLambda()
	}

	if p.curTokenIs(tokenizer.LPAREN) {
		// Need lookahead to distinguish (expr) from (params) =>
		// Save current position
		if p.isTypeScriptLambda() {
			return p.parseTSLambda()
		}
		// Not a lambda, must be grouped expression
		// Return nil to let parseGroupedExpression handle it
		return nil
	}

	// Single-parameter TypeScript lambda without parens: x => expr
	if p.curTokenIs(tokenizer.IDENT) && p.peekTokenIs(tokenizer.ARROW) {
		return p.parseTSSingleParamLambda()
	}

	return nil
}

// isTypeScriptLambda performs lookahead to detect TypeScript lambda
// Checks if current LPAREN starts a lambda: (params) => ... or (params): RetType => ...
func (p *PrattParser) isTypeScriptLambda() bool {
	tokens, i := p.lookahead()
	return tokenizer.LambdaArrow(tokens, i) > 0
}

// lookahead returns all tokens and the index of the current one.
func (p *PrattParser) lookahead() ([]tokenizer.Token, int) {
	// The tokenizer is always two tokens ahead (current and peek)
	return p.tokenizer.Tokens(), p.tokenizer.SavePos() - 2
}

// parseType consumes a Go type that starts at the current token and returns its
// source text. Reports an error and returns "" if there is no type.
func (p *PrattParser) parseType(after string) string {
	tokens, i := p.lookahead()
	end := tokenizer.SkipType(tokens, i)
	if end < 0 {
		p.errors = append(p.errors, ParseError{
			Pos:     p.curToken.Pos,
			Line:    p.curToken.Line,
			Column:  p.curToken.Column,
			Message: "expected type after '" + after + "'",
		})
		return ""
	}
	text := string(p.source()[tokens[i].BytePos():tokens[end-1].ByteEnd()])
	for ; i < end; i++ {
		p.nextToken()
	}
	return text
}

// parseRustLambda parses Rust-style lambda: |params| body or |params| -> RetType { body }
func (p *PrattParser) parseRustLambda() ast.Expr {
	lambdaPos := p.curToken.Pos

	// We should already be at the opening |
	if !p.curTokenIs(tokenizer.PIPE) {
		p.errors = append(p.errors, ParseError{
			Pos:     p.curToken.Pos,
			Line:    p.curToken.Line,
			Column:  p.curToken.Column,
			Message: "expected '|' to start lambda",
		})
		return nil
	}
	p.nextToken() // move past opening |

	// Parse parameters
	params := p.parseLambdaParams(tokenizer.PIPE)

	// Expect closing |
	if !p.curTokenIs(tokenizer.PIPE) {
		p.errors = append(p.errors, ParseError{
			Pos:     p.curToken.Pos,
			Line:    p.curToken.Line,
			Column:  p.curToken.Column,
			Message: "expected '|' after lambda parameters",
		})
		return nil
	}

	p.nextToken() // consume closing |

	// Check for optional return type: -> Type
	var returnType string
	if p.curTokenIs(tokenizer.THIN_ARROW) {
		p.nextToken() // consume ->
		if returnType = p.parseType("->"); returnType == "" {
			return nil
		}
	}

	// Parse body
	body, isBlock := p.parseLambdaBody()

	lambdaExpr := &ast.LambdaExpr{
		LambdaPos:  lambdaPos,
		Style:      ast.RustStyle,
		Params:     params,
		ReturnType: returnType,
		Body:       body,
		IsBlock:    isBlock,
	}

	// Collect LambdaExpr for lint analyzers
	p.collectDingoNode(lambdaExpr)

	return lambdaExpr
}

// parseTSLambda parses TypeScript-style lambda: (params) => body or (params): RetType => body
func (p *PrattParser) parseTSLambda() ast.Expr {
	lambdaPos := p.curToken.Pos

	// Expect LPAREN
	if !p.curTokenIs(tokenizer.LPAREN) {
		return nil
	}
	p.nextToken() // consume LPAREN

	// Parse parameters
	params := p.parseLambdaParams(tokenizer.RPAREN)

	// Expect closing RPAREN
	if !p.curTokenIs(tokenizer.RPAREN) {
		p.errors = append(p.errors, ParseError{
			Pos:     p.curToken.Pos,
			Line:    p.curToken.Line,
			Column:  p.curToken.Column,
			Message: "expected ')' after lambda parameters",
		})
		return nil
	}

	p.nextToken() // consume RPAREN

	// Check for optional return type: : Type or just Type (after TransformSource)
	var returnType string
	if p.curTokenIs(tokenizer.COLON) {
		// Dingo-style: ): Type =>
		p.nextToken() // consume :
		if returnType = p.parseType(":"); returnType == "" {
			return nil
		}
	} else if !p.curTokenIs(tokenizer.ARROW) {
		// Go-style (after TransformSource): ) Type =>
		// The colon was already transformed away by TransformSource
		if returnType = p.parseType(")"); returnType == "" {
			return nil
		}
	}

	// Expect =>
	if !p.curTokenIs(tokenizer.ARROW) {
		p.errors = append(p.errors, ParseError{
			Pos:     p.curToken.Pos,
			Line:    p.curToken.Line,
			Column:  p.curToken.Column,
			Message: "expected '=>' after lambda parameters",
		})
		return nil
	}

	p.nextToken() // consume =>

	// Parse body
	body, isBlock := p.parseLambdaBody()

	lambdaExpr := &ast.LambdaExpr{
		LambdaPos:  lambdaPos,
		Style:      ast.TypeScriptStyle,
		Params:     params,
		ReturnType: returnType,
		Body:       body,
		IsBlock:    isBlock,
	}

	// Collect LambdaExpr for lint analyzers
	p.collectDingoNode(lambdaExpr)

	return lambdaExpr
}

// parseTSSingleParamLambda parses TypeScript single-param lambda without parens: x => expr
func (p *PrattParser) parseTSSingleParamLambda() ast.Expr {
	lambdaPos := p.curToken.Pos

	// Current token is IDENT (param name)
	paramName := p.curToken.Lit
	params := []ast.LambdaParam{
		{Name: paramName, Type: ""}, // No type annotation for single-param form
	}

	p.nextToken() // consume IDENT

	// Expect =>
	if !p.curTokenIs(tokenizer.ARROW) {
		p.errors = append(p.errors, ParseError{
			Pos:     p.curToken.Pos,
			Line:    p.curToken.Line,
			Column:  p.curToken.Column,
			Message: "expected '=>' after parameter",
		})
		return nil
	}

	p.nextToken() // consume =>

	// Parse body
	body, isBlock := p.parseLambdaBody()

	lambdaExpr := &ast.LambdaExpr{
		LambdaPos:  lambdaPos,
		Style:      ast.TypeScriptStyle,
		Params:     params,
		ReturnType: "",
		Body:       body,
		IsBlock:    isBlock,
	}

	// Collect LambdaExpr for lint analyzers
	p.collectDingoNode(lambdaExpr)

	return lambdaExpr
}

// parseLambdaParams parses lambda parameters until endToken
// endToken is PIPE for Rust style, RPAREN for TypeScript style
func (p *PrattParser) parseLambdaParams(endToken tokenizer.TokenKind) []ast.LambdaParam {
	var params []ast.LambdaParam

	// Handle empty param list
	if p.curTokenIs(endToken) {
		return params
	}

	// Parse first parameter
	p.skipNewlines()
	param := p.parseLambdaParam()
	if param != nil {
		params = append(params, *param)
	}

	// Parse remaining parameters
	for p.curTokenIs(tokenizer.COMMA) {
		p.nextToken() // consume COMMA
		p.skipNewlines()

		param := p.parseLambdaParam()
		if param != nil {
			params = append(params, *param)
		}
	}

	return params
}

// parseLambdaParam parses a single lambda parameter with optional type annotation
// Supports:
//   - x              (no type)
//   - x: Type        (Dingo-style with colon)
//   - x Type         (Go-style without colon, after TransformSource)
func (p *PrattParser) parseLambdaParam() *ast.LambdaParam {
	name := p.curToken.Lit
	if p.curTokenIs(tokenizer.UNDERSCORE) {
		name = "_"
	} else if !p.curTokenIs(tokenizer.IDENT) {
		p.errors = append(p.errors, ParseError{
			Pos:     p.curToken.Pos,
			Line:    p.curToken.Line,
			Column:  p.curToken.Column,
			Message: "expected parameter name",
		})
		return nil
	}
	p.nextToken() // consume param name
	p.skipNewlines()

	paramType := ""
	if p.curTokenIs(tokenizer.COLON) {
		p.nextToken() // consume COLON
		if paramType = p.parseType(":"); paramType == "" {
			return nil
		}
	} else if !p.curTokenIs(tokenizer.COMMA) && !p.curTokenIs(tokenizer.PIPE) && !p.curTokenIs(tokenizer.RPAREN) {
		if paramType = p.parseType(name); paramType == "" {
			return nil
		}
	}
	p.skipNewlines()

	return &ast.LambdaParam{
		Name: name,
		Type: paramType,
	}
}

func (p *PrattParser) skipNewlines() {
	for p.curTokenIs(tokenizer.NEWLINE) {
		p.nextToken()
	}
}

// parseLambdaBody parses lambda body (expression or block)
// Returns: (body string, isBlock bool)
func (p *PrattParser) parseLambdaBody() (string, bool) {
	// Check if body is a block { ... }
	if p.curTokenIs(tokenizer.LBRACE) {
		return p.parseLambdaBlock()
	}

	// Expression body - collect tokens until natural boundary
	return p.parseLambdaExpression()
}

// parseLambdaBlock parses a block body { statements }
// Returns the raw block text (preserving whitespace) and true (isBlock)
func (p *PrattParser) parseLambdaBlock() (string, bool) {
	// Record the starting byte position (at the opening brace)
	startPos := p.curToken.BytePos()
	braceDepth := 0
	var endPos int

	// Scan tokens until matching closing brace
	for {
		if p.curTokenIs(tokenizer.EOF) {
			p.errors = append(p.errors, ParseError{
				Pos:     p.curToken.Pos,
				Line:    p.curToken.Line,
				Column:  p.curToken.Column,
				Message: "unexpected EOF in lambda block",
			})
			break
		}

		if p.curTokenIs(tokenizer.LBRACE) {
			braceDepth++
		} else if p.curTokenIs(tokenizer.RBRACE) {
			braceDepth--
			if braceDepth == 0 {
				endPos = p.curToken.ByteEnd()
				p.nextToken() // consume closing brace
				break
			}
		}

		p.nextToken()
	}

	// Extract original source bytes (preserves whitespace/newlines)
	src := p.source()
	if endPos > startPos && endPos <= len(src) {
		return string(src[startPos:endPos]), true
	}
	return "{}", true
}

// parseLambdaExpression parses an expression body
// Returns the raw expression text and false (not a block)
func (p *PrattParser) parseLambdaExpression() (string, bool) {
	// The body is cut from the source: joining tokens would lose the operators
	// that only Go has, such as << and %.
	start := p.curToken.BytePos()
	end := start

	// Collect tokens until natural expression boundary
	// Stop at: comma (unless in nested parens/brackets), RPAREN (if not in call), RBRACE, semicolon, newline
	parenDepth := 0
	bracketDepth := 0
	braceDepth := 0

	for {
		if p.curTokenIs(tokenizer.EOF) || p.curTokenIs(tokenizer.SEMICOLON) {
			break
		}

		// Track nesting depth
		if p.curTokenIs(tokenizer.LPAREN) {
			parenDepth++
		} else if p.curTokenIs(tokenizer.RPAREN) {
			if parenDepth == 0 {
				// Unmatched closing paren - end of lambda expression
				break
			}
			parenDepth--
		} else if p.curTokenIs(tokenizer.LBRACKET) {
			bracketDepth++
		} else if p.curTokenIs(tokenizer.RBRACKET) {
			if bracketDepth == 0 {
				break
			}
			bracketDepth--
		} else if p.curTokenIs(tokenizer.LBRACE) {
			braceDepth++
		} else if p.curTokenIs(tokenizer.RBRACE) {
			if braceDepth == 0 {
				// Unmatched closing brace - end of lambda
				break
			}
			braceDepth--
		} else if p.curTokenIs(tokenizer.COMMA) {
			// Comma only terminates if we're not in nested parens/brackets
			if parenDepth == 0 && bracketDepth == 0 && braceDepth == 0 {
				break
			}
		}

		if !p.curTokenIs(tokenizer.COMMENT) && !p.curTokenIs(tokenizer.NEWLINE) {
			end = p.curToken.ByteEnd()
		}
		p.nextToken()
	}

	return string(p.source()[start:end]), false
}
