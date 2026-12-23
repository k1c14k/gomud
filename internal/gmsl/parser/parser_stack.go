package parser

import (
	"fmt"
	"goMud/internal/gmsl/lexer"
	"strconv"
)

const maxParseDepth = 256

// Parser translates a stream of lexical tokens into a GMSL AST using recursive descent and Pratt expression parsing.
type Parser struct {
	l     *lexer.Lexer
	depth int
}

func (p *Parser) enterDepth(tok *lexer.Token) error {
	p.depth++
	if p.depth > maxParseDepth {
		return newParseError(tok, fmt.Sprintf("maximum nesting depth (%d) exceeded", maxParseDepth))
	}
	return nil
}

func (p *Parser) leaveDepth() {
	if p.depth > 0 {
		p.depth--
	}
}

// NewParser creates a new Parser reading from the provided Lexer.
func NewParser(l *lexer.Lexer) *Parser {
	return &Parser{l: l}
}

func (p *Parser) peek() *lexer.Token {
	return p.l.Peek()
}

func (p *Parser) peek2() *lexer.Token {
	toks := p.l.PeekSome(2)
	if len(toks) < 2 {
		return &lexer.Token{Typ: lexer.EofToken}
	}
	return toks[1]
}

func (p *Parser) next() *lexer.Token {
	return p.l.ReadNext()
}

func (p *Parser) expect(typ lexer.TokenType) (*lexer.Token, error) {
	tok := p.peek()
	if tok.Typ != typ {
		return nil, newParseError(tok, fmt.Sprintf("expected %s, got %s", typ, tok))
	}
	return p.next(), nil
}

// Parse constructs the root Class AST from the lexer stream. Never panics on invalid input.
func (p *Parser) Parse() (*Class, error) {
	if p == nil || p.l == nil {
		return nil, newParseError(nil, "lexer is nil")
	}

	cls := &Class{}
	for {
		tok := p.peek()
		switch tok.Typ {
		case lexer.EofToken:
			return cls, nil
		case lexer.ImportToken:
			imp, err := p.parseImport()
			if err != nil {
				return nil, err
			}
			cls.Imports = append(cls.Imports, imp)
		case lexer.VarToken:
			field, err := p.parseFieldDeclaration()
			if err != nil {
				return nil, err
			}
			cls.Fields = append(cls.Fields, field)
		case lexer.FuncToken:
			fn, err := p.parseFunctionDeclaration()
			if err != nil {
				return nil, err
			}
			cls.Functions = append(cls.Functions, fn)
		case lexer.SemicolonToken:
			p.next()
		default:
			return nil, newParseError(tok, fmt.Sprintf("unexpected token at top-level: %s", tok))
		}
	}
}

func (p *Parser) parseImport() (ImportDeclaration, error) {
	impTok := p.next() // consume 'import'
	tok := p.peek()
	switch tok.Typ {
	case lexer.StringToken:
		strTok := p.next()
		val, err := strTok.GetValueString()
		if err != nil {
			return nil, newParseErrorWrap(strTok, "error reading import string", err)
		}
		return &SingleImportDeclaration{
			token: impTok,
			Name:  Identifier{token: strTok, Value: val},
		}, nil
	case lexer.OpenParenToken:
		p.next() // consume '('
		var imports []Identifier
		for {
			cur := p.peek()
			if cur.Typ == lexer.CloseParenToken {
				p.next()
				return &ImportDeclarationList{
					token:   impTok,
					Imports: imports,
				}, nil
			}
			if cur.Typ == lexer.EofToken {
				return nil, newParseError(cur, "expected CloseParenToken in import list, got EOF")
			}
			if cur.Typ != lexer.StringToken {
				return nil, newParseError(cur, fmt.Sprintf("expected string value in import list, got %s", cur))
			}
			strTok := p.next()
			val, err := strTok.GetValueString()
			if err != nil {
				return nil, newParseErrorWrap(strTok, "error reading import string", err)
			}
			imports = append(imports, Identifier{token: strTok, Value: val})
		}
	default:
		return nil, newParseError(tok, fmt.Sprintf("unexpected token after import: %s", tok))
	}
}

