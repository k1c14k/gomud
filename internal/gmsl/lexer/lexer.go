package lexer

import (
	"strings"

	"github.com/sirupsen/logrus"
)

// State represents a transition function for the lexical analyzer.
type State func(*Lexer) State

// Lexer breaks down an input string into a stream of tokens for the parser.
type Lexer struct {
	input  string
	start  int
	pos    int
	line   int
	col    int
	tokens chan Token
	state  State
	peeked []*Token
}

// NewLexer initializes a new Lexer with the given input string.
func NewLexer(input string) *Lexer {
	return &Lexer{
		input:  input,
		line:   1,
		col:    1,
		tokens: make(chan Token, 2),
		state:  defaultState,
	}
}

func (l *Lexer) nextToken() *Token {
	for {
		select {
		case t := <-l.tokens:
			return &t
		default:
			if l.state == nil {
				return &Token{Typ: EofToken, rawValue: "", Line: l.line, Col: l.col}
			}
			l.state = l.state(l)
		}
	}
}

// ReadNext consumes and returns the next token from the lexer pipeline.
func (l *Lexer) ReadNext() *Token {
	if len(l.peeked) > 0 {
		t := l.peeked[0]
		l.peeked = l.peeked[1:]
		logrus.Debug("Peeked token", t)
		return t
	}

	token := l.nextToken()
	logrus.Debug("Read token", token)
	return token
}

// PeekSome retrieves the next 'n' tokens without consuming them from the lexer.
func (l *Lexer) PeekSome(n int) []*Token {
	for i := len(l.peeked); i < n; i++ {
		l.peeked = append(l.peeked, l.nextToken())
	}
	return l.peeked[:n]
}

// Peek returns the next token immediately available without consuming it.
func (l *Lexer) Peek() *Token {
	return l.PeekSome(1)[0]
}

var (
	keywords = map[string]TokenType{
		"import":   ImportToken,
		"func":     FuncToken,
		"if":       IfToken,
		"else":     ElseToken,
		"for":      ForToken,
		"while":    WhileToken,
		"break":    BreakToken,
		"continue": ContinueToken,
		"var":      VarToken,
		"return":   ReturnToken,
		"true":     TrueToken,
		"false":    FalseToken,
		"nil":      NilToken,
	}

	contextNames = map[string]TokenType{
		"player":    ContextToken,
		"room":      ContextToken,
		"item":      ContextToken,
		"npc":       ContextToken,
		"world":     ContextToken,
		"self":      ContextToken,
		"transport": ContextToken,
	}

	typesMap = map[string]bool{
		"int":    true,
		"string": true,
		"bool":   true,
		"any":    true,
		"array":  true,
		"map":    true,
		"object": true,
	}
)

func isIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

func isIdentPart(b byte) bool {
	return isIdentStart(b) || (b >= '0' && b <= '9')
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func (l *Lexer) advance(n int) {
	for i := 0; i < n && l.pos < len(l.input); i++ {
		if l.input[l.pos] == '\n' {
			l.line++
			l.col = 1
		} else {
			l.col++
		}
		l.pos++
	}
}

func (l *Lexer) emit(typ TokenType, val string, advance int) {
	line, col := l.line, l.col
	l.advance(advance)
	l.start = l.pos
	l.tokens <- Token{Typ: typ, rawValue: val, Line: line, Col: col}
}

func (l *Lexer) invalidToken(msg string) {
	if msg == "" {
		context := l.input[l.pos:]
		if len(context) > 20 {
			context = context[:20]
		}
		msg = "Invalid token near " + context
	}
	l.tokens <- Token{Typ: InvalidToken, rawValue: msg, Line: l.line, Col: l.col}
}

func defaultState(l *Lexer) State {
	for {
		if l.pos >= len(l.input) {
			l.tokens <- Token{Typ: EofToken, rawValue: "", Line: l.line, Col: l.col}
			return nil
		}

		ch := l.input[l.pos]
		// Whitespace
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			l.advance(1)
			l.start = l.pos
			continue
		}

		// Line comment //
		if ch == '/' && l.pos+1 < len(l.input) && l.input[l.pos+1] == '/' {
			for l.pos < len(l.input) && l.input[l.pos] != '\n' {
				l.advance(1)
			}
			l.start = l.pos
			continue
		}

		// Block comment /* ... */
		if ch == '/' && l.pos+1 < len(l.input) && l.input[l.pos+1] == '*' {
			l.advance(2)
			closed := false
			for l.pos+1 < len(l.input) {
				if l.input[l.pos] == '*' && l.input[l.pos+1] == '/' {
					l.advance(2)
					closed = true
					break
				}
				l.advance(1)
			}
			if !closed {
				l.invalidToken("Unterminated block comment")
				return nil
			}
			l.start = l.pos
			continue
		}

		break
	}

	ch := l.input[l.pos]
	switch {
	case ch == '"':
		l.advance(1)
		l.start = l.pos
		return stringState
	case isDigit(ch):
		return numberState
	case isIdentStart(ch):
		return identifierState
	case ch == '(' || ch == ')' || ch == '{' || ch == '}' || ch == '[' || ch == ']' || ch == ',' || ch == ';':
		return punctuationState
	default:
		return operatorState
	}
}

