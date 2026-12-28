package parser

import (
	"fmt"
	"strings"

	"github.com/MadAppGang/dingo/pkg/ast"
	"github.com/MadAppGang/dingo/pkg/tokenizer"
)

// parseMatchExpr parses a complete match expression
// Grammar: 'match' scrutinee '{' arm* '}'
// Called when MATCH token is detected in prefix position
func (p *PrattParser) parseMatchExpr() ast.Expr {
	matchPos := p.curToken.Pos

	// Move to scrutinee
	p.nextToken()

	// Check for missing scrutinee (match directly followed by '{')
	if p.curTokenIs(tokenizer.LBRACE) {
		p.errors = append(p.errors, ParseError{
			Pos:     p.curToken.Pos,
			Line:    p.curToken.Line,
			Column:  p.curToken.Column,
			Message: "match expression requires a subject before '{'\n\n  Example: match value { pattern => result }",
		})
		return nil
	}

	// Parse scrutinee expression (everything until '{')
	scrutinee := p.parseScrutinee()
	if scrutinee == nil {
		return nil
	}

	// Expect opening brace
	if !p.expectPeek(tokenizer.LBRACE) {
		return nil
	}
	openBrace := p.curToken.Pos

	// Parse match arms
	arms, comments := p.parseMatchArms()

	// Expect closing brace
	if !p.expectPeek(tokenizer.RBRACE) {
		return nil
	}
	closeBrace := p.curToken.Pos

	matchExpr := &ast.MatchExpr{
		Match:      matchPos,
		Scrutinee:  scrutinee,
		OpenBrace:  openBrace,
		Arms:       arms,
		CloseBrace: closeBrace,
		IsExpr:     false, // Will be determined during transformation
		MatchID:    0,     // Will be assigned during transformation
		Comments:   comments,
	}

	// Collect in DingoNodes for lint analyzers
	p.collectDingoNode(matchExpr)

	return matchExpr
}

// parseScrutinee parses the expression being matched
// Parses until we hit opening brace '{'
func (p *PrattParser) parseScrutinee() ast.Expr {
	// Parse as a normal expression with lowest precedence
	// The expression parsing will stop before the '{'
	expr := p.ParseExpression(PrecLowest)

	// Skip any newlines between scrutinee and '{'
	for p.peekTokenIs(tokenizer.NEWLINE) {
		p.nextToken()
	}

	return expr
}

// parseMatchArms parses all match arms until closing brace
func (p *PrattParser) parseMatchArms() ([]*ast.MatchArm, []*ast.Comment) {
	var arms []*ast.MatchArm
	var comments []*ast.Comment

	for {
		// Skip newlines between arms
		for p.peekTokenIs(tokenizer.NEWLINE) {
			p.nextToken()
		}

		// Check for closing brace or EOF (EOF means unclosed match, handled by caller)
		if p.peekTokenIs(tokenizer.RBRACE) || p.peekTokenIs(tokenizer.EOF) {
			break
		}

		// Move to next token
		p.nextToken()

		// Check for standalone comment
		if p.curTokenIs(tokenizer.COMMENT) {
			comments = append(comments, &ast.Comment{
				Pos:  p.curToken.Pos,
				Text: p.curToken.Lit,
				Kind: ast.LineComment,
			})
			continue
		}

		// Parse match arm
		arms = append(arms, p.parseMatchArm()...)
	}

	return arms, comments
}

