package expronaut

import (
	"fmt"
	"unicode/utf8"
)

type TokenType string

const (
	TokenTypeEOF                TokenType = "EOF"
	TokenTypeIllegal            TokenType = "ILLEGAL"
	TokenTypeParenLeft          TokenType = "PAREN_LEFT"
	TokenTypeParenRight         TokenType = "PAREN_RIGHT"
	TokenTypeInt                TokenType = "INT"
	TokenTypeFloat              TokenType = "FLOAT"
	TokenTypeString             TokenType = "STRING"
	TokenTypeVariable           TokenType = "VARIABLE"
	TokenTypeFunction           TokenType = "FUNCTION"
	TokenTypeArray              TokenType = "ARRAY"
	TokenTypeArrayStart         TokenType = "ARRAY_START"
	TokenTypeArrayEnd           TokenType = "ARRAY_END"
	TokenTypeComma              TokenType = "COMMA"
	TokenTypeColon              TokenType = "COLON"
	TokenTypeAnd                TokenType = "AND"
	TokenTypeOr                 TokenType = "OR"
	TokenTypePlus               TokenType = "PLUS"
	TokenTypeMinus              TokenType = "MINUS"
	TokenTypeMultiply           TokenType = "MULTIPLY"
	TokenTypeDivide             TokenType = "DIVIDE"
	TokenTypeDivideInteger      TokenType = "DIVIDE_INTEGER"
	TokenTypeModulo             TokenType = "MODULO"
	TokenTypeEqual              TokenType = "EQUAL"
	TokenTypeNotEqual           TokenType = "NOT_EQUAL"
	TokenTypeLessThan           TokenType = "LESS_THAN"
	TokenTypeGreaterThan        TokenType = "GREATER_THAN"
	TokenTypeLessThanOrEqual    TokenType = "LESS_THAN_OR_EQUAL"
	TokenTypeGreaterThanOrEqual TokenType = "GREATER_THAN_OR_EQUAL"
	TokenTypeBool               TokenType = "BOOL"
	TokenTypeExponent           TokenType = "EXPONENT"
	TokenTypeLeftShift          TokenType = "LEFT_SHIFT"
	TokenTypeRightShift         TokenType = "RIGHT_SHIFT"
	TokenTypeAssign             TokenType = "ASSIGN"  // only in scripts
	TokenTypeNewline            TokenType = "NEWLINE" // only in scripts, ends a statement
)

func TokenGoTemplate(tok TokenType) string {
	switch tok {
	case TokenTypeAnd:
		return "and"
	case TokenTypeOr:
		return "or"
	case TokenTypeEqual:
		return "eq"
	case TokenTypeNotEqual:
		return "ne"
	case TokenTypeLessThan:
		return "lt"
	case TokenTypeGreaterThan:
		return "gt"
	case TokenTypeLessThanOrEqual:
		return "le"
	case TokenTypeGreaterThanOrEqual:
		return "ge"
	case TokenTypePlus:
		return "add"
	case TokenTypeMinus:
		return "sub"
	case TokenTypeMultiply:
		return "mul"
	case TokenTypeDivide:
		return "div"
	case TokenTypeModulo:
		return "mod"
	default:
		return string(tok)
	}
}

type Token struct {
	Type    TokenType // The type of token, indicating its role (e.g., operator, number, parenthesis)
	Literal string    // The actual text that the token represents (e.g., "123", "+", "(")
	Pos     int       // Byte offset of the first character of the token in the input
}

type Lexer struct {
	input        string
	position     int  // Current position in input (points to current char)
	readPosition int  // Current reading position in input (after current char)
	ch           byte // Current char under examination
	previous     TokenType
	errors       []error

	script bool // Read a script: lines, assignments and comments
	depth  int  // Number of open brackets, a line does not end inside them
	end    int  // End of the previous token
}

func NewLexer(input string) *Lexer {
	l := &Lexer{input: input, errors: []error{}}
	l.readChar() // Initialize the first character
	return l
}

func (l *Lexer) readChar() {
	if l.readPosition >= len(l.input) {
		l.ch = 0 // ASCII code for "NUL" character signifies end of input
	} else {
		l.ch = l.input[l.readPosition]
	}
	l.position = l.readPosition
	l.readPosition += 1
}

// NextToken returns the next token of the input, or a token of type
// TokenTypeEOF when the end of the input is reached.
func (l *Lexer) NextToken() Token {
	l.skipWhitespace()

	pos := min(l.position, len(l.input))
	tok := l.scanToken()
	tok.Pos = pos
	if l.script && tok.Type == TokenTypeEOF {
		tok.Pos = l.end // report a missing value on the line it is missing from
	}
	l.previous = tok.Type
	l.end = min(l.position, len(l.input))

	switch tok.Type {
	case TokenTypeParenLeft, TokenTypeArrayStart:
		l.depth++
	case TokenTypeParenRight, TokenTypeArrayEnd:
		l.depth = max(l.depth-1, 0)
	}

	return tok
}

