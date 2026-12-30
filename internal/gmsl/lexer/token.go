package lexer

import "bytes"

type TokenType int

// TokenType constants represent the various lexical tokens recognized by the parser.
const (
	// InvalidToken indicates a meaningless or unrecognized sequence of characters
	InvalidToken TokenType = iota
	// EofToken signifies the end of the input file or string
	EofToken
	// ImportToken represents the "import" keyword
	ImportToken
	// FuncToken represents the "func" keyword
	FuncToken
	// IdentifierToken represents a user-defined name for variables, functions, etc.
	IdentifierToken
	// ContextToken represents a special context name (e.g., player, room, item, npc, world, self)
	ContextToken
	// OpenParenToken represents an opening parenthesis "("
	OpenParenToken
	// CloseParenToken represents a closing parenthesis ")"
	CloseParenToken
	// OpenBraceToken represents an opening brace "{"
	OpenBraceToken
	// CloseBraceToken represents a closing brace "}"
	CloseBraceToken
	// OpenBracketToken represents an opening bracket "["
	OpenBracketToken
	// CloseBracketToken represents a closing bracket "]"
	CloseBracketToken
	// CommaToken represents a comma ","
	CommaToken
	// ColonToken represents a colon ":"
	ColonToken
	// SemicolonToken represents a semicolon ";"
	SemicolonToken
	// StringToken represents a string literal enclosed in double quotes
	StringToken
	// NumericToken represents a numeric literal
	NumericToken
	// AddToken represents the addition operator "+"
	AddToken
	// SubtractToken represents the subtraction operator "-"
	SubtractToken
	// MultiplyToken represents the multiplication operator "*"
	MultiplyToken
	// DivideToken represents the division operator "/"
	DivideToken
	// ModuloToken represents the modulo operator "%"
	ModuloToken
	// MethodCallToken represents the method/field access operator "."
	MethodCallToken
	// TypeToken represents a built-in type name (e.g., int, string, bool)
	TypeToken
	// IfToken represents the "if" keyword
	IfToken
	// ElseToken represents the "else" keyword
	ElseToken
	// ForToken represents the "for" keyword
	ForToken
	// WhileToken represents the "while" keyword
	WhileToken
	// BreakToken represents the "break" keyword
	BreakToken
	// ContinueToken represents the "continue" keyword
	ContinueToken
	// TrueToken represents the "true" literal
	TrueToken
	// FalseToken represents the "false" literal
	FalseToken
	// NilToken represents the "nil" literal
	NilToken
	// EqualToken represents the equality operator "=="
	EqualToken
	// NotEqualToken represents the inequality operator "!="
	NotEqualToken
	// LessToken represents the less-than operator "<"
	LessToken
	// LessEqualToken represents the less-than-or-equal operator "<="
	LessEqualToken
	// GreaterToken represents the greater-than operator ">"
	GreaterToken
	// GreaterEqualToken represents the greater-than-or-equal operator ">="
	GreaterEqualToken
	// AndToken represents logical AND "&&"
	AndToken
	// OrToken represents logical OR "||"
	OrToken
	// NotToken represents logical NOT "!"
	NotToken
	// BitOrToken represents bitwise OR "|"
	BitOrToken
	// BitAndToken represents bitwise AND "&"
	BitAndToken
	// AssignToken represents the assignment operator "="
	AssignToken
	// CreateAndAssignToken represents the short variable declaration operator ":="
	CreateAndAssignToken
	// PlusAssignToken represents "+="
	PlusAssignToken
	// MinusAssignToken represents "-="
	MinusAssignToken
	// VarToken represents the "var" keyword
	VarToken
	// ReturnToken represents the "return" keyword
	ReturnToken
)

var tokenNames = map[TokenType]string{
	InvalidToken:         "InvalidToken",
	EofToken:             "EofToken",
	ImportToken:          "ImportToken",
	FuncToken:            "FuncToken",
	IdentifierToken:      "IdentifierToken",
	ContextToken:         "ContextToken",
	OpenParenToken:       "OpenParenToken",
	CloseParenToken:      "CloseParenToken",
	OpenBraceToken:       "OpenBraceToken",
	CloseBraceToken:      "CloseBraceToken",
	OpenBracketToken:     "OpenBracketToken",
	CloseBracketToken:    "CloseBracketToken",
	CommaToken:           "CommaToken",
	ColonToken:           "ColonToken",
	SemicolonToken:       "SemicolonToken",
	StringToken:          "StringToken",
	NumericToken:         "NumericToken",
	AddToken:             "AddToken",
	SubtractToken:        "SubtractToken",
	MultiplyToken:        "MultiplyToken",
	DivideToken:          "DivideToken",
	ModuloToken:          "ModuloToken",
	MethodCallToken:      "MethodCallToken",
	TypeToken:            "TypeToken",
	IfToken:              "IfToken",
	ElseToken:            "ElseToken",
	ForToken:             "ForToken",
	WhileToken:           "WhileToken",
	BreakToken:           "BreakToken",
	ContinueToken:        "ContinueToken",
	TrueToken:            "TrueToken",
	FalseToken:           "FalseToken",
	NilToken:             "NilToken",
	EqualToken:           "EqualToken",
	NotEqualToken:        "NotEqualToken",
	LessToken:            "LessToken",
	LessEqualToken:       "LessEqualToken",
	GreaterToken:         "GreaterToken",
	GreaterEqualToken:    "GreaterEqualToken",
	AndToken:             "AndToken",
	OrToken:              "OrToken",
	NotToken:             "NotToken",
	BitOrToken:           "BitOrToken",
	BitAndToken:          "BitAndToken",
	AssignToken:          "AssignToken",
	CreateAndAssignToken: "CreateAndAssignToken",
	PlusAssignToken:      "PlusAssignToken",
	MinusAssignToken:     "MinusAssignToken",
	VarToken:             "VarToken",
	ReturnToken:          "ReturnToken",
}

func (t TokenType) String() string {
	return tokenNames[t]
}

type Token struct {
	Typ      TokenType
	rawValue string
	Line     int
	Col      int
}

func (t *Token) String() string {
	return tokenNames[t.Typ] + " " + t.rawValue
}

func (t *Token) GetRawValue() string {
	return t.rawValue
}

func (t *Token) GetValueString() (string, error) {
	buffer := bytes.NewBufferString("")
	reader := bytes.NewReader([]byte(t.rawValue))
	for {
		b, err := reader.ReadByte()
		if err != nil {
			break
		}
		switch b {
		case '\\':
			b, err = reader.ReadByte()
			if err != nil {
				return "", err
			}
			switch b {
			case 'n':
				buffer.WriteByte('\n')
			case 't':
				buffer.WriteByte('\t')
			case 'r':
				buffer.WriteByte('\r')
			case '"':
				buffer.WriteByte('"')
			case '\\':
				buffer.WriteByte('\\')
			default:
				buffer.WriteByte(b)
			}
		default:
			buffer.WriteByte(b)
		}
	}
	return buffer.String(), nil
}