func (p *Parser) parseFieldDeclaration() (FieldDeclaration, error) {
	varTok := p.next() // consume 'var'
	nameTok := p.peek()
	if nameTok.Typ != lexer.IdentifierToken {
		return FieldDeclaration{}, newParseError(nameTok, fmt.Sprintf("expected identifier after var, got %s", nameTok))
	}
	p.next()

	field := FieldDeclaration{
		token: varTok,
		Name:  Identifier{token: nameTok, Value: nameTok.GetRawValue()},
	}

	if p.peek().Typ == lexer.TypeToken {
		tTok := p.next()
		field.Typ = Type{token: tTok, Name: tTok.GetRawValue()}
	}

	if p.peek().Typ == lexer.AssignToken {
		p.next()
		expr, err := p.parseExpression(0)
		if err != nil {
			return FieldDeclaration{}, err
		}
		field.Value = expr
	} else if field.Typ.Name == "" {
		tok := p.peek()
		return FieldDeclaration{}, newParseError(tok, fmt.Sprintf("expected type or initializer after var %s, got %s", field.Name.Value, tok))
	}

	return field, nil
}

func (p *Parser) parseFunctionDeclaration() (FunctionDeclaration, error) {
	funcTok := p.next() // consume 'func'
	nameTok := p.peek()
	if nameTok.Typ != lexer.IdentifierToken {
		return FunctionDeclaration{}, newParseError(nameTok, fmt.Sprintf("expected identifier for function name, got %s", nameTok))
	}
	p.next()

	if _, err := p.expect(lexer.OpenParenToken); err != nil {
		return FunctionDeclaration{}, err
	}

	var args []ArgumentDeclaration
	for {
		cur := p.peek()
		if cur.Typ == lexer.CloseParenToken {
			p.next()
			break
		}
		if cur.Typ == lexer.EofToken {
			return FunctionDeclaration{}, newParseError(cur, "expected CloseParenToken in function arguments, got EOF")
		}
		if cur.Typ != lexer.IdentifierToken {
			return FunctionDeclaration{}, newParseError(cur, fmt.Sprintf("expected identifier for argument name, got %s", cur))
		}
		argNameTok := p.next()
		argTypeTok := p.peek()
		if argTypeTok.Typ != lexer.TypeToken {
			return FunctionDeclaration{}, newParseError(argTypeTok, fmt.Sprintf("expected type for argument %s, got %s", argNameTok.GetRawValue(), argTypeTok))
		}
		p.next()
		args = append(args, ArgumentDeclaration{
			token: argNameTok,
			Name:  Identifier{token: argNameTok, Value: argNameTok.GetRawValue()},
			Typ:   Type{token: argTypeTok, Name: argTypeTok.GetRawValue()},
		})
		// Optional comma between arguments (backward-compatible with space-separated args)
		if p.peek().Typ == lexer.CommaToken {
			p.next()
		}
	}

	var returnTypes []Type
	if p.peek().Typ == lexer.TypeToken {
		rtTok := p.next()
		returnTypes = append(returnTypes, Type{token: rtTok, Name: rtTok.GetRawValue()})
	} else if p.peek().Typ != lexer.OpenBraceToken {
		tok := p.peek()
		return FunctionDeclaration{}, newParseError(tok, fmt.Sprintf("unexpected token after function signature: %s", tok))
	}

	stmts, err := p.parseBlock()
	if err != nil {
		return FunctionDeclaration{}, err
	}

	return FunctionDeclaration{
		token:       funcTok,
		Name:        Identifier{token: nameTok, Value: nameTok.GetRawValue()},
		Arguments:   args,
		ReturnTypes: returnTypes,
		Statements:  stmts,
	}, nil
}