// afterOperand reports whether the previous token ends an operand, in which
// case a following '-' is a subtraction and not the sign of a number.
func (l *Lexer) afterOperand() bool {
	switch l.previous {
	case TokenTypeInt, TokenTypeFloat, TokenTypeString, TokenTypeBool,
		TokenTypeVariable, TokenTypeParenRight, TokenTypeArrayEnd:
		return true
	}
	return false
}

// illegalToken records an error for the character at the current position and
// returns it as an illegal token. The last byte of the character is left to be
// consumed by the caller.
func (l *Lexer) illegalToken() Token {
	pos := l.position
	_, size := utf8.DecodeRuneInString(l.input[pos:])
	for i := 1; i < size; i++ {
		l.readChar()
	}

	literal := l.input[pos : pos+size]
	l.errors = append(l.errors, newErrorAt(CodeUnexpectedCharacter, pos, literal, "unexpected character %q at offset %d", literal, pos))

	return Token{Type: TokenTypeIllegal, Literal: literal}
}

func (l *Lexer) scanToken() Token {
	var tok Token

	switch l.ch {
	case '(':
		tok = newToken(TokenTypeParenLeft, l.ch)
	case ')':
		tok = newToken(TokenTypeParenRight, l.ch)
	case '+':
		tok = newToken(TokenTypePlus, l.ch)
	case '-':
		if isDigit(l.peekChar()) && !l.afterOperand() {
			return l.readNumber(true)
		}
		tok = newToken(TokenTypeMinus, l.ch)
	case '*':
		if l.peekChar() == '*' {
			ch := l.ch
			l.readChar()
			literal := string(ch) + string(l.ch)
			tok = Token{Type: TokenTypeExponent, Literal: literal}
		} else {
			tok = newToken(TokenTypeMultiply, l.ch)
		}
	case '^':
		tok = newToken(TokenTypeExponent, l.ch)
	case '/':
		if l.peekChar() == '/' {
			ch := l.ch
			l.readChar()
			literal := string(ch) + string(l.ch)
			tok = Token{Type: TokenTypeDivideInteger, Literal: literal}
		} else {
			tok = newToken(TokenTypeDivide, l.ch)
		}
	case '%':
		tok = newToken(TokenTypeModulo, l.ch)
	case ',':
		tok = newToken(TokenTypeComma, l.ch)
	case ':':
		tok = newToken(TokenTypeColon, l.ch)
	case '[':
		tok = newToken(TokenTypeArrayStart, l.ch)
	case ']':
		tok = newToken(TokenTypeArrayEnd, l.ch)
	case '<':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			literal := string(ch) + string(l.ch)
			tok = Token{Type: TokenTypeLessThanOrEqual, Literal: literal}
		} else if l.peekChar() == '<' {
			ch := l.ch
			l.readChar()
			literal := string(ch) + string(l.ch)
			tok = Token{Type: TokenTypeLeftShift, Literal: literal}
		} else {
			tok = newToken(TokenTypeLessThan, l.ch)
		}
	case '>':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			literal := string(ch) + string(l.ch)
			tok = Token{Type: TokenTypeGreaterThanOrEqual, Literal: literal}
		} else if l.peekChar() == '>' {
			ch := l.ch
			l.readChar()
			literal := string(ch) + string(l.ch)
			tok = Token{Type: TokenTypeRightShift, Literal: literal}
		} else {
			tok = newToken(TokenTypeGreaterThan, l.ch)
		}
	case '=':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			literal := string(ch) + string(l.ch)
			tok = Token{Type: TokenTypeEqual, Literal: literal}
		} else if l.script {
			tok = newToken(TokenTypeAssign, l.ch)
		} else {
			tok = l.illegalToken()
		}
	case '!':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			literal := string(ch) + string(l.ch)
			tok = Token{Type: TokenTypeNotEqual, Literal: literal}
		} else {
			tok = l.illegalToken()
		}
	case '\n':
		tok.Type = TokenTypeNewline // other newlines are skipped as whitespace
	case '"', '\'', '`':
		tok = l.readString()
	case '&':
		if l.peekChar() == '&' {
			ch := l.ch
			l.readChar()
			literal := string(ch) + string(l.ch)
			tok = Token{Type: TokenTypeAnd, Literal: literal}
		} else {
			tok = l.illegalToken()
		}
	case '|':
		if l.peekChar() == '|' {
			ch := l.ch
			l.readChar()
			literal := string(ch) + string(l.ch)
			tok = Token{Type: TokenTypeOr, Literal: literal}
		} else {
			tok = l.illegalToken()
		}
	case 0:
		if l.position < len(l.input) {
			// A NUL character in the input is not the end of the input.
			tok = l.illegalToken()
			break
		}
		tok.Type = TokenTypeEOF
		tok.Literal = ""
	default:
		if isLetter(l.ch) {
			identifier, iType := l.readIdentifier()

			switch iType {
			case identifierTypeFunction:
				tok.Type = TokenTypeFunction
				tok.Literal = identifier
				// The '(' character will be processed in the next iteration of NextToken
				return tok
			case identifierTypeArray:
				tok.Type = TokenTypeArray
				tok.Literal = identifier
				// The '[' character will be processed in the next iteration of NextToken
				return tok
			case identifierTypeVariable:
				tok.Type = TokenTypeVariable
				tok.Literal = identifier
				return tok
			case identifierTypeBool:
				tok.Type = TokenTypeBool
				tok.Literal = identifier
				return tok
			default:
				fmt.Println("Unknown identifier type")
			}
		} else if isDigit(l.ch) {
			return l.readNumber(false)
		} else {
			tok = l.illegalToken()
		}
	}

	l.readChar()

	return tok
}