// parseMatchArm parses a single match arm
// Grammar: pattern ('|' pattern)* ('if' | 'where' guard)? '=>' body ','?
//
// Alternatives are returned as separate arms that share the guard and the body,
// so the rest of the compiler sees one pattern per arm.
func (p *PrattParser) parseMatchArm() []*ast.MatchArm {
	patternPos := p.curToken.Pos

	pattern := p.parsePattern()
	if pattern == nil {
		return nil
	}

	arm := &ast.MatchArm{
		Pattern:    pattern,
		PatternPos: patternPos,
	}

	alternatives, ok := p.parsePatternAlternatives()
	if !ok {
		return nil
	}

	// Optional guard: 'if' or 'where' expr
	if p.peekTokenIs(tokenizer.IF) || p.peekTokenIs(tokenizer.WHERE) {
		p.nextToken()
		arm.GuardPos = p.curToken.Pos
		p.nextToken() // Move to guard expression start

		guard := p.parseGuard()
		if guard != nil {
			arm.Guard = guard
		}
		// parseGuard leaves us AT the ARROW token, so we're ready for the check below
	}

	// Expect '=>' arrow
	if arm.Guard != nil {
		// parseGuard leaves us AT the ARROW
		if !p.curTokenIs(tokenizer.ARROW) {
			p.errors = append(p.errors, ParseError{
				Pos:     p.curToken.Pos,
				Line:    p.curToken.Line,
				Column:  p.curToken.Column,
				Message: fmt.Sprintf("match arm missing '=>' after guard"),
			})
			return nil
		}
		arm.Arrow = p.curToken.Pos
	} else {
		// No guard, check peek token for ARROW
		if !p.expectPeek(tokenizer.ARROW) {
			p.errors = append(p.errors, ParseError{
				Pos:     p.curToken.Pos,
				Line:    p.curToken.Line,
				Column:  p.curToken.Column,
				Message: fmt.Sprintf("match arm missing '=>' after pattern"),
			})
			return nil
		}
		arm.Arrow = p.curToken.Pos
	}

	// Skip any newlines between arrow and body
	for p.peekTokenIs(tokenizer.NEWLINE) {
		p.nextToken()
	}

	// Move to body
	p.nextToken()

	// Parse body (expression or block)
	body, isBlock := p.parseMatchBody(pattern)
	if body == nil {
		// Body parsing failed (e.g., assignment statement without braces)
		// synchronize already called in parseMatchBody, skip this arm
		return nil
	}
	arm.Body = body
	arm.IsBlock = isBlock

	// Optional comma after body
	if p.peekTokenIs(tokenizer.COMMA) {
		p.nextToken()
		arm.Comma = p.curToken.Pos
	}

	// Check for trailing comment (after comma)
	if p.peekTokenIs(tokenizer.COMMENT) {
		p.nextToken()
		arm.Comment = &ast.Comment{
			Pos:  p.curToken.Pos,
			Text: p.curToken.Lit,
			Kind: ast.LineComment,
		}
	}

	arms := []*ast.MatchArm{arm}
	for _, alternative := range alternatives {
		clone := *arm
		clone.Pattern = alternative
		clone.PatternPos = alternative.Pos()
		clone.Comment = nil
		arms = append(arms, &clone)
	}
	return arms
}

// parsePatternAlternatives parses the ('|' pattern)* tail of an arm's pattern.
// The '|' may also start the next line. Returns false after a syntax error.
func (p *PrattParser) parsePatternAlternatives() ([]ast.Pattern, bool) {
	var alternatives []ast.Pattern
	for {
		state := p.saveState()
		for p.peekTokenIs(tokenizer.NEWLINE) {
			p.nextToken()
		}
		if !p.peekTokenIs(tokenizer.PIPE) {
			p.restoreState(state)
			return alternatives, true
		}
		p.nextToken()
		for p.peekTokenIs(tokenizer.NEWLINE) {
			p.nextToken()
		}
		p.nextToken()

		alternative := p.parsePattern()
		if alternative == nil {
			return nil, false
		}
		alternatives = append(alternatives, alternative)
	}
}

