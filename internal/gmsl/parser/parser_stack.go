package parser

import (
	"fmt"
	"goMud/internal/gmsl/lexer"

	"github.com/sirupsen/logrus"
)

type ParseState int

const (
	StateClass ParseState = iota
	StateClassBody
	StateImportDecl
	StateImportDeclList
	StateFuncDecl
	StateFuncDeclArgs
	StateFuncDeclReturn
	StateStatements
	StateStatementsLoop
	StateStatement
	StateIfStatement
	StateIfStatementBody
	StateIfStatementElse
	StateVariableDeclStmt
	StateVariableAssignStmt
	StateVariableCreateAssignStmt
	StateReturnStmt
	StateExpressionStmt
	StateExpression
	StateExpressionLoop
	StateMethodCall
	StateMethodCallArgs
)

type Frame struct {
	State ParseState
	Token *lexer.Token

	// Context trackers
	Class           *Class
	FuncDecl        *FunctionDeclaration
	IfStmt          *IfStatement
	MethodCall      *MethodCallExpression
	ExprTree        *ExpressionTree
	VarDecl         *VariableDeclarationStatement
	VarAssign       *VariableAssignmentStatement
	VarCreateAssign *VariableCreateAndAssignStatement
	ReturnStmt      *ReturnStatement

	// Aggregators
	Stmts   []Statement
	Exprs   []Expression
	Args    []ArgumentDeclaration
	Imports []Identifier

	// Temporaries
	Identifier *Identifier
	Type       *Type
}

// Parser processes a stream of lexer tokens into an Abstract Syntax Tree (AST).
type Parser struct {
	lexer     *lexer.Lexer
	stack     []*Frame
	nodeStack []AstNode
}

// NewParser creates a new Parser with the provided Lexer instance.
func NewParser(l *lexer.Lexer) *Parser {
	return &Parser{
		lexer:     l,
		stack:     make([]*Frame, 0),
		nodeStack: make([]AstNode, 0),
	}
}

func (p *Parser) push(f *Frame) {
	p.stack = append(p.stack, f)
}

func (p *Parser) pop() *Frame {
	if len(p.stack) == 0 {
		return nil
	}
	f := p.stack[len(p.stack)-1]
	p.stack = p.stack[:len(p.stack)-1]
	return f
}

func (p *Parser) pushNode(n AstNode) {
	p.nodeStack = append(p.nodeStack, n)
}

func (p *Parser) popNode() AstNode {
	if len(p.nodeStack) == 0 {
		return nil
	}
	n := p.nodeStack[len(p.nodeStack)-1]
	p.nodeStack = p.nodeStack[:len(p.nodeStack)-1]
	return n
}

func (p *Parser) popExpression() (Expression, error) {
	node := p.popNode()
	if node == nil {
		return nil, &ParseError{Message: "expected expression on node stack, but stack is empty"}
	}
	expr, ok := node.(Expression)
	if !ok {
		return nil, &ParseError{Message: fmt.Sprintf("expected expression node, got %T", node)}
	}
	return expr, nil
}

func (p *Parser) popStatement() (Statement, error) {
	node := p.popNode()
	if node == nil {
		return nil, &ParseError{Message: "expected statement on node stack, but stack is empty"}
	}
	stmt, ok := node.(Statement)
	if !ok {
		return nil, &ParseError{Message: fmt.Sprintf("expected statement node, got %T", node)}
	}
	return stmt, nil
}

func (p *Parser) unexpectedToken(token *lexer.Token) error {
	return &ParseError{
		Message: "unexpected token",
		Token:   token,
	}
}

func (p *Parser) unexpectedTokenExpected(expected lexer.TokenType, actual *lexer.Token) error {
	if actual == nil || actual.Typ != expected {
		return &ParseError{
			Message: fmt.Sprintf("expected %s", expected.String()),
			Token:   actual,
		}
	}
	return nil
}

func (p *Parser) expect(expected lexer.TokenType, name string) (*lexer.Token, error) {
	read := p.lexer.ReadNext()
	if read == nil || expected != read.Typ {
		return nil, &ParseError{
			Message: fmt.Sprintf("expected %s", name),
			Token:   read,
		}
	}
	return read, nil
}

func (p *Parser) parseIdentifier() (*Identifier, error) {
	logrus.Debug("Parsing identifier")
	token := p.lexer.ReadNext()
	if token == nil || (token.Typ != lexer.IdentifierToken && token.Typ != lexer.ContextToken) {
		return nil, &ParseError{
			Message: "expected identifier",
			Token:   token,
		}
	}
	return newIdentifier(token), nil
}