func (p *Parser) parseBlock() ([]Statement, error) {
	openTok, err := p.expect(lexer.OpenBraceToken)
	if err != nil {
		return nil, err
	}
	if err := p.enterDepth(openTok); err != nil {
		return nil, err
	}
	defer p.leaveDepth()
	var stmts []Statement
	for {
		cur := p.peek()
		if cur.Typ == lexer.CloseBraceToken {
			p.next()
			return stmts, nil
		}
		if cur.Typ == lexer.EofToken {
			return nil, newParseError(cur, "expected CloseBraceToken, got EOF")
		}
		if cur.Typ == lexer.SemicolonToken {
			p.next()
			continue
		}
		stmt, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		stmts = append(stmts, stmt)
	}
}

func (p *Parser) parseStatement() (Statement, error) {
	tok := p.peek()
	switch tok.Typ {
	case lexer.VarToken:
		return p.parseVarStatement()
	case lexer.IfToken:
		return p.parseIfStatement()
	case lexer.WhileToken:
		return p.parseWhileStatement()
	case lexer.ForToken:
		return p.parseForStatement()
	case lexer.BreakToken:
		t := p.next()
		return &BreakStatement{token: t}, nil
	case lexer.ContinueToken:
		t := p.next()
		return &ContinueStatement{token: t}, nil
	case lexer.ReturnToken:
		return p.parseReturnStatement()
	case lexer.ContextToken:
		nextTok := p.peek2()
		if nextTok.Typ == lexer.AssignToken || nextTok.Typ == lexer.CreateAndAssignToken ||
			nextTok.Typ == lexer.PlusAssignToken || nextTok.Typ == lexer.MinusAssignToken {
			return nil, newParseError(tok, fmt.Sprintf("expected IdentifierToken on left side of assignment, got %s", tok))
		}
		return p.parseExpressionOrAssignStatement()
	case lexer.TypeToken:
		if p.peek2().Typ == lexer.OpenParenToken {
			p.next() // consume type keyword (e.g. int, string, bool)
			p.next() // consume '('
			args, err := p.parseCallArgs()
			if err != nil {
				return nil, err
			}
			return &CallExpression{
				token:     tok,
				Name:      Identifier{token: tok, Value: tok.GetRawValue()},
				Arguments: args,
			}, nil
		}
		return nil, newParseError(tok, fmt.Sprintf("unexpected type token in expression: %s", tok))
	case lexer.IdentifierToken:
		return p.parseIdentifierStatement()
	default:
		return nil, newParseError(tok, fmt.Sprintf("unexpected token starting statement: %s", tok))
	}
}

func (p *Parser) parseVarStatement() (Statement, error) {
	varTok := p.next()
	nameTok := p.peek()
	if nameTok.Typ != lexer.IdentifierToken {
		return nil, newParseError(nameTok, fmt.Sprintf("expected identifier after var, got %s", nameTok))
	}
	p.next()

	stmt := &VariableDeclarationStatement{
		token: varTok,
		name:  Identifier{token: nameTok, Value: nameTok.GetRawValue()},
	}

	if p.peek().Typ == lexer.TypeToken {
		tTok := p.next()
		stmt.typ = Type{token: tTok, Name: tTok.GetRawValue()}
	}

	if p.peek().Typ == lexer.AssignToken {
		p.next()
		val, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		stmt.value = val
	} else if stmt.typ.Name == "" {
		tok := p.peek()
		return nil, newParseError(tok, fmt.Sprintf("expected type after var %s, got %s", stmt.name.Value, tok))
	}

	return stmt, nil
}