// newToken is a helper function to create a new Token.
func newToken(tokenType TokenType, ch byte) Token {
	return Token{Type: tokenType, Literal: string(ch)}
}

// peekChar looks at the next character without moving the current position.
func (l *Lexer) peekChar() byte {
	if l.readPosition >= len(l.input) {
		return 0
	} else {
		return l.input[l.readPosition]
	}
}

func (l *Lexer) peek2Char() byte {
	if l.readPosition+1 >= len(l.input) {
		return 0
	} else {
		return l.input[l.readPosition+1]
	}
}

func (l *Lexer) skipWhitespace() {
	for {
		switch {
		case l.ch == '\n' && l.endsStatement():
			return
		case l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r':
			l.readChar()
		case l.ch == '#' && l.script:
			for l.ch != '\n' && l.position < len(l.input) {
				l.readChar()
			}
		default:
			return
		}
	}
}

// endsStatement reports whether a newline at the current position ends a
// statement. It does not inside brackets or after an operator.
func (l *Lexer) endsStatement() bool {
	return l.script && l.depth == 0 && (l.afterOperand() || l.previous == TokenTypeAssign)
}

func isDigit(ch byte) bool {
	return '0' <= ch && ch <= '9'
}

func isLetter(ch byte) bool {
	return ('a' <= ch && ch <= 'z') || ('A' <= ch && ch <= 'Z') || ch == '_'
}

func (l *Lexer) readNumber(allowNegative bool) Token {
	position := l.position
	isFloat := false

	if allowNegative && l.ch == '-' {
		// Consume the negative sign
		l.readChar()
	}

	l.skipDigits()

	if l.ch == '.' {
		isFloat = true
		l.readChar()
		l.skipDigits()
	}

	if l.ch == 'e' || l.ch == 'E' {
		// Only an exponent when it is followed by digits, optionally signed.
		next := l.peekChar()
		signed := next == '+' || next == '-'
		if isDigit(next) || (signed && isDigit(l.peek2Char())) {
			isFloat = true
			l.readChar()
			if signed {
				l.readChar()
			}
			l.skipDigits()
		}
	}

	literal := l.input[position:l.position]
	if isFloat {
		return Token{Type: TokenTypeFloat, Literal: literal}
	}
	return Token{Type: TokenTypeInt, Literal: literal}
}

func (l *Lexer) skipDigits() {
	for isDigit(l.ch) {
		l.readChar()
	}
}

type identifierType string

const (
	identifierTypeVariable identifierType = "variable"
	identifierTypeFunction identifierType = "function"
	identifierTypeArray    identifierType = "array"
	identifierTypeBool     identifierType = "bool"
)

func (l *Lexer) readIdentifier() (string, identifierType) {
	startPosition := l.position
	returnType := identifierTypeVariable

	for isLetter(l.peekChar()) || isDigit(l.peekChar()) || l.peekChar() == '_' || l.peekChar() == '.' {
		l.readChar()
	}

	if l.peekChar() == '[' {
		returnType = identifierTypeArray
	} else if l.peekChar() == '(' {
		returnType = identifierTypeFunction
	}

	l.readChar()

	ident := l.input[startPosition:l.position]
	if ident == "true" || ident == "false" {
		return ident, identifierTypeBool
	}

	return ident, returnType
}

// readString reads a string literal up to the quote character it was opened with.
// The closing quote is left to be consumed by the caller.
func (l *Lexer) readString() Token {
	quote := l.ch
	start := l.position // Position of the opening quote
	for {
		l.readChar()
		if l.position >= len(l.input) {
			l.errors = append(l.errors, newErrorAt(CodeUnterminatedString, start, "", "unterminated string at offset %d", start))
			return Token{Type: TokenTypeIllegal, Literal: l.input[start:]}
		}
		if l.ch == quote {
			return Token{Type: TokenTypeString, Literal: l.input[start+1 : l.position]}
		}
	}
}