func (p *Parser) parseStringValue() (*Identifier, error) {
	logrus.Debug("Parsing string value")
	token := p.lexer.ReadNext()
	if token == nil || token.Typ != lexer.StringToken {
		return nil, &ParseError{
			Message: "expected string value",
			Token:   token,
		}
	}
	return newIdentifier(token), nil
}

func (p *Parser) parseType() (*Type, error) {
	logrus.Debug("Parsing type")
	token := p.lexer.ReadNext()
	if token == nil || token.Typ != lexer.TypeToken {
		return nil, &ParseError{
			Message: "expected type",
			Token:   token,
		}
	}
	return newType(token), nil
}

// Parse orchestrates the state machine loop to consume tokens and construct the Class AST node.
func (p *Parser) Parse() (*Class, error) {
	if p.lexer == nil {
		return nil, &ParseError{Message: "lexer is nil"}
	}

	p.stack = p.stack[:0]
	p.nodeStack = p.nodeStack[:0]
	p.push(&Frame{State: StateClass})

	var resultClass *Class

	for len(p.stack) > 0 {
		frame := p.pop()
		var err error

		switch frame.State {
		case StateClass:
			p.handleStateClass(frame)
		case StateClassBody:
			var c *Class
			c, err = p.handleStateClassBody(frame)
			if c != nil {
				resultClass = c
			}
		case StateImportDecl:
			err = p.handleStateImportDecl(frame)
		case StateImportDeclList:
			err = p.handleStateImportDeclList(frame)
		case StateFuncDecl:
			err = p.handleStateFuncDecl(frame)
		case StateFuncDeclArgs:
			err = p.handleStateFuncDeclArgs(frame)
		case StateFuncDeclReturn:
			err = p.handleStateFuncDeclReturn(frame)
		case StateStatements:
			err = p.handleStateStatements(frame)
		case StateStatementsLoop:
			err = p.handleStateStatementsLoop(frame)
		case StateStatement:
			err = p.handleStateStatement(frame)
		case StateVariableDeclStmt:
			err = p.handleStateVariableDeclStmt(frame)
		case StateVariableAssignStmt:
			err = p.handleStateVariableAssignStmt(frame)
		case StateVariableCreateAssignStmt:
			err = p.handleStateVariableCreateAssignStmt(frame)
		case StateExpressionStmt:
			err = p.handleStateExpressionStmt(frame)
		case StateIfStatement:
			err = p.handleStateIfStatement(frame)
		case StateReturnStmt:
			err = p.handleStateReturnStmt(frame)
		case StateExpression:
			err = p.handleStateExpression(frame)
		case StateExpressionLoop:
			err = p.handleStateExpressionLoop(frame)
		case StateMethodCall:
			err = p.handleStateMethodCall(frame)
		case StateMethodCallArgs:
			err = p.handleStateMethodCallArgs(frame)
		default:
			err = &ParseError{Message: fmt.Sprintf("unknown parser state: %d", frame.State)}
		}

		if err != nil {
			return nil, err
		}
	}

	return resultClass, nil
}

func (p *Parser) handleStateClass(frame *Frame) {
	logrus.Debug("Parsing class")
	token := p.lexer.Peek()
	frame.Class = newClass(token)
	frame.State = StateClassBody
	p.push(frame)
}

func (p *Parser) handleStateClassBody(frame *Frame) (*Class, error) {
	for len(p.nodeStack) > 0 {
		node := p.popNode()
		switch n := node.(type) {
		case *FunctionDeclaration:
			frame.Class.Functions = append(frame.Class.Functions, *n)
		case *SingleImportDeclaration:
			frame.Class.Imports = append(frame.Class.Imports, n)
		case *ImportDeclarationList:
			frame.Class.Imports = append(frame.Class.Imports, n)
		default:
			return nil, &ParseError{Message: fmt.Sprintf("unexpected node in class body: %T", n)}
		}
	}

	peeked := p.lexer.Peek()
	switch peeked.Typ {
	case lexer.ImportToken:
		p.push(frame)
		p.push(&Frame{State: StateImportDecl})
	case lexer.FuncToken:
		p.push(frame)
		p.push(&Frame{State: StateFuncDecl})
	case lexer.EofToken:
		return frame.Class, nil
	default:
		return nil, p.unexpectedToken(peeked)
	}
	return nil, nil
}