func (p *Parser) parseIdentifierStatement() (Statement, error) {
	tok := p.peek()
	nextTok := p.peek2()

	switch nextTok.Typ {
	case lexer.CreateAndAssignToken:
		nameTok := p.next()
		opTok := p.next()
		val, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		return &VariableCreateAndAssignStatement{
			token: opTok,
			name:  Identifier{token: nameTok, Value: nameTok.GetRawValue()},
			value: val,
		}, nil
	case lexer.AssignToken:
		nameTok := p.next()
		opTok := p.next()
		val, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		return &VariableAssignmentStatement{
			token: opTok,
			name:  Identifier{token: nameTok, Value: nameTok.GetRawValue()},
			value: val,
		}, nil
	case lexer.PlusAssignToken, lexer.MinusAssignToken:
		nameTok := p.next()
		opTok := p.next()
		rhs, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		binTok := &lexer.Token{Typ: lexer.AddToken, Line: opTok.Line, Col: opTok.Col}
		if opTok.Typ == lexer.MinusAssignToken {
			binTok = &lexer.Token{Typ: lexer.SubtractToken, Line: opTok.Line, Col: opTok.Col}
		}
		// Construct rawValue via a tiny helper by lexing "+" or "-"
		if opTok.Typ == lexer.PlusAssignToken {
			binTok = lexer.NewLexer("+").ReadNext()
		} else {
			binTok = lexer.NewLexer("-").ReadNext()
		}
		lhs := &IdentifierExpression{
			token:      nameTok,
			Identifier: Identifier{token: nameTok, Value: nameTok.GetRawValue()},
		}
		return &VariableAssignmentStatement{
			token: opTok,
			name:  Identifier{token: nameTok, Value: nameTok.GetRawValue()},
			value: &BinaryExpression{token: binTok, Left: lhs, Right: rhs},
		}, nil
	case lexer.MethodCallToken, lexer.OpenParenToken, lexer.OpenBracketToken:
		return p.parseExpressionOrAssignStatement()
	default:
		return nil, newParseError(nextTok, fmt.Sprintf("unexpected token after identifier %s: %s", tok.GetRawValue(), nextTok))
	}
}

func (p *Parser) parseExpressionOrAssignStatement() (Statement, error) {
	startTok := p.peek()
	expr, err := p.parseExpression(0)
	if err != nil {
		return nil, err
	}

	// Support index assignment: arr[i] = expr or m["k"] = expr
	if idxExpr, ok := expr.(*IndexExpression); ok && p.peek().Typ == lexer.AssignToken {
		opTok := p.next()
		val, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		return &IndexAssignmentStatement{
			token:  opTok,
			Target: idxExpr.Target,
			Index:  idxExpr.Index,
			Value:  val,
		}, nil
	}

	switch expr.(type) {
	case *MethodCallExpression, *CallExpression:
		return &ExpressionStatement{
			token:           startTok,
			ExpressionValue: expr,
		}, nil
	default:
		return nil, newParseError(startTok, fmt.Sprintf("unexpected token in statement expression: %s", startTok))
	}
}

func (p *Parser) parseIfStatement() (Statement, error) {
	ifTok := p.next() // consume 'if'
	cond, err := p.parseExpression(0)
	if err != nil {
		return nil, err
	}
	thenStmts, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	var elseStmts []Statement
	if p.peek().Typ == lexer.ElseToken {
		p.next() // consume 'else'
		if p.peek().Typ == lexer.IfToken {
			elseIfStmt, err := p.parseIfStatement()
			if err != nil {
				return nil, err
			}
			elseStmts = []Statement{elseIfStmt}
		} else {
			elseStmts, err = p.parseBlock()
			if err != nil {
				return nil, err
			}
		}
	}
	return &IfStatement{
		token:          ifTok,
		Condition:      cond,
		Statements:     thenStmts,
		ElseStatements: elseStmts,
	}, nil
}

func (p *Parser) parseWhileStatement() (Statement, error) {
	whileTok := p.next() // consume 'while'
	cond, err := p.parseExpression(0)
	if err != nil {
		return nil, err
	}
	stmts, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &WhileStatement{
		token:      whileTok,
		Condition:  cond,
		Statements: stmts,
	}, nil
}