func numberState(l *Lexer) State {
	line, col := l.line, l.col
	start := l.pos
	for l.pos < len(l.input) && isDigit(l.input[l.pos]) {
		l.advance(1)
	}
	val := l.input[start:l.pos]
	l.start = l.pos
	l.tokens <- Token{Typ: NumericToken, rawValue: val, Line: line, Col: col}
	return defaultState
}

func identifierState(l *Lexer) State {
	line, col := l.line, l.col
	start := l.pos
	for l.pos < len(l.input) && isIdentPart(l.input[l.pos]) {
		l.advance(1)
	}
	val := l.input[start:l.pos]
	l.start = l.pos

	if kw, ok := keywords[val]; ok {
		l.tokens <- Token{Typ: kw, rawValue: val, Line: line, Col: col}
		return defaultState
	}
	if typesMap[val] {
		l.tokens <- Token{Typ: TypeToken, rawValue: val, Line: line, Col: col}
		return defaultState
	}
	if ctx, ok := contextNames[val]; ok {
		l.tokens <- Token{Typ: ctx, rawValue: val, Line: line, Col: col}
		return defaultState
	}
	l.tokens <- Token{Typ: IdentifierToken, rawValue: val, Line: line, Col: col}
	return defaultState
}

func punctuationState(l *Lexer) State {
	switch l.input[l.pos] {
	case '(':
		l.emit(OpenParenToken, "(", 1)
	case ')':
		l.emit(CloseParenToken, ")", 1)
	case '{':
		l.emit(OpenBraceToken, "{", 1)
	case '}':
		l.emit(CloseBraceToken, "}", 1)
	case '[':
		l.emit(OpenBracketToken, "[", 1)
	case ']':
		l.emit(CloseBracketToken, "]", 1)
	case ',':
		l.emit(CommaToken, ",", 1)
	case ';':
		l.emit(SemicolonToken, ";", 1)
	default:
		l.invalidToken("")
		return nil
	}
	return defaultState
}

func stringState(l *Lexer) State {
	line, col := l.line, l.col
	start := l.pos
	escaped := false
	for {
		if l.pos >= len(l.input) {
			l.tokens <- Token{Typ: InvalidToken, rawValue: "Unterminated string literal", Line: line, Col: col}
			return nil
		}
		ch := l.input[l.pos]
		switch ch {
		case '"':
			if !escaped {
				val := l.input[start:l.pos]
				l.advance(1) // advance past closing quote
				l.start = l.pos
				l.tokens <- Token{Typ: StringToken, rawValue: val, Line: line, Col: col}
				return defaultState
			}
			l.advance(1)
			escaped = false
		case '\\':
			l.advance(1)
			escaped = !escaped
		case '\r', '\n':
			l.invalidToken("")
			return nil
		default:
			l.advance(1)
			escaped = false
		}
	}
}

func operatorState(l *Lexer) State {
	ch := l.input[l.pos]
	next := byte(0)
	if l.pos+1 < len(l.input) {
		next = l.input[l.pos+1]
	}

	switch ch {
	case '=':
		if next == '=' {
			l.emit(EqualToken, "==", 2)
			return defaultState
		}
		l.emit(AssignToken, "=", 1)
		return defaultState
	case '!':
		if next == '=' {
			l.emit(NotEqualToken, "!=", 2)
			return defaultState
		}
		l.emit(NotToken, "!", 1)
		return defaultState
	case '<':
		if next == '=' {
			l.emit(LessEqualToken, "<=", 2)
			return defaultState
		}
		l.emit(LessToken, "<", 1)
		return defaultState
	case '>':
		if next == '=' {
			l.emit(GreaterEqualToken, ">=", 2)
			return defaultState
		}
		l.emit(GreaterToken, ">", 1)
		return defaultState
	case '&':
		if next == '&' {
			l.emit(AndToken, "&&", 2)
			return defaultState
		}
		l.emit(BitAndToken, "&", 1)
		return defaultState
	case '|':
		if next == '|' {
			l.emit(OrToken, "||", 2)
			return defaultState
		}
		l.emit(BitOrToken, "|", 1)
		return defaultState
	case ':':
		if next == '=' {
			l.emit(CreateAndAssignToken, ":=", 2)
			return defaultState
		}
		l.emit(ColonToken, ":", 1)
		return defaultState
	case '+':
		if next == '=' {
			l.emit(PlusAssignToken, "+=", 2)
			return defaultState
		}
		l.emit(AddToken, "+", 1)
		return defaultState
	case '-':
		if next == '=' {
			l.emit(MinusAssignToken, "-=", 2)
			return defaultState
		}
		l.emit(SubtractToken, "-", 1)
		return defaultState
	case '*':
		l.emit(MultiplyToken, "*", 1)
		return defaultState
	case '/':
		l.emit(DivideToken, "/", 1)
		return defaultState
	case '%':
		l.emit(ModuloToken, "%", 1)
		return defaultState
	case '.':
		l.emit(MethodCallToken, ".", 1)
		return defaultState
	}

	// Keep compatibility with unrecognized non-ASCII or symbol tokens
	if strings.ContainsRune("", rune(ch)) {
		return defaultState
	}
	l.invalidToken("")
	return nil
}