func (p *Parser) handleStateImportDecl(frame *Frame) error {
	logrus.Debug("Parsing import declarations")
	token := p.lexer.Peek()
	if token.Typ == lexer.ImportToken {
		logrus.Debug("Parsing import declaration")
		tokens := p.lexer.PeekSome(2)
		if len(tokens) < 2 {
			return &ParseError{Message: "expected import declaration", Token: token}
		}
		switch tokens[1].Typ {
		case lexer.StringToken:
			logrus.Debug("Parsing single import declaration")
			t2 := p.lexer.ReadNext()
			name, err := p.parseStringValue()
			if err != nil {
				return err
			}
			p.pushNode(newSingleImportDeclaration(name, t2))
		case lexer.OpenParenToken:
			logrus.Debug("Parsing import declaration list")
			t2 := p.lexer.ReadNext()
			skip := p.lexer.ReadNext()
			if err := p.unexpectedTokenExpected(lexer.OpenParenToken, skip); err != nil {
				return err
			}
			newFrame := &Frame{State: StateImportDeclList, Token: t2}
			p.push(newFrame)
		default:
			return p.unexpectedToken(tokens[1])
		}
	}
	return nil
}

func (p *Parser) handleStateImportDeclList(frame *Frame) error {
	token := p.lexer.Peek()
	if token.Typ == lexer.CloseParenToken {
		p.lexer.ReadNext()
		p.pushNode(newImportDeclarationList(&frame.Imports, frame.Token))
		return nil
	}
	if token.Typ == lexer.EofToken {
		return p.unexpectedTokenExpected(lexer.CloseParenToken, token)
	}
	name, err := p.parseStringValue()
	if err != nil {
		return err
	}
	frame.Imports = append(frame.Imports, *name)
	p.push(frame)
	return nil
}

func (p *Parser) handleStateFuncDecl(frame *Frame) error {
	logrus.Debug("Parsing function declaration")
	token, err := p.expect(lexer.FuncToken, "FuncToken")
	if err != nil {
		return err
	}
	name, err := p.parseIdentifier()
	if err != nil {
		return err
	}
	frame.FuncDecl = &FunctionDeclaration{
		token:       token,
		Name:        *name,
		ReturnTypes: make([]Type, 0),
	}

	logrus.Debug("Parsing arguments")
	t2 := p.lexer.ReadNext()
	if err := p.unexpectedTokenExpected(lexer.OpenParenToken, t2); err != nil {
		return err
	}

	frame.State = StateFuncDeclArgs
	p.push(frame)
	return nil
}

func (p *Parser) handleStateFuncDeclArgs(frame *Frame) error {
	token := p.lexer.Peek()
	if token.Typ == lexer.CloseParenToken {
		p.lexer.ReadNext()
		frame.State = StateFuncDeclReturn
		p.push(frame)
		return nil
	}
	if token.Typ == lexer.EofToken {
		return p.unexpectedTokenExpected(lexer.CloseParenToken, token)
	}
	logrus.Debug("Parsing argument")
	argName, err := p.parseIdentifier()
	if err != nil {
		return err
	}
	argType, err := p.parseType()
	if err != nil {
		return err
	}
	arg := newArgumentDeclaration(argName, argType, argName.token)
	frame.FuncDecl.Arguments = append(frame.FuncDecl.Arguments, *arg)
	p.push(frame)
	return nil
}

func (p *Parser) handleStateFuncDeclReturn(frame *Frame) error {
	peeked := p.lexer.Peek()
	switch peeked.Typ {
	case lexer.TypeToken:
		retType, err := p.parseType()
		if err != nil {
			return err
		}
		frame.FuncDecl.ReturnTypes = append(frame.FuncDecl.ReturnTypes, *retType)
		// The original parser handles return types in a switch but does not loop.
		// Next is Statements.
		fallthrough
	case lexer.OpenBraceToken:
		frame.State = StateStatements
		p.push(frame)
	default:
		return p.unexpectedToken(peeked)
	}
	return nil
}

func (p *Parser) handleStateStatements(frame *Frame) error {
	if frame.FuncDecl != nil {
		logrus.Debug("Parsing statements")
		token := p.lexer.ReadNext()
		if err := p.unexpectedTokenExpected(lexer.OpenBraceToken, token); err != nil {
			return err
		}
		frame.State = StateStatementsLoop
		p.push(frame)
	} else if frame.IfStmt != nil {
		frame.State = StateStatementsLoop
		p.push(frame)
	} else {
		logrus.Debug("Parsing statements")
		token := p.lexer.ReadNext()
		if err := p.unexpectedTokenExpected(lexer.OpenBraceToken, token); err != nil {
			return err
		}
		frame.State = StateStatementsLoop
		p.push(frame)
	}
	return nil
}