func (p *Parser) parseForStatement() (Statement, error) {
	forTok := p.next() // consume 'for'

	// Infinite loop: for { ... }
	if p.peek().Typ == lexer.OpenBraceToken {
		stmts, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		return &ForStatement{token: forTok, Statements: stmts}, nil
	}

	// Check if 3-clause for: for init; cond; post { ... }
	// Distinguish by looking for assignment/var after first token, or leading ';'
	var initStmt Statement
	var cond Expression
	var postStmt Statement

	isThreeClause := p.peek().Typ == lexer.SemicolonToken ||
		p.peek().Typ == lexer.VarToken ||
		(p.peek().Typ == lexer.IdentifierToken &&
			(p.peek2().Typ == lexer.CreateAndAssignToken ||
				p.peek2().Typ == lexer.AssignToken ||
				p.peek2().Typ == lexer.PlusAssignToken ||
				p.peek2().Typ == lexer.MinusAssignToken))

	if isThreeClause {
		if p.peek().Typ != lexer.SemicolonToken {
			var err error
			initStmt, err = p.parseStatement()
			if err != nil {
				return nil, err
			}
		}
		if _, err := p.expect(lexer.SemicolonToken); err != nil {
			return nil, err
		}
		if p.peek().Typ != lexer.SemicolonToken {
			var err error
			cond, err = p.parseExpression(0)
			if err != nil {
				return nil, err
			}
		}
		if _, err := p.expect(lexer.SemicolonToken); err != nil {
			return nil, err
		}
		if p.peek().Typ != lexer.OpenBraceToken {
			var err error
			postStmt, err = p.parseStatement()
			if err != nil {
				return nil, err
			}
		}
	} else {
		var err error
		cond, err = p.parseExpression(0)
		if err != nil {
			return nil, err
		}
	}

	stmts, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &ForStatement{
		token:      forTok,
		Init:       initStmt,
		Condition:  cond,
		Post:       postStmt,
		Statements: stmts,
	}, nil
}

func (p *Parser) parseReturnStatement() (Statement, error) {
	retTok := p.next() // consume 'return'
	next := p.peek()
	// Bare return if followed by '}', ';', EOF, or a token on a subsequent line
	if next.Typ == lexer.CloseBraceToken || next.Typ == lexer.SemicolonToken || next.Typ == lexer.EofToken ||
		(retTok.Line > 0 && next.Line > retTok.Line) {
		return &ReturnStatement{token: retTok, value: nil}, nil
	}
	val, err := p.parseExpression(0)
	if err != nil {
		return nil, err
	}
	return &ReturnStatement{token: retTok, value: val}, nil
}

// Operator precedence table (higher binds tighter, matching Go precedence for & and | vs comparisons).
func binaryPrecedence(typ lexer.TokenType) int {
	switch typ {
	case lexer.OrToken:
		return 10
	case lexer.AndToken:
		return 20
	case lexer.EqualToken, lexer.NotEqualToken:
		return 50
	case lexer.LessToken, lexer.LessEqualToken, lexer.GreaterToken, lexer.GreaterEqualToken:
		return 60
	case lexer.AddToken, lexer.SubtractToken, lexer.BitOrToken:
		return 70
	case lexer.MultiplyToken, lexer.DivideToken, lexer.ModuloToken, lexer.BitAndToken:
		return 80
	default:
		return 0
	}
}

func (p *Parser) parseExpression(minPrec int) (Expression, error) {
	if err := p.enterDepth(p.peek()); err != nil {
		return nil, err
	}
	defer p.leaveDepth()

	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}

	for {
		op := p.peek()
		prec := binaryPrecedence(op.Typ)
		if prec == 0 || prec <= minPrec {
			break
		}
		p.next()
		right, err := p.parseExpression(prec)
		if err != nil {
			return nil, err
		}
		left = &BinaryExpression{
			token: op,
			Left:  left,
			Right: right,
		}
	}
	return left, nil
}

