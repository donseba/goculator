package expronaut

import (
	"errors"
	"fmt"
)

// ErrorCode identifies the kind of an error, for example to show a translated message.
type ErrorCode string

const (
	// Errors in the syntax of an expression.
	CodeEmptyExpression     ErrorCode = "empty_expression"
	CodeUnexpectedCharacter ErrorCode = "unexpected_character" // Detail is the character
	CodeUnterminatedString  ErrorCode = "unterminated_string"
	CodeNumberOutOfRange    ErrorCode = "number_out_of_range" // Detail is the number
	CodeMissingValue        ErrorCode = "missing_value"       // Detail is what was found instead, empty at the end
	CodeMissingBracket      ErrorCode = "missing_bracket"     // Detail is the missing bracket
	CodeUnexpectedToken     ErrorCode = "unexpected_token"    // Detail is the token
	CodeInvalidRange        ErrorCode = "invalid_range"       // Detail is the range
	CodeRangeTooLarge       ErrorCode = "range_too_large"     // Detail is the range
	CodeTooDeep             ErrorCode = "too_deep"
	CodeInvalidAssignment   ErrorCode = "invalid_assignment" // Detail is the = or the name that can not be assigned

	// Errors while evaluating an expression. Unless stated otherwise,
	// Detail is the function or operator that failed.
	CodeUnknownVariable ErrorCode = "unknown_variable" // Detail is the variable
	CodeUnknownFunction ErrorCode = "unknown_function" // Detail is the function
	CodeDivisionByZero  ErrorCode = "division_by_zero"
	CodeArgumentCount   ErrorCode = "argument_count"
	CodeArgumentType    ErrorCode = "argument_type"
	CodeArgumentValue   ErrorCode = "argument_value"
	CodeNotEnoughValues ErrorCode = "not_enough_values" // a list has too few values, such as the mean of nothing
	CodeNotBoolean      ErrorCode = "not_boolean"
	CodeValueTooLarge   ErrorCode = "value_too_large" // Detail is the variable
)

// Error is an error in an expression. Use errors.As to get it from the error
// returned by Evaluate or Run. Errors of custom functions are returned as they are,
// Run only adds the line to them.
type Error struct {
	Code   ErrorCode
	Detail string // The part of the expression it is about, can be empty
	Offset int    // Byte offset in the expression or script, -1 when it is not known
	Line   int    // Line in the script, starting at 1. Always 0 for a single expression

	err error
}

// Error returns the message in English.
func (e *Error) Error() string {
	if e.err == nil {
		return string(e.Code)
	}
	return e.err.Error()
}

// Unwrap returns the underlying error, if there is one.
func (e *Error) Unwrap() error {
	return errors.Unwrap(e.err)
}

func newError(code ErrorCode, format string, args ...any) error {
	return &Error{Code: code, Offset: -1, err: fmt.Errorf(format, args...)}
}

func newErrorAt(code ErrorCode, offset int, detail string, format string, args ...any) error {
	return &Error{Code: code, Detail: detail, Offset: offset, err: fmt.Errorf(format, args...)}
}

// locate adds the token to an error that has no position yet.
func locate(err error, tok Token) error {
	e, ok := err.(*Error)
	if !ok || e.Offset >= 0 || tok.Type == "" {
		return err
	}

	located := *e
	located.Offset = tok.Pos
	if located.Detail == "" {
		located.Detail = tok.Literal
	}

	return &located
}

// nestedError is the error for an expression evaluated inside a function. The
// offset is left out, because it is not an offset in the outer expression.
func nestedError(expr string, err error) error {
	var inner *Error
	if !errors.As(err, &inner) {
		return fmt.Errorf("error evaluating expression '%s': %w", expr, err)
	}

	return &Error{
		Code:   inner.Code,
		Detail: inner.Detail,
		Offset: -1,
		err:    fmt.Errorf("error evaluating expression '%s': %w", expr, err),
	}
}