func (p *Parser) handleStateStatementsLoop(frame *Frame) error {
	for len(p.nodeStack) > 0 {
		stmt, err := p.popStatement()
		if err != nil {
			return err
		}
		frame.Stmts = append(frame.Stmts, stmt)
	}

	token := p.lexer.Peek()
	if token.Typ == lexer.CloseBraceToken {
		p.lexer.ReadNext()
		if frame.FuncDecl != nil {
			frame.FuncDecl.Statements = frame.Stmts
			p.pushNode(frame.FuncDecl)
		} else if frame.IfStmt != nil {
			if frame.IfStmt.Statements == nil {
				frame.IfStmt.Statements = frame.Stmts
				frame.Stmts = nil

				token = p.lexer.Peek()
				if token.Typ == lexer.ElseToken {
					p.lexer.ReadNext()
					token = p.lexer.Peek()
					if err := p.unexpectedTokenExpected(lexer.OpenBraceToken, token); err != nil {
						return err
					}
					p.lexer.ReadNext()
					p.push(frame)
				} else {
					p.pushNode(frame.IfStmt)
				}
			} else {
				frame.IfStmt.ElseStatements = frame.Stmts
				p.pushNode(frame.IfStmt)
			}
		}
		return nil
	}

	if token.Typ == lexer.EofToken {
		return p.unexpectedTokenExpected(lexer.CloseBraceToken, token)
	}

	p.push(frame)
	p.push(&Frame{State: StateStatement})
	return nil
}

func (p *Parser) handleStateStatement(frame *Frame) error {
	logrus.Debug("Parsing statement")
	peeked := p.lexer.PeekSome(2)
	if len(peeked) == 0 {
		return &ParseError{Message: "unexpected end of input while parsing statement"}
	}
	switch peeked[0].Typ {
	case lexer.VarToken:
		p.push(&Frame{State: StateVariableDeclStmt})
	case lexer.IdentifierToken, lexer.ContextToken:
		if len(peeked) < 2 {
			return p.unexpectedToken(peeked[0])
		}
		switch peeked[1].Typ {
		case lexer.AssignToken:
			p.push(&Frame{State: StateVariableAssignStmt})
		case lexer.CreateAndAssignToken:
			p.push(&Frame{State: StateVariableCreateAssignStmt})
		case lexer.MethodCallToken:
			p.push(&Frame{State: StateExpressionStmt, Token: p.lexer.Peek()})
		default:
			return p.unexpectedToken(peeked[1])
		}
	case lexer.IfToken:
		p.push(&Frame{State: StateIfStatement})
	case lexer.ReturnToken:
		p.push(&Frame{State: StateReturnStmt})
	default:
		return p.unexpectedToken(peeked[0])
	}
	return nil
}

func (p *Parser) handleStateVariableDeclStmt(frame *Frame) error {
	logrus.Debug("Parsing variable declaration statement")
	token, err := p.expect(lexer.VarToken, "VarToken")
	if err != nil {
		return err
	}
	name, err := p.parseIdentifier()
	if err != nil {
		return err
	}
	typ, err := p.parseType()
	if err != nil {
		return err
	}
	p.pushNode(newVariableDeclarationStatement(name, typ, token))
	return nil
}

func (p *Parser) handleStateVariableAssignStmt(frame *Frame) error {
	if frame.Identifier == nil {
		logrus.Debug("Parsing variable assignment statement")
		token := p.lexer.Peek()
		if err := p.unexpectedTokenExpected(lexer.IdentifierToken, token); err != nil {
			return err
		}

		name, err := p.parseIdentifier()
		if err != nil {
			return err
		}
		assignToken, err := p.expect(lexer.AssignToken, "AssignToken")
		if err != nil {
			return err
		}
		frame.Identifier = name
		frame.Token = assignToken

		p.push(frame)
		p.push(&Frame{State: StateExpression})
		return nil
	}

	expr, err := p.popExpression()
	if err != nil {
		return err
	}
	p.pushNode(newVariableAssignmentStatement(frame.Identifier, &expr, frame.Token))
	return nil
}