// parsePattern parses a pattern (recursive for nested patterns)
// Grammar:
//
//	pattern := '_' | literal | constant | identifier | constructor | tuple
//	constant := IDENT '.' IDENT
//	constructor := IDENT '(' pattern (',' pattern)* ')'
//	tuple := '(' pattern (',' pattern)* ')'
func (p *PrattParser) parsePattern() ast.Pattern {
	tok := p.curToken

	switch tok.Kind {
	case tokenizer.UNDERSCORE:
		return &ast.WildcardPattern{Pos_: tok.Pos}

	case tokenizer.INT, tokenizer.FLOAT, tokenizer.STRING:
		return &ast.LiteralPattern{
			ValuePos: tok.Pos,
			Value:    tok.Lit,
			Kind:     literalKindFromToken(tok.Kind),
		}

	case tokenizer.CHAR:
		return &ast.LiteralPattern{
			ValuePos: tok.Pos,
			Value:    tok.Lit,
			Kind:     ast.CharLiteral,
		}

	case tokenizer.MINUS:
		// Negative number: -1
		if !p.peekTokenIs(tokenizer.INT) && !p.peekTokenIs(tokenizer.FLOAT) {
			p.expectPeek(tokenizer.INT) // report the error
			return nil
		}
		p.nextToken()
		return &ast.LiteralPattern{
			ValuePos: tok.Pos,
			Value:    "-" + p.curToken.Lit,
			Kind:     literalKindFromToken(p.curToken.Kind),
		}

	case tokenizer.TRUE:
		return &ast.LiteralPattern{
			ValuePos: tok.Pos,
			Value:    "true",
			Kind:     ast.BoolLiteral,
		}

	case tokenizer.FALSE:
		return &ast.LiteralPattern{
			ValuePos: tok.Pos,
			Value:    "false",
			Kind:     ast.BoolLiteral,
		}

	case tokenizer.IDENT:
		// Could be: variable, constructor (with parens/braces), or enum variant
		ident := tok

		// Constant of another package: http.StatusOK
		if p.peekTokenIs(tokenizer.DOT) {
			p.nextToken()
			if !p.expectPeek(tokenizer.IDENT) {
				return nil
			}
			return &ast.LiteralPattern{
				ValuePos: ident.Pos,
				Value:    ident.Lit + "." + p.curToken.Lit,
				Kind:     ast.ConstLiteral,
			}
		}

		// Check for constructor pattern: Ident(...) or Ident{...}
		if p.peekTokenIs(tokenizer.LPAREN) {
			return p.parseConstructorPattern(ident)
		}
		if p.peekTokenIs(tokenizer.LBRACE) {
			return p.parseStructPattern(ident)
		}

		// Check for known constructors without params
		if isNullaryConstructor(ident.Lit) {
			// Validate PascalCase naming (no underscores)
			if err := validatePascalCasePattern(ident.Lit); err != nil {
				p.errors = append(p.errors, ParseError{
					Pos:     ident.Pos,
					Line:    ident.Line,
					Column:  ident.Column,
					Message: err.Error(),
				})
				// Continue parsing but mark as error
			}

			return &ast.ConstructorPattern{
				NamePos: ident.Pos,
				Name:    ident.Lit,
				Params:  nil,
			}
		}

		// Variable binding pattern
		return &ast.VariablePattern{
			NamePos: ident.Pos,
			Name:    ident.Lit,
		}

	case tokenizer.LPAREN:
		return p.parseTuplePattern()

	default:
		p.errors = append(p.errors, ParseError{
			Pos:     tok.Pos,
			Line:    tok.Line,
			Column:  tok.Column,
			Message: fmt.Sprintf("unexpected token %s in pattern", tok.Kind),
		})
		return nil
	}
}

// parseConstructorPattern parses Ok(x), Err(e), Some(v), etc.
// Also handles nested: Ok(Some(x))
func (p *PrattParser) parseConstructorPattern(nameTok tokenizer.Token) ast.Pattern {
	// Validate PascalCase naming (no underscores)
	if err := validatePascalCasePattern(nameTok.Lit); err != nil {
		p.errors = append(p.errors, ParseError{
			Pos:     nameTok.Pos,
			Line:    nameTok.Line,
			Column:  nameTok.Column,
			Message: err.Error(),
		})
		// Continue parsing but mark as error
	}

	// Expect and consume '('
	if !p.expectPeek(tokenizer.LPAREN) {
		return nil
	}
	lparen := p.curToken.Pos

	var params []ast.Pattern

	// Parse parameters
	for !p.peekTokenIs(tokenizer.RPAREN) && !p.peekTokenIs(tokenizer.EOF) {
		// Skip newlines inside constructor
		for p.peekTokenIs(tokenizer.NEWLINE) {
			p.nextToken()
		}

		if p.peekTokenIs(tokenizer.RPAREN) {
			break
		}

		// Move to next pattern
		p.nextToken()

		// Parse nested pattern (RECURSIVE)
		param := p.parsePattern()
		if param != nil {
			params = append(params, param)
		}

		// Skip newlines after pattern
		for p.peekTokenIs(tokenizer.NEWLINE) {
			p.nextToken()
		}

		// Check for comma
		if !p.peekTokenIs(tokenizer.COMMA) {
			break
		}
		p.nextToken() // consume comma
	}

	// Expect closing ')'
	if !p.expectPeek(tokenizer.RPAREN) {
		return nil
	}
	rparen := p.curToken.Pos

	return &ast.ConstructorPattern{
		NamePos: nameTok.Pos,
		Name:    nameTok.Lit,
		LParen:  lparen,
		Params:  params,
		RParen:  rparen,
	}
}

