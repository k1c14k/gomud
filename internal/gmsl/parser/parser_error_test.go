package parser

import (
	"errors"
	"goMud/internal/gmsl/lexer"
	"strings"
	"testing"
)

func TestParserInvalidInputsReturnError(t *testing.T) {
	cases := []struct {
		name            string
		input           string
		wantErrContains string
	}{
		{
			name:            "unexpected top-level token",
			input:           "foo",
			wantErrContains: "unexpected token",
		},
		{
			name:            "incomplete import at EOF",
			input:           "import ",
			wantErrContains: "unexpected token",
		},
		{
			name:            "invalid import target",
			input:           "import 123",
			wantErrContains: "unexpected token",
		},
		{
			name:            "unclosed import list",
			input:           `import ("math"`,
			wantErrContains: "expected CloseParenToken",
		},
		{
			name:            "invalid entry in import list",
			input:           `import (123)`,
			wantErrContains: "expected string value",
		},
		{
			name:            "missing func name",
			input:           "func () {}",
			wantErrContains: "expected identifier",
		},
		{
			name:            "missing func open paren",
			input:           "func test {}",
			wantErrContains: "expected OpenParenToken",
		},
		{
			name:            "unclosed func args",
			input:           "func test(a int",
			wantErrContains: "expected CloseParenToken",
		},
		{
			name:            "missing arg type",
			input:           "func test(a) {}",
			wantErrContains: "expected type",
		},
		{
			name:            "invalid func return token",
			input:           "func test() foo {}",
			wantErrContains: "unexpected token",
		},
		{
			name:            "missing func open brace after return type",
			input:           "func test() int foo",
			wantErrContains: "expected OpenBraceToken",
		},
		{
			name:            "unclosed func body",
			input:           "func test() {",
			wantErrContains: "expected CloseBraceToken",
		},
		{
			name:            "invalid statement start",
			input:           "func test() { 123 }",
			wantErrContains: "unexpected token",
		},
		{
			name:            "dangling identifier statement",
			input:           "func test() { foo }",
			wantErrContains: "unexpected token",
		},
		{
			name:            "var declaration missing identifier",
			input:           "func test() { var 123 }",
			wantErrContains: "expected identifier",
		},
		{
			name:            "var declaration missing type",
			input:           "func test() { var x }",
			wantErrContains: "expected type",
		},
		{
			name:            "assign to context token",
			input:           `func test() { player = "x" }`,
			wantErrContains: "expected IdentifierToken",
		},
		{
			name:            "create and assign to context token",
			input:           `func test() { room := "x" }`,
			wantErrContains: "expected IdentifierToken",
		},
		{
			name:            "assignment missing expression",
			input:           "func test() { x = }",
			wantErrContains: "unexpected token",
		},
		{
			name:            "create and assign missing expression",
			input:           "func test() { x := }",
			wantErrContains: "unexpected token",
		},
		{
			name:            "if missing condition",
			input:           "func test() { if { return 1 } }",
			wantErrContains: "unexpected token",
		},
		{
			name:            "if missing open brace",
			input:           "func test() { if x == 1 return 1 }",
			wantErrContains: "expected OpenBraceToken",
		},
		{
			name:            "else missing open brace",
			input:           "func test() { if x == 1 { return 1 } else return 2 }",
			wantErrContains: "expected OpenBraceToken",
		},
		{
			name:            "unclosed if body",
			input:           "func test() { if x == 1 { return 1",
			wantErrContains: "expected CloseBraceToken",
		},
		{
			name:            "return invalid expression",
			input:           "func test() { return + }",
			wantErrContains: "unexpected token",
		},
		{
			name:            "incomplete binary expression",
			input:           "func test() { x := 1 + }",
			wantErrContains: "unexpected token",
		},
		{
			name:            "consecutive binary operators",
			input:           "func test() { x := 1 + + 2 }",
			wantErrContains: "unexpected token",
		},
		{
			name:            "method call missing method name",
			input:           "func test() { player.() }",
			wantErrContains: "expected identifier",
		},
		{
			name:            "method call missing open paren",
			input:           "func test() { player.Send }",
			wantErrContains: "expected OpenParenToken",
		},
		{
			name:            "unclosed method call args at EOF",
			input:           `func test() { player.Send("hi"`,
			wantErrContains: "expected CloseParenToken",
		},
		{
			name:            "unclosed method call args before brace",
			input:           `func test() { player.Send("hi" }`,
			wantErrContains: "unexpected token",
		},
		{
			name:            "method call on literal",
			input:           `func test() { x := "abc".len() }`,
			wantErrContains: "expected IdentifierToken",
		},
		{
			name:            "unterminated string literal",
			input:           `func test() { x := "hello`,
			wantErrContains: "unexpected token",
		},
		{
			name:            "top-level unterminated string literal",
			input:           `"unterminated`,
			wantErrContains: "unexpected token",
		},
		{
			name:            "trailing unterminated string after valid function",
			input:           `func test() {} "unterminated`,
			wantErrContains: "unexpected token",
		},
		{
			name:            "unterminated string with escaped quote at EOF",
			input:           `func test() { x := "hello\"`,
			wantErrContains: "unexpected token",
		},
		{
			name:            "unterminated string with trailing backslash at EOF",
			input:           `func test() { x := "hello\`,
			wantErrContains: "unexpected token",
		},
		{
			name:            "multiline string literal invalid token",
			input:           "func test() { x := \"hello\nworld\" }",
			wantErrContains: "unexpected token",
		},
		{
			name:            "invalid operator token",
			input:           "func test() { x : 1 }",
			wantErrContains: "unexpected token",
		},
		{
			name:            "numeric literal overflow",
			input:           "func test() { x := 99999999999999999999999999999 }",
			wantErrContains: "error parsing numeric literal",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("parser panicked on invalid input %q: %v", tc.input, r)
				}
			}()

			l := lexer.NewLexer(tc.input)
			p := NewParser(l)
			ast, err := p.Parse()
			if err == nil {
				t.Fatalf("expected error for input %q, got nil (ast=%v)", tc.input, ast)
			}
			if ast != nil {
				t.Errorf("expected nil AST on parse error, got %v", ast)
			}

			var parseErr *ParseError
			if !errors.As(err, &parseErr) {
				t.Errorf("expected *ParseError, got %T: %v", err, err)
			}
			if tc.wantErrContains != "" && !strings.Contains(err.Error(), tc.wantErrContains) {
				t.Errorf("error %q does not contain %q", err.Error(), tc.wantErrContains)
			}
		})
	}
}

func TestParserNilLexerReturnsError(t *testing.T) {
	p := NewParser(nil)
	ast, err := p.Parse()
	if err == nil {
		t.Fatal("expected error for nil lexer, got nil")
	}
	if ast != nil {
		t.Errorf("expected nil AST for nil lexer, got %v", ast)
	}
}

func TestParserEmptyInputSucceeds(t *testing.T) {
	l := lexer.NewLexer("")
	p := NewParser(l)
	ast, err := p.Parse()
	if err != nil {
		t.Fatalf("expected no error for empty input, got %v", err)
	}
	if ast == nil {
		t.Fatal("expected non-nil empty Class AST for empty input")
	}
}

func TestParserEscapedBackslashStringSucceeds(t *testing.T) {
	l := lexer.NewLexer(`func test() { x := "hello\\" }`)
	p := NewParser(l)
	ast, err := p.Parse()
	if err != nil {
		t.Fatalf("expected no error for escaped backslash string, got %v", err)
	}
	if ast == nil || len(ast.Functions) != 1 {
		t.Fatalf("expected 1 parsed function, got %v", ast)
	}
}

func TestParseErrorUnwrap(t *testing.T) {
	l := lexer.NewLexer("func test() { x := 99999999999999999999999999999 }")
	p := NewParser(l)
	_, err := p.Parse()
	if err == nil {
		t.Fatal("expected error for numeric overflow, got nil")
	}

	var parseErr *ParseError
	if !errors.As(err, &parseErr) {
		t.Fatalf("expected *ParseError, got %T", err)
	}
	if parseErr.Unwrap() == nil {
		t.Error("expected wrapped underlying error for numeric overflow")
	}
	if parseErr.Token == nil || parseErr.Token.Typ != lexer.NumericToken {
		t.Errorf("expected NumericToken in ParseError, got %v", parseErr.Token)
	}
}

func TestExpressionTreeAddExpressionError(t *testing.T) {
	tree := NewExpressionTree()
	id1 := newIdentifierExpression(newIdentifier(&lexer.Token{Typ: lexer.IdentifierToken}), &lexer.Token{Typ: lexer.IdentifierToken})
	id2 := newIdentifierExpression(newIdentifier(&lexer.Token{Typ: lexer.IdentifierToken}), &lexer.Token{Typ: lexer.IdentifierToken})

	if err := tree.AddExpression(id1); err != nil {
		t.Fatalf("unexpected error adding first expression: %v", err)
	}
	if err := tree.AddExpression(id2); err == nil {
		t.Fatal("expected error when adding second operand without binary operator, got nil")
	}
}