func (p *Parser) handleStateVariableCreateAssignStmt(frame *Frame) error {
	if frame.Identifier == nil {
		logrus.Debug("Parsing variable create and assign statement")
		token := p.lexer.Peek()
		if err := p.unexpectedTokenExpected(lexer.IdentifierToken, token); err != nil {
			return err
		}

		name, err := p.parseIdentifier()
		if err != nil {
			return err
		}
		assignToken, err := p.expect(lexer.CreateAndAssignToken, "CreateAndAssignToken")
		if err != nil {
			return err
		}
		frame.Identifier = name
		frame.Token = assignToken

		p.push(frame)
		p.push(&Frame{State: StateExpression})
		return nil
	}

	expr, err := p.popExpression()
	if err != nil {
		return err
	}
	p.pushNode(newVariableCreateAndAssignStatement(frame.Identifier, &expr, frame.Token))
	return nil
}

func (p *Parser) handleStateExpressionStmt(frame *Frame) error {
	if frame.ExprTree == nil {
		p.push(frame)
		p.push(&Frame{State: StateExpression})
		frame.ExprTree = NewExpressionTree()
		return nil
	}

	expr, err := p.popExpression()
	if err != nil {
		return err
	}
	p.pushNode(newExpressionStatement(&expr, frame.Token))
	return nil
}

func (p *Parser) handleStateIfStatement(frame *Frame) error {
	if frame.IfStmt == nil {
		logrus.Debug("Parsing if statement")
		token, err := p.expect(lexer.IfToken, "IfToken")
		if err != nil {
			return err
		}
		frame.IfStmt = &IfStatement{token: token}

		p.push(frame)
		p.push(&Frame{State: StateExpression})
		return nil
	}

	expr, err := p.popExpression()
	if err != nil {
		return err
	}
	frame.IfStmt.Condition = expr

	token := p.lexer.Peek()
	if err := p.unexpectedTokenExpected(lexer.OpenBraceToken, token); err != nil {
		return err
	}
	p.lexer.ReadNext()

	frame.State = StateStatementsLoop
	p.push(frame)
	return nil
}

func (p *Parser) handleStateReturnStmt(frame *Frame) error {
	if frame.ReturnStmt == nil {
		logrus.Debug("Parsing return statement")
		token, err := p.expect(lexer.ReturnToken, "ReturnToken")
		if err != nil {
			return err
		}
		frame.Token = token
		frame.ReturnStmt = &ReturnStatement{}

		p.push(frame)
		p.push(&Frame{State: StateExpression})
		return nil
	}

	expr, err := p.popExpression()
	if err != nil {
		return err
	}
	p.pushNode(newReturnStatement(&expr, frame.Token))
	return nil
}

func (p *Parser) handleStateExpression(frame *Frame) error {
	logrus.Debug("Parsing ExpressionValue")
	peeked := p.lexer.PeekSome(2)
	if len(peeked) == 0 {
		return &ParseError{Message: "unexpected end of input while parsing expression"}
	}
	switch peeked[0].Typ {
	case lexer.IdentifierToken, lexer.ContextToken, lexer.StringToken, lexer.NumericToken:
	default:
		return p.unexpectedToken(peeked[0])
	}

	frame.ExprTree = NewExpressionTree()
	frame.State = StateExpressionLoop
	p.push(frame)
	return nil
}