// parseStructPattern parses struct-like patterns: ColorRGB{r, g, b}
func (p *PrattParser) parseStructPattern(nameTok tokenizer.Token) ast.Pattern {
	// Validate PascalCase naming (no underscores)
	if err := validatePascalCasePattern(nameTok.Lit); err != nil {
		p.errors = append(p.errors, ParseError{
			Pos:     nameTok.Pos,
			Line:    nameTok.Line,
			Column:  nameTok.Column,
			Message: err.Error(),
		})
		// Continue parsing but mark as error
	}

	// Expect and consume '{'
	if !p.expectPeek(tokenizer.LBRACE) {
		return nil
	}
	lbrace := p.curToken.Pos

	var params []ast.Pattern

	// Parse parameters
	for !p.peekTokenIs(tokenizer.RBRACE) && !p.peekTokenIs(tokenizer.EOF) {
		// Skip newlines inside struct
		for p.peekTokenIs(tokenizer.NEWLINE) {
			p.nextToken()
		}

		if p.peekTokenIs(tokenizer.RBRACE) {
			break
		}

		// Move to next pattern
		p.nextToken()

		// Parse nested pattern (RECURSIVE)
		param := p.parsePattern()
		if param != nil {
			params = append(params, param)
		}

		// Skip newlines after pattern
		for p.peekTokenIs(tokenizer.NEWLINE) {
			p.nextToken()
		}

		// Check for comma
		if !p.peekTokenIs(tokenizer.COMMA) {
			break
		}
		p.nextToken() // consume comma
	}

	// Expect closing '}'
	if !p.expectPeek(tokenizer.RBRACE) {
		return nil
	}
	rbrace := p.curToken.Pos

	// Reuse ConstructorPattern for struct patterns
	return &ast.ConstructorPattern{
		NamePos: nameTok.Pos,
		Name:    nameTok.Lit,
		LParen:  lbrace, // Using LParen/RParen fields for brace positions
		Params:  params,
		RParen:  rbrace,
	}
}

// parseTuplePattern parses (a, b) or (Ok(x), Err(e))
func (p *PrattParser) parseTuplePattern() ast.Pattern {
	lparen := p.curToken.Pos

	var elements []ast.Pattern

	// Parse elements
	for !p.peekTokenIs(tokenizer.RPAREN) && !p.peekTokenIs(tokenizer.EOF) {
		// Skip newlines inside tuple
		for p.peekTokenIs(tokenizer.NEWLINE) {
			p.nextToken()
		}

		if p.peekTokenIs(tokenizer.RPAREN) {
			break
		}

		// Move to next pattern
		p.nextToken()

		// Parse nested pattern (RECURSIVE)
		elem := p.parsePattern()
		if elem != nil {
			elements = append(elements, elem)
		}

		// Skip newlines after pattern
		for p.peekTokenIs(tokenizer.NEWLINE) {
			p.nextToken()
		}

		// Check for comma
		if !p.peekTokenIs(tokenizer.COMMA) {
			break
		}
		p.nextToken() // consume comma
	}

	// Expect closing ')'
	if !p.expectPeek(tokenizer.RPAREN) {
		return nil
	}
	rparen := p.curToken.Pos

	return &ast.TuplePattern{
		LParen:   lparen,
		Elements: elements,
		RParen:   rparen,
	}
}