func (p *Parser) parseUnary() (Expression, error) {
	tok := p.peek()
	if tok.Typ == lexer.NotToken || tok.Typ == lexer.SubtractToken {
		op := p.next()
		operand, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &UnaryExpression{token: op, Operand: operand}, nil
	}
	return p.parsePostfix()
}

func (p *Parser) parsePostfix() (Expression, error) {
	expr, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}

	for {
		switch p.peek().Typ {
		case lexer.MethodCallToken:
			// Reject method calls directly on primitive literals ("abc".len(), 123.foo())
			switch expr.(type) {
			case *StringLiteralExpression, *NumericLiteralExpression, *BoolLiteralExpression, *NilLiteralExpression:
				return nil, newParseError(expr.GetToken(), fmt.Sprintf("expected IdentifierToken before '.', got %s", expr.GetToken()))
			}
			dotTok := p.next()
			methodTok := p.peek()
			if methodTok.Typ != lexer.IdentifierToken && methodTok.Typ != lexer.ContextToken && methodTok.Typ != lexer.TypeToken {
				return nil, newParseError(methodTok, fmt.Sprintf("expected identifier after '.', got %s", methodTok))
			}
			p.next()
			if _, err := p.expect(lexer.OpenParenToken); err != nil {
				return nil, err
			}
			args, err := p.parseCallArgs()
			if err != nil {
				return nil, err
			}
			mc := &MethodCallExpression{
				token:      dotTok,
				Receiver:   expr,
				MethodName: Identifier{token: methodTok, Value: methodTok.GetRawValue()},
				Arguments:  args,
			}
			switch r := expr.(type) {
			case *IdentifierExpression:
				mc.ObjectName = r.Identifier
			case *ContextExpression:
				mc.ObjectName = r.Context
			}
			expr = mc
		case lexer.OpenBracketToken:
			brTok := p.next()
			idxExpr, err := p.parseExpression(0)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(lexer.CloseBracketToken); err != nil {
				return nil, err
			}
			expr = &IndexExpression{
				token:  brTok,
				Target: expr,
				Index:  idxExpr,
			}
		default:
			return expr, nil
		}
	}
}

func (p *Parser) parsePrimary() (Expression, error) {
	tok := p.peek()
	if err := p.enterDepth(tok); err != nil {
		return nil, err
	}
	defer p.leaveDepth()
	switch tok.Typ {
	case lexer.StringToken:
		p.next()
		val, err := tok.GetValueString()
		if err != nil {
			return nil, newParseErrorWrap(tok, "error reading string literal", err)
		}
		return &StringLiteralExpression{token: tok, Value: val}, nil
	case lexer.NumericToken:
		p.next()
		val, err := strconv.Atoi(tok.GetRawValue())
		if err != nil {
			return nil, newParseErrorWrap(tok, "error parsing numeric literal", err)
		}
		return &NumericLiteralExpression{token: tok, value: val}, nil
	case lexer.TrueToken:
		p.next()
		return &BoolLiteralExpression{token: tok, Value: true}, nil
	case lexer.FalseToken:
		p.next()
		return &BoolLiteralExpression{token: tok, Value: false}, nil
	case lexer.NilToken:
		p.next()
		return &NilLiteralExpression{token: tok}, nil
	case lexer.ContextToken:
		p.next()
		return &ContextExpression{
			token:   tok,
			Context: Identifier{token: tok, Value: tok.GetRawValue()},
		}, nil
	case lexer.TypeToken:
		if p.peek2().Typ == lexer.OpenParenToken {
			p.next() // consume type keyword (e.g. int, string, bool)
			p.next() // consume '('
			args, err := p.parseCallArgs()
			if err != nil {
				return nil, err
			}
			return &CallExpression{
				token:     tok,
				Name:      Identifier{token: tok, Value: tok.GetRawValue()},
				Arguments: args,
			}, nil
		}
		return nil, newParseError(tok, fmt.Sprintf("unexpected type token in expression: %s", tok))
	case lexer.IdentifierToken:
		p.next()
		if p.peek().Typ == lexer.OpenParenToken {
			p.next() // consume '('
			args, err := p.parseCallArgs()
			if err != nil {
				return nil, err
			}
			return &CallExpression{
				token:     tok,
				Name:      Identifier{token: tok, Value: tok.GetRawValue()},
				Arguments: args,
			}, nil
		}
		return &IdentifierExpression{
			token:      tok,
			Identifier: Identifier{token: tok, Value: tok.GetRawValue()},
		}, nil
	case lexer.OpenParenToken:
		p.next() // consume '('
		inner, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.CloseParenToken); err != nil {
			return nil, err
		}
		return inner, nil
	case lexer.OpenBracketToken:
		return p.parseArrayLiteral()
	case lexer.OpenBraceToken:
		return p.parseMapLiteral()
	default:
		return nil, newParseError(tok, fmt.Sprintf("unexpected token in expression: %s", tok))
	}
}

