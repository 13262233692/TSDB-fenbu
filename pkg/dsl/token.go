package dsl

type TokenType int

const (
	TokenEOF TokenType = iota
	TokenError

	TokenIdent
	TokenNumber
	TokenString
	TokenDuration

	TokenLParen
	TokenRParen
	TokenLBrace
	TokenRBrace
	TokenColon
	TokenComma

	TokenPlus
	TokenMinus
	TokenMul
	TokenDiv

	TokenEq
	TokenNeq
	TokenLt
	TokenGt
	TokenLte
	TokenGte
	TokenRegexMatch
	TokenRegexNotMatch

	TokenSum
	TokenAvg
	TokenCount
	TokenMin
	TokenMax
	TokenRate
	TokenTopK
	TokenBottomK
	TokenQuantile
	TokenDerivative
	TokenIncrease
	TokenIrate
	TokenResample
	TokenPredictLinear
	TokenStddev
	TokenStdvar
	TokenAbs
	TokenCeil
	TokenFloor
	TokenRound
	TokenClamp
	TokenClampMax
	TokenClampMin
	TokenLog2
	TokenLog10
	TokenLn
	TokenExp
	TokenSqrt
	TokenTime
	TokenHistogramQuantile

	TokenOver
	TokenGroup
	TokenBy
	TokenWithout
	TokenWindow
	TokenStep

	TokenAnd
	TokenOr
)

type Token struct {
	Type  TokenType
	Value string
	Pos   Pos
}

type Pos struct {
	Line int
	Col  int
}

func (t Token) String() string {
	switch t.Type {
	case TokenEOF:
		return "EOF"
	case TokenError:
		return "ERROR: " + t.Value
	default:
		return t.Value
	}
}

var keywords = map[string]TokenType{
	"sum":                TokenSum,
	"avg":                TokenAvg,
	"count":              TokenCount,
	"min":                TokenMin,
	"max":                TokenMax,
	"rate":               TokenRate,
	"topk":               TokenTopK,
	"bottomk":            TokenBottomK,
	"quantile":           TokenQuantile,
	"derivative":         TokenDerivative,
	"increase":           TokenIncrease,
	"irate":              TokenIrate,
	"resample":           TokenResample,
	"predict_linear":     TokenPredictLinear,
	"stddev":             TokenStddev,
	"stdvar":             TokenStdvar,
	"abs":                TokenAbs,
	"ceil":               TokenCeil,
	"floor":              TokenFloor,
	"round":              TokenRound,
	"clamp":              TokenClamp,
	"clamp_max":          TokenClampMax,
	"clamp_min":          TokenClampMin,
	"log2":               TokenLog2,
	"log10":              TokenLog10,
	"ln":                 TokenLn,
	"exp":                TokenExp,
	"sqrt":               TokenSqrt,
	"time":               TokenTime,
	"histogram_quantile": TokenHistogramQuantile,
	"over":               TokenOver,
	"group":              TokenGroup,
	"by":                 TokenBy,
	"without":            TokenWithout,
	"window":             TokenWindow,
	"step":               TokenStep,
	"and":                TokenAnd,
	"or":                 TokenOr,
}

func LookupKeyword(ident string) (TokenType, bool) {
	tok, ok := keywords[ident]
	return tok, ok
}