// parseGuard parses guard expression after 'if'/'where'
// Collects tokens until '=>' arrow
func (p *PrattParser) parseGuard() ast.Expr {
	// For now, collect raw tokens until we hit '=>'
	// A full implementation would parse this as a proper expression
	startPos := p.curToken.Pos
	startByte := p.curToken.BytePos()

	depth := 0
	for !p.curTokenIs(tokenizer.EOF) {
		// Check for arrow at depth 0
		if p.curTokenIs(tokenizer.ARROW) && depth == 0 {
			break
		}

		// Track depth for nested expressions
		if p.curTokenIs(tokenizer.LPAREN) || p.curTokenIs(tokenizer.LBRACE) {
			depth++
		} else if p.curTokenIs(tokenizer.RPAREN) || p.curTokenIs(tokenizer.RBRACE) {
			depth--
		}

		p.nextToken()
	}

	// Move back one token since we've consumed one too many
	// (we're now at the ARROW token which should be consumed by parseMatchArm)
	// Note: This is a limitation of the current approach
	// A better solution would be to look ahead without consuming

	return &ast.RawExpr{
		StartPos: startPos,
		EndPos:   p.curToken.Pos,
		Text:     strings.TrimSpace(p.sourceBetween(startByte, p.curToken.BytePos())),
	}
}

// parseMatchBody parses arm body (expression or block)
// pattern is used for better error messages when assignment statements are detected
func (p *PrattParser) parseMatchBody(pattern ast.Pattern) (ast.Expr, bool) {
	// Check for block body
	if p.curTokenIs(tokenizer.LBRACE) {
		return p.parseBlockBody()
	}

	// Check for return statement as body
	// This allows: Ok(_) => return Ok[T, E](value)
	if p.curTokenIs(tokenizer.RETURN) {
		returnPos := p.curToken.Pos

		// Check if there's an expression after return
		// Return can be bare (just `return`) or with value (`return expr`)
		if p.peekTokenIs(tokenizer.COMMA) || p.peekTokenIs(tokenizer.RBRACE) || p.peekTokenIs(tokenizer.NEWLINE) {
			// Bare return
			return &ast.ReturnExpr{
				Return: returnPos,
				Value:  nil,
			}, false
		}

		// Move to return value expression
		p.nextToken()

		// Parse the return value expression
		expr := p.ParseExpression(PrecLowest)

		return &ast.ReturnExpr{
			Return: returnPos,
			Value:  expr,
		}, false
	}

	// Expression body - parse as normal expression
	// Will stop at comma, closing brace, or newline (depending on context)
	expr := p.ParseExpression(PrecLowest)

	// Check if user tried to write an assignment statement
	// This happens when the expression parser returned an identifier
	// and we see an assignment operator next
	if p.peekTokenIs(tokenizer.ASSIGN) || p.peekTokenIs(tokenizer.DEFINE) {
		// User tried: val => opts = append(...)
		// Should be:  val => { opts = append(...) }

		opToken := p.peekToken
		patternStr := patternToString(pattern)
		varName := exprToPatternString(expr)

		// Build a clear, actionable error message with change/to format
		hint := fmt.Sprintf(
			"assignment statements need braces in match arms\n      Change: %s => %s = ...\n      To:     %s => { %s = ... }",
			patternStr, varName, patternStr, varName,
		)
		p.errors = append(p.errors, ParseError{
			Pos:     expr.Pos(),
			EndPos:  opToken.End,
			Line:    opToken.Line,
			Column:  opToken.Column,
			Code:    ErrMatchArmStatement,
			Message: "match arm body must be an expression, found assignment statement",
			Hint:    hint,
			Context: "in match expression body",
		})

		// Synchronize to next arm or closing brace
		// Must track paren/bracket depth to avoid stopping at commas inside function calls
		depth := 0
		for !p.peekTokenIs(tokenizer.EOF) {
			switch p.peekToken.Kind {
			case tokenizer.LPAREN, tokenizer.LBRACKET:
				depth++
			case tokenizer.RPAREN, tokenizer.RBRACKET:
				depth--
			case tokenizer.COMMA:
				if depth == 0 {
					// Found arm-ending comma (not inside parens)
					p.nextToken() // consume the comma
					return nil, false
				}
			case tokenizer.RBRACE:
				if depth == 0 {
					// Found match closing brace
					return nil, false
				}
			}
			p.nextToken()
		}
		return nil, false
	}

	return expr, false
}

