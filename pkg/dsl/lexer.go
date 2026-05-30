package dsl

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type Lexer struct {
	input string
	pos   int
	line  int
	col   int
}

func NewLexer(input string) *Lexer {
	return &Lexer{
		input: strings.TrimSpace(input),
		pos:   0,
		line:  1,
		col:   1,
	}
}

func (l *Lexer) NextToken() Token {
	l.skipWhitespace()

	if l.pos >= len(l.input) {
		return Token{Type: TokenEOF, Pos: Pos{Line: l.line, Col: l.col}}
	}

	ch := l.peek()

	switch {
	case isLetter(ch):
		return l.scanIdentOrKeyword()
	case isDigit(ch):
		return l.scanNumberOrDuration()
	case ch == '"':
		return l.scanString()
	case ch == '(':
		l.advance()
		return Token{Type: TokenLParen, Value: "(", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == ')':
		l.advance()
		return Token{Type: TokenRParen, Value: ")", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == '{':
		l.advance()
		return Token{Type: TokenLBrace, Value: "{", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == '}':
		l.advance()
		return Token{Type: TokenRBrace, Value: "}", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == ':':
		l.advance()
		return Token{Type: TokenColon, Value: ":", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == ',':
		l.advance()
		return Token{Type: TokenComma, Value: ",", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == '+':
		l.advance()
		return Token{Type: TokenPlus, Value: "+", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == '-':
		l.advance()
		return Token{Type: TokenMinus, Value: "-", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == '*':
		l.advance()
		return Token{Type: TokenMul, Value: "*", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == '/':
		l.advance()
		return Token{Type: TokenDiv, Value: "/", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == '=':
		l.advance()
		if l.peek() == '=' {
			l.advance()
			return Token{Type: TokenEq, Value: "==", Pos: Pos{Line: l.line, Col: l.col - 2}}
		}
		if l.peek() == '~' {
			l.advance()
			return Token{Type: TokenRegexMatch, Value: "=~", Pos: Pos{Line: l.line, Col: l.col - 2}}
		}
		return Token{Type: TokenEq, Value: "=", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == '!':
		l.advance()
		if l.peek() == '=' {
			l.advance()
			return Token{Type: TokenNeq, Value: "!=", Pos: Pos{Line: l.line, Col: l.col - 2}}
		}
		if l.peek() == '~' {
			l.advance()
			return Token{Type: TokenRegexNotMatch, Value: "!~", Pos: Pos{Line: l.line, Col: l.col - 2}}
		}
		return Token{Type: TokenError, Value: "unexpected character: !", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == '<':
		l.advance()
		if l.peek() == '=' {
			l.advance()
			return Token{Type: TokenLte, Value: "<=", Pos: Pos{Line: l.line, Col: l.col - 2}}
		}
		return Token{Type: TokenLt, Value: "<", Pos: Pos{Line: l.line, Col: l.col - 1}}
	case ch == '>':
		l.advance()
		if l.peek() == '=' {
			l.advance()
			return Token{Type: TokenGte, Value: ">=", Pos: Pos{Line: l.line, Col: l.col - 2}}
		}
		return Token{Type: TokenGt, Value: ">", Pos: Pos{Line: l.line, Col: l.col - 1}}
	default:
		pos := Pos{Line: l.line, Col: l.col}
		l.advance()
		return Token{Type: TokenError, Value: "unexpected character: " + string(ch), Pos: pos}
	}
}

func (l *Lexer) Tokenize() []Token {
	var tokens []Token
	for {
		tok := l.NextToken()
		tokens = append(tokens, tok)
		if tok.Type == TokenEOF || tok.Type == TokenError {
			break
		}
	}
	return tokens
}

func (l *Lexer) peek() rune {
	if l.pos >= len(l.input) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.input[l.pos:])
	return r
}

func (l *Lexer) advance() {
	if l.pos < len(l.input) {
		_, size := utf8.DecodeRuneInString(l.input[l.pos:])
		if l.input[l.pos] == '\n' {
			l.line++
			l.col = 1
		} else {
			l.col++
		}
		l.pos += size
	}
}

func (l *Lexer) skipWhitespace() {
	for l.pos < len(l.input) {
		ch := l.peek()
		if unicode.IsSpace(ch) {
			l.advance()
		} else {
			break
		}
	}
}

func (l *Lexer) scanIdentOrKeyword() Token {
	startPos := Pos{Line: l.line, Col: l.col}
	var buf strings.Builder

	for l.pos < len(l.input) {
		ch := l.peek()
		if isLetter(ch) || isDigit(ch) || ch == '_' {
			buf.WriteRune(ch)
			l.advance()
		} else {
			break
		}
	}

	value := buf.String()

	if tokType, ok := LookupKeyword(strings.ToLower(value)); ok {
		return Token{Type: tokType, Value: strings.ToLower(value), Pos: startPos}
	}

	return Token{Type: TokenIdent, Value: value, Pos: startPos}
}

func (l *Lexer) scanNumberOrDuration() Token {
	startPos := Pos{Line: l.line, Col: l.col}
	var buf strings.Builder

	for l.pos < len(l.input) {
		ch := l.peek()
		if isDigit(ch) || ch == '.' {
			buf.WriteRune(ch)
			l.advance()
		} else {
			break
		}
	}

	if l.pos < len(l.input) && isDurationSuffix(l.peek()) {
		buf.WriteRune(l.peek())
		l.advance()
		return Token{Type: TokenDuration, Value: buf.String(), Pos: startPos}
	}

	return Token{Type: TokenNumber, Value: buf.String(), Pos: startPos}
}

func (l *Lexer) scanString() Token {
	startPos := Pos{Line: l.line, Col: l.col}
	l.advance()

	var buf strings.Builder

	for l.pos < len(l.input) {
		ch := l.peek()
		if ch == '"' {
			l.advance()
			break
		}
		if ch == '\\' {
			l.advance()
			if l.pos < len(l.input) {
				buf.WriteRune(l.peek())
				l.advance()
			}
			continue
		}
		buf.WriteRune(ch)
		l.advance()
	}

	return Token{Type: TokenString, Value: buf.String(), Pos: startPos}
}

func isLetter(ch rune) bool {
	return unicode.IsLetter(ch)
}

func isDigit(ch rune) bool {
	return unicode.IsDigit(ch)
}

func isDurationSuffix(ch rune) bool {
	switch ch {
	case 's', 'm', 'h', 'd', 'w', 'y':
		return true
	}
	return false
}
