package lexer

import (
	"testing"
)

func TestLexer(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []Token
	}{
		{
			name:  "context tokens",
			input: "player room item npc world self player.room",
			expected: []Token{
				{Typ: ContextToken, rawValue: "player"},
				{Typ: ContextToken, rawValue: "room"},
				{Typ: ContextToken, rawValue: "item"},
				{Typ: ContextToken, rawValue: "npc"},
				{Typ: ContextToken, rawValue: "world"},
				{Typ: ContextToken, rawValue: "self"},
				{Typ: ContextToken, rawValue: "player"},
				{Typ: MethodCallToken, rawValue: "."},
				{Typ: ContextToken, rawValue: "room"},
				{Typ: EofToken, rawValue: ""},
			},
		},
		{
			name:  "identifiers",
			input: "myVar foo_bar",
			expected: []Token{
				{Typ: IdentifierToken, rawValue: "myVar"},
				{Typ: IdentifierToken, rawValue: "foo_bar"},
				{Typ: EofToken, rawValue: ""},
			},
		},
		{
			name:  "keywords and operators",
			input: `func if == := "str"`,
			expected: []Token{
				{Typ: FuncToken, rawValue: "func"},
				{Typ: IfToken, rawValue: "if"},
				{Typ: EqualToken, rawValue: "=="},
				{Typ: CreateAndAssignToken, rawValue: ":="},
				{Typ: StringToken, rawValue: "str"},
				{Typ: EofToken, rawValue: ""},
			},
		},
		{
			name:  "mixed parsing",
			input: "if player.health == 100 { return }",
			expected: []Token{
				{Typ: IfToken, rawValue: "if"},
				{Typ: ContextToken, rawValue: "player"},
				{Typ: MethodCallToken, rawValue: "."},
				{Typ: IdentifierToken, rawValue: "health"},
				{Typ: EqualToken, rawValue: "=="},
				{Typ: NumericToken, rawValue: "100"},
				{Typ: OpenBraceToken, rawValue: "{"},
				{Typ: ReturnToken, rawValue: "return"},
				{Typ: CloseBraceToken, rawValue: "}"},
				{Typ: EofToken, rawValue: ""},
			},
		},
		{
			name:  "comments and v2 operators",
			input: "// line comment\n/* block\ncomment */\nwhile !done && (a <= 5 || b != 0) { x += 1; arr[0] = true | false; y = nil }",
			expected: []Token{
				{Typ: WhileToken, rawValue: "while"},
				{Typ: NotToken, rawValue: "!"},
				{Typ: IdentifierToken, rawValue: "done"},
				{Typ: AndToken, rawValue: "&&"},
				{Typ: OpenParenToken, rawValue: "("},
				{Typ: IdentifierToken, rawValue: "a"},
				{Typ: LessEqualToken, rawValue: "<="},
				{Typ: NumericToken, rawValue: "5"},
				{Typ: OrToken, rawValue: "||"},
				{Typ: IdentifierToken, rawValue: "b"},
				{Typ: NotEqualToken, rawValue: "!="},
				{Typ: NumericToken, rawValue: "0"},
				{Typ: CloseParenToken, rawValue: ")"},
				{Typ: OpenBraceToken, rawValue: "{"},
				{Typ: IdentifierToken, rawValue: "x"},
				{Typ: PlusAssignToken, rawValue: "+="},
				{Typ: NumericToken, rawValue: "1"},
				{Typ: SemicolonToken, rawValue: ";"},
				{Typ: IdentifierToken, rawValue: "arr"},
				{Typ: OpenBracketToken, rawValue: "["},
				{Typ: NumericToken, rawValue: "0"},
				{Typ: CloseBracketToken, rawValue: "]"},
				{Typ: AssignToken, rawValue: "="},
				{Typ: TrueToken, rawValue: "true"},
				{Typ: BitOrToken, rawValue: "|"},
				{Typ: FalseToken, rawValue: "false"},
				{Typ: SemicolonToken, rawValue: ";"},
				{Typ: IdentifierToken, rawValue: "y"},
				{Typ: AssignToken, rawValue: "="},
				{Typ: NilToken, rawValue: "nil"},
				{Typ: CloseBraceToken, rawValue: "}"},
				{Typ: EofToken, rawValue: ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lexer := NewLexer(tt.input)

			var tokens []Token
			for {
				tok := lexer.ReadNext()
				tokens = append(tokens, *tok)
				if tok.Typ == EofToken || tok.Typ == InvalidToken {
					break
				}
			}

			if len(tokens) != len(tt.expected) {
				t.Fatalf("expected %d tokens, got %d. Tokens: %v", len(tt.expected), len(tokens), tokens)
			}

			for i, expectedTok := range tt.expected {
				if tokens[i].Typ != expectedTok.Typ || tokens[i].GetRawValue() != expectedTok.GetRawValue() {
					t.Errorf("token %d: expected %+v, got %+v", i, expectedTok, tokens[i])
				}
			}
		})
	}
}

func TestLexerPeekAndReadPastEOFDoNotPanic(t *testing.T) {
	l := NewLexer("func test() {")
	for {
		tok := l.ReadNext()
		if tok.Typ == EofToken {
			break
		}
	}

	peeked := l.PeekSome(2)
	if len(peeked) != 2 || peeked[0].Typ != EofToken || peeked[1].Typ != EofToken {
		t.Fatalf("expected two EofTokens past EOF, got %+v", peeked)
	}
}

func TestLexerUnterminatedStringReturnsInvalidToken(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{name: "plain unterminated", input: `"unterminated`},
		{name: "escaped quote at EOF", input: `"hello\"`},
		{name: "trailing backslash at EOF", input: `"hello\`},
		{name: "unterminated block comment", input: `/* never closed`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := NewLexer(tc.input)
			tok := l.ReadNext()
			if tok.Typ != InvalidToken {
				t.Fatalf("expected InvalidToken for %q, got %v", tc.input, tok)
			}
			eof := l.ReadNext()
			if eof.Typ != EofToken {
				t.Fatalf("expected EofToken after InvalidToken, got %v", eof)
			}
		})
	}
}

func TestLexerEscapedBackslashBeforeClosingQuote(t *testing.T) {
	l := NewLexer(`"hello\\"`)
	tok := l.ReadNext()
	if tok.Typ != StringToken || tok.GetRawValue() != `hello\\` {
		t.Fatalf("expected StringToken with escaped backslash, got %v", tok)
	}
	val, err := tok.GetValueString()
	if err != nil || val != `hello\` {
		t.Fatalf("expected unescaped 'hello\\', got %q (err=%v)", val, err)
	}
	eof := l.ReadNext()
	if eof.Typ != EofToken {
		t.Fatalf("expected EofToken after string, got %v", eof)
	}
}