// parseBlockBody parses { ... } body
func (p *PrattParser) parseBlockBody() (ast.Expr, bool) {
	// For now, we'll create a RawExpr that captures the entire block
	// A full implementation would parse the block's statements
	startPos := p.curToken.Pos
	startByte := p.curToken.ByteEnd()

	depth := 1
	p.nextToken() // consume '{'

	// Skip tokens until we find matching '}'
	for depth > 0 && !p.curTokenIs(tokenizer.EOF) {
		if p.curTokenIs(tokenizer.LBRACE) {
			depth++
		} else if p.curTokenIs(tokenizer.RBRACE) {
			depth--
			if depth == 0 {
				break
			}
		}

		p.nextToken()
	}

	endPos := p.curToken.Pos

	return &ast.RawExpr{
		StartPos: startPos,
		EndPos:   endPos,
		Text:     "{" + p.sourceBetween(startByte, p.curToken.BytePos()) + "}",
	}, true
}

// sourceBetween returns the original source text of a byte range. Statements
// must be copied from the source: the tokenizer splits operators it doesn't
// know (++, +=, %, <<), so joining the tokens back would change the code.
func (p *PrattParser) sourceBetween(start, end int) string {
	src := p.source()
	if start < 0 || start > end || end > len(src) {
		return ""
	}
	return string(src[start:end])
}

// Helper functions

func isNullaryConstructor(name string) bool {
	// Heuristic: Capitalized identifiers are constructors (Go naming convention)
	// - Lowercase: variable binding (e.g., x, value, err)
	// - Uppercase: constructor/variant (e.g., None, Pending, Active)
	// - Underscore: wildcard (handled separately)

	if len(name) == 0 {
		return false
	}

	// Check if first character is uppercase (A-Z)
	firstChar := name[0]
	return firstChar >= 'A' && firstChar <= 'Z'
}

func literalKindFromToken(kind tokenizer.TokenKind) ast.LiteralKind {
	switch kind {
	case tokenizer.INT:
		return ast.IntLiteral
	case tokenizer.FLOAT:
		return ast.FloatLiteral
	case tokenizer.STRING:
		return ast.StringLiteral
	default:
		return ast.IntLiteral
	}
}

// validatePascalCasePattern checks if a pattern name follows PascalCase convention
// Rejects patterns with underscores (e.g., Shape_Point) and provides helpful error
func validatePascalCasePattern(name string) error {
	// Check for underscores - deprecated syntax
	if containsUnderscore(name) {
		// Suggest PascalCase alternative
		suggested := toPascalCase(name)
		return fmt.Errorf("deprecated: pattern names must be PascalCase without underscores (use '%s' instead of '%s')", suggested, name)
	}

	// Pattern names should start with uppercase (constructor/variant)
	if len(name) > 0 {
		firstChar := rune(name[0])
		if firstChar < 'A' || firstChar > 'Z' {
			return fmt.Errorf("pattern names must be PascalCase (start with uppercase letter)")
		}
	}

	return nil
}

// containsUnderscore checks if a string contains underscore characters
func containsUnderscore(s string) bool {
	for _, ch := range s {
		if ch == '_' {
			return true
		}
	}
	return false
}

// toPascalCase converts snake_case to PascalCase for error messages
// Example: Shape_Point -> ShapePoint
func toPascalCase(s string) string {
	if !containsUnderscore(s) {
		return s
	}

	var result []rune
	capitalizeNext := true

	for _, ch := range s {
		if ch == '_' {
			capitalizeNext = true
			continue
		}

		if capitalizeNext && ch >= 'a' && ch <= 'z' {
			result = append(result, ch-'a'+'A')
			capitalizeNext = false
		} else {
			result = append(result, ch)
			capitalizeNext = false
		}
	}

	return string(result)
}

// patternToString converts a pattern to a string for error messages
// Used to show the pattern in "pattern => { ... }" suggestions
func patternToString(p ast.Pattern) string {
	if p == nil {
		return "_"
	}
	return p.String()
}

// exprToPatternString converts an expression back to a string for error messages
// Used to show the identifier in "{ ident = ... }" suggestions
func exprToPatternString(expr ast.Expr) string {
	if expr == nil {
		return "_"
	}

	switch e := expr.(type) {
	case *ast.DingoIdent:
		return e.Name
	case *ast.RawExpr:
		return e.Text
	default:
		if stringer, ok := expr.(interface{ String() string }); ok {
			return stringer.String()
		}
		return "_"
	}
}

