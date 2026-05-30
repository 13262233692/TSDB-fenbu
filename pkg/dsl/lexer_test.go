package dsl

import (
	"testing"
)

func TestLexer_SimpleIdent(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []TokenType
	}{
		{
			name:  "simple metric",
			input: "CPU_USAGE",
			want:  []TokenType{TokenIdent, TokenEOF},
		},
		{
			name:  "uppercase keyword",
			input: "SUM",
			want:  []TokenType{TokenSum, TokenEOF},
		},
		{
			name:  "mixed case keyword",
			input: "sUm",
			want:  []TokenType{TokenSum, TokenEOF},
		},
		{
			name:  "number",
			input: "123.45",
			want:  []TokenType{TokenNumber, TokenEOF},
		},
		{
			name:  "duration",
			input: "5m",
			want:  []TokenType{TokenDuration, TokenEOF},
		},
		{
			name:  "duration hours",
			input: "2h",
			want:  []TokenType{TokenDuration, TokenEOF},
		},
		{
			name:  "string",
			input: `"hello"`,
			want:  []TokenType{TokenString, TokenEOF},
		},
		{
			name:  "parentheses",
			input: "()",
			want:  []TokenType{TokenLParen, TokenRParen, TokenEOF},
		},
		{
			name:  "braces",
			input: "{}",
			want:  []TokenType{TokenLBrace, TokenRBrace, TokenEOF},
		},
		{
			name:  "operators",
			input: "+-*/",
			want:  []TokenType{TokenPlus, TokenMinus, TokenMul, TokenDiv, TokenEOF},
		},
		{
			name:  "comparison",
			input: "=!=<<=>>=",
			want:  []TokenType{TokenEq, TokenNeq, TokenLt, TokenLte, TokenGt, TokenGte, TokenEOF},
		},
		{
			name:  "regex match",
			input: "=~",
			want:  []TokenType{TokenRegexMatch, TokenEOF},
		},
		{
			name:  "regex not match",
			input: "!~",
			want:  []TokenType{TokenRegexNotMatch, TokenEOF},
		},
		{
			name:  "comma and colon",
			input: ",:",
			want:  []TokenType{TokenComma, TokenColon, TokenEOF},
		},
		{
			name:  "keywords",
			input: "OVER GROUP BY WINDOW STEP AND OR",
			want: []TokenType{
				TokenOver, TokenGroup, TokenBy, TokenWindow, TokenStep, TokenAnd, TokenOr, TokenEOF,
			},
		},
		{
			name:  "complex expression",
			input: `CPU_USAGE{hostname="server1"}`,
			want: []TokenType{
				TokenIdent, TokenLBrace, TokenIdent, TokenEq, TokenString, TokenRBrace, TokenEOF,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := NewLexer(tt.input)
			got := l.Tokenize()

			if len(got) != len(tt.want) {
				t.Fatalf("token count mismatch: want %d, got %d, tokens: %v", len(tt.want), len(got), got)
			}

			for i, tok := range got {
				if tok.Type != tt.want[i] {
					if tok.Type == TokenError {
						t.Errorf("token %d: error %s", i, tok.Value)
					} else {
						t.Errorf("token %d: want %d, got %d (%s", i, tt.want[i], tok.Type, tok.Value)
					}
				}
			}
		})
	}
}

func TestLexer_Values(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantType TokenType
		wantVal  string
	}{
		{name: "ident value", input: "CPU_USAGE", wantType: TokenIdent, wantVal: "CPU_USAGE"},
		{name: "number value", input: "123.45", wantType: TokenNumber, wantVal: "123.45"},
		{name: "duration value", input: "5m", wantType: TokenDuration, wantVal: "5m"},
		{name: "string value", input: `"hello world"`, wantType: TokenString, wantVal: "hello world"},
		{name: "keyword lower", input: "sum", wantType: TokenSum, wantVal: "sum"},
		{name: "keyword upper", input: "SUM", wantType: TokenSum, wantVal: "sum"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := NewLexer(tt.input)
			tok := l.NextToken()
			if tok.Type != tt.wantType {
				t.Errorf("want type %d, got %d", tt.wantType, tok.Type)
			}
			if tok.Value != tt.wantVal {
				t.Errorf("want value %q, got %q", tt.wantVal, tok.Value)
			}
		})
	}
}

func TestLexer_ErrorCases(t *testing.T) {
	l := NewLexer(`!`)
	tok := l.NextToken()
	if tok.Type != TokenError {
		t.Error("expected error token for '!'")
	}
}