func (p *Parser) parseCallArgs() ([]Expression, error) {
	var args []Expression
	for {
		cur := p.peek()
		if cur.Typ == lexer.CloseParenToken {
			p.next()
			return args, nil
		}
		if cur.Typ == lexer.EofToken {
			return nil, newParseError(cur, "expected CloseParenToken in call arguments, got EOF")
		}
		arg, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
		if p.peek().Typ == lexer.CommaToken {
			p.next()
			// Allow trailing comma before ')'
			if p.peek().Typ == lexer.CloseParenToken {
				p.next()
				return args, nil
			}
		} else if p.peek().Typ != lexer.CloseParenToken {
			// Check if next token could start a space-separated legacy argument; reject invalid closers like '}'
			next := p.peek()
			if next.Typ == lexer.CloseBraceToken || next.Typ == lexer.CloseBracketToken || next.Typ == lexer.SemicolonToken {
				return nil, newParseError(next, fmt.Sprintf("unexpected token in call arguments: %s", next))
			}
		}
	}
}

func (p *Parser) parseArrayLiteral() (Expression, error) {
	openTok := p.next() // consume '['
	var elements []Expression
	for {
		cur := p.peek()
		if cur.Typ == lexer.CloseBracketToken {
			p.next()
			return &ArrayLiteralExpression{token: openTok, Elements: elements}, nil
		}
		if cur.Typ == lexer.EofToken {
			return nil, newParseError(cur, "expected CloseBracketToken in array literal, got EOF")
		}
		el, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		elements = append(elements, el)
		if p.peek().Typ == lexer.CommaToken {
			p.next()
		} else if p.peek().Typ != lexer.CloseBracketToken {
			return nil, newParseError(p.peek(), fmt.Sprintf("expected CommaToken or CloseBracketToken in array literal, got %s", p.peek()))
		}
	}
}

func (p *Parser) parseMapLiteral() (Expression, error) {
	openTok := p.next() // consume '{'
	var entries []MapEntry
	for {
		cur := p.peek()
		if cur.Typ == lexer.CloseBraceToken {
			p.next()
			return &MapLiteralExpression{token: openTok, Entries: entries}, nil
		}
		if cur.Typ == lexer.EofToken {
			return nil, newParseError(cur, "expected CloseBraceToken in map literal, got EOF")
		}
		key, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.ColonToken); err != nil {
			return nil, err
		}
		val, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		entries = append(entries, MapEntry{Key: key, Value: val})
		if p.peek().Typ == lexer.CommaToken {
			p.next()
		} else if p.peek().Typ != lexer.CloseBraceToken {
			return nil, newParseError(p.peek(), fmt.Sprintf("expected CommaToken or CloseBraceToken in map literal, got %s", p.peek()))
		}
	}
}