func (p *Parser) handleStateExpressionLoop(frame *Frame) error {
	if len(p.nodeStack) > 0 {
		expr, err := p.popExpression()
		if err != nil {
			return err
		}
		if err := frame.ExprTree.AddExpression(expr); err != nil {
			return err
		}
	}

	peeked := p.lexer.PeekSome(2)
	if len(peeked) == 0 {
		if !frame.ExprTree.CanAddLeaf() {
			p.pushNode(frame.ExprTree.GetExpression())
			return nil
		}
		return &ParseError{Message: "unexpected end of input while parsing expression"}
	}

	if len(peeked) > 1 && peeked[1].Typ == lexer.MethodCallToken {
		if !frame.ExprTree.CanAddLeaf() {
			p.pushNode(frame.ExprTree.GetExpression())
			return nil
		}
		p.push(frame)
		p.push(&Frame{State: StateMethodCall})
		return nil
	}

	if peeked[0].Typ == lexer.StringToken {
		if !frame.ExprTree.CanAddLeaf() {
			p.pushNode(frame.ExprTree.GetExpression())
			return nil
		}
		logrus.Debug("Parsing string literal ExpressionValue")
		token, err := p.expect(lexer.StringToken, "StringToken")
		if err != nil {
			return err
		}
		strExpr, err := newStringLiteralExpression(token)
		if err != nil {
			return err
		}
		if err := frame.ExprTree.AddExpression(strExpr); err != nil {
			return err
		}
		p.push(frame)
		return nil
	}

	if peeked[0].Typ == lexer.NumericToken {
		if !frame.ExprTree.CanAddLeaf() {
			p.pushNode(frame.ExprTree.GetExpression())
			return nil
		}
		logrus.Debug("Parsing numeric literal ExpressionValue")
		token := p.lexer.ReadNext()
		if err := p.unexpectedTokenExpected(lexer.NumericToken, token); err != nil {
			return err
		}
		numExpr, err := newNumericLiteralExpression(token)
		if err != nil {
			return err
		}
		if err := frame.ExprTree.AddExpression(numExpr); err != nil {
			return err
		}
		p.push(frame)
		return nil
	}

	if peeked[0].Typ == lexer.IdentifierToken || peeked[0].Typ == lexer.ContextToken {
		if !frame.ExprTree.CanAddLeaf() {
			p.pushNode(frame.ExprTree.GetExpression())
			return nil
		}
		logrus.Debug("Parsing identifier ExpressionValue")
		token := p.lexer.Peek()
		if token.Typ != lexer.IdentifierToken && token.Typ != lexer.ContextToken {
			return p.unexpectedTokenExpected(lexer.IdentifierToken, token)
		}
		id, err := p.parseIdentifier()
		if err != nil {
			return err
		}
		if token.Typ == lexer.ContextToken {
			if err := frame.ExprTree.AddExpression(newContextExpression(id, token)); err != nil {
				return err
			}
		} else {
			if err := frame.ExprTree.AddExpression(newIdentifierExpression(id, token)); err != nil {
				return err
			}
		}
		p.push(frame)
		return nil
	}

	if peeked[0].Typ == lexer.AddToken || peeked[0].Typ == lexer.EqualToken || peeked[0].Typ == lexer.DivideToken || peeked[0].Typ == lexer.MultiplyToken || peeked[0].Typ == lexer.SubtractToken || peeked[0].Typ == lexer.ModuloToken {
		if !frame.ExprTree.CanAddBranch() {
			return p.unexpectedToken(peeked[0])
		}
		if err := frame.ExprTree.AddExpression(newBinaryExpression(p.lexer.ReadNext())); err != nil {
			return err
		}
		p.push(frame)
		return nil
	}

	if !frame.ExprTree.CanAddLeaf() {
		p.pushNode(frame.ExprTree.GetExpression())
		return nil
	}

	return p.unexpectedToken(peeked[0])
}

func (p *Parser) handleStateMethodCall(frame *Frame) error {
	if frame.Identifier == nil {
		logrus.Debug("Parsing method call ExpressionValue")
		token := p.lexer.Peek()
		if token.Typ != lexer.IdentifierToken && token.Typ != lexer.ContextToken {
			return p.unexpectedTokenExpected(lexer.IdentifierToken, token)
		}

		objectName, err := p.parseIdentifier()
		if err != nil {
			return err
		}

		mtoken, err := p.expect(lexer.MethodCallToken, "MethodCallToken")
		if err != nil {
			return err
		}
		methodName, err := p.parseIdentifier()
		if err != nil {
			return err
		}

		frame.Identifier = objectName
		frame.MethodCall = &MethodCallExpression{
			token:      mtoken,
			ObjectName: *objectName,
			MethodName: *methodName,
			Arguments:  make([]Expression, 0),
		}

		logrus.Debug("Parsing arguments")
		t2 := p.lexer.ReadNext()
		if err := p.unexpectedTokenExpected(lexer.OpenParenToken, t2); err != nil {
			return err
		}

		frame.State = StateMethodCallArgs
		p.push(frame)
	}
	return nil
}

func (p *Parser) handleStateMethodCallArgs(frame *Frame) error {
	for len(p.nodeStack) > 0 {
		expr, err := p.popExpression()
		if err != nil {
			return err
		}
		frame.Exprs = append(frame.Exprs, expr)
	}

	token := p.lexer.Peek()
	if token.Typ == lexer.CloseParenToken {
		p.lexer.ReadNext()
		frame.MethodCall.Arguments = frame.Exprs
		p.pushNode(frame.MethodCall)
		return nil
	}
	if token.Typ == lexer.EofToken {
		return p.unexpectedTokenExpected(lexer.CloseParenToken, token)
	}

	p.push(frame)
	p.push(&Frame{State: StateExpression})
	return nil
}
