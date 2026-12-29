package expronaut

import (
	"context"
	"fmt"
	"maps"
	"strings"
)

// maxValueSize limits the size of a variable set by a script. Without it a few
// lines such as "s = s + s" are enough to use up all memory.
const maxValueSize = 1000000

// statement is a line of a script: an expression, or an assignment when it has a name.
type statement struct {
	name  Token
	value ASTNode
	start int // Byte offset of the first character
}

// Run evaluates a script of several lines and returns the value of the last one.
// A line is an expression, or an assignment such as "total = price * 3" that
// sets a variable for the lines below it. A # starts a comment.
//
//	price = 12.50 # per piece
//	total = price * 3
//	if(total > 30, total * 0.9, total)
//
// The whole script is parsed before the first line is evaluated. The variables
// passed with SetVariables can be used and replaced, the map itself is not changed.
func Run(ctx context.Context, script string) (any, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	statements, err := parseScript(script)
	if err != nil {
		return nil, atLine(err, script, 0)
	}

	variables := map[string]any{}
	if given, ok := ctx.Value(ContextKey).(map[string]any); ok {
		maps.Copy(variables, given)
	}
	ctx = SetVariables(ctx, variables)

	var result any
	for _, s := range statements {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		result, err = s.value.Evaluate(ctx)
		if err != nil {
			return nil, atLine(err, script, s.start)
		}

		if s.name.Literal != "" {
			if remainingSize(result, maxValueSize) < 0 {
				err := newErrorAt(CodeValueTooLarge, s.name.Pos, s.name.Literal, "the value of %s is too large", s.name.Literal)
				return nil, atLine(err, script, s.start)
			}
			variables[s.name.Literal] = result
		}
	}

	return result, nil
}

func parseScript(script string) ([]statement, error) {
	lexer := NewLexer(script)
	lexer.script = true
	p := NewParser(lexer)

	if len(p.errors) > 0 {
		return nil, p.errors[0]
	}
	if p.isAtEnd() {
		return nil, newErrorAt(CodeEmptyExpression, 0, "", "script is empty")
	}

	var statements []statement
	for !p.isAtEnd() {
		statements = append(statements, p.statement())
	}
	if len(p.errors) > 0 {
		return nil, p.errors[0]
	}

	return statements, nil
}

// statement parses a line of a script, including the end of the line.
func (p *Parser) statement() statement {
	s := statement{start: p.peek().Pos}

	// There is always a next token, because the last one is the end of the input.
	if p.check(TokenTypeVariable) && p.tokens[p.current+1].Type == TokenTypeAssign {
		s.name = p.advance()
		p.advance()
		if strings.Contains(s.name.Literal, ".") {
			p.fail(newErrorAt(CodeInvalidAssignment, s.name.Pos, s.name.Literal, "%s can not be assigned a value, use a name without a dot", s.name.Literal))
			return s
		}
	}

	s.value = p.expression()

	switch {
	case p.isAtEnd() || p.match(TokenTypeNewline):
	case p.check(TokenTypeAssign):
		p.failAssign()
	default:
		p.fail(newErrorAt(CodeUnexpectedToken, p.peek().Pos, p.peek().Literal, "unexpected %s", describe(p.peek())))
	}

	return s
}

// failAssign records the error for an = in the wrong place, often meant as ==.
func (p *Parser) failAssign() {
	tok := p.peek()
	p.fail(newErrorAt(CodeInvalidAssignment, tok.Pos, tok.Literal, "unexpected %s, it can only follow a variable at the start of a line, use == to compare", describe(tok)))
}

// atLine adds the line to an error, start is used when the error has no position.
func atLine(err error, script string, start int) error {
	e, ok := err.(*Error)
	if ok && e.Offset >= 0 {
		start = e.Offset
	}

	line := 1 + strings.Count(script[:start], "\n")
	wrapped := fmt.Errorf("line %d: %w", line, err)
	if !ok {
		return wrapped
	}

	return &Error{Code: e.Code, Detail: e.Detail, Offset: e.Offset, Line: line, err: wrapped}
}

// remainingSize subtracts the size of a value from size, and stops as soon as
// the result is negative. An array inside an array counts every time it is used.
func remainingSize(value any, size int) int {
	switch v := value.(type) {
	case string:
		return size - len(v)
	case []any:
		size--
		for _, element := range v {
			if size < 0 {
				break
			}
			size = remainingSize(element, size)
		}
		return size
	}
	return size - 1
}
