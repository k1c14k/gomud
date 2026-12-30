package parser

import (
	"fmt"
	"goMud/internal/gmsl/lexer"
)

// ParseError represents a syntax or parsing error encountered while parsing GMSL source.
type ParseError struct {
	Message string
	Token   *lexer.Token
	Err     error
}

func (e *ParseError) Error() string {
	switch {
	case e.Token != nil && e.Err != nil:
		return fmt.Sprintf("parse error: %s (token %s): %v", e.Message, e.Token.String(), e.Err)
	case e.Token != nil:
		return fmt.Sprintf("parse error: %s (got %s)", e.Message, e.Token.String())
	case e.Err != nil:
		return fmt.Sprintf("parse error: %s: %v", e.Message, e.Err)
	default:
		return fmt.Sprintf("parse error: %s", e.Message)
	}
}

func (e *ParseError) Unwrap() error {
	return e.Err
}

func newParseError(tok *lexer.Token, msg string) *ParseError {
	return &ParseError{Message: msg, Token: tok}
}

func newParseErrorWrap(tok *lexer.Token, msg string, err error) *ParseError {
	return &ParseError{Message: msg, Token: tok, Err: err}
}
