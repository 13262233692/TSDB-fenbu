package dsl

import (
	"fmt"
	"strings"
)

type Parser struct {
	lexer *Lexer
	tok   Token
	peek  Token
}

func NewParser(input string) *Parser {
	l := NewLexer(input)
	p := &Parser{lexer: l}
	p.nextToken()
	p.nextToken()
	return p
}

func (p *Parser) nextToken() {
	p.tok = p.peek
	p.peek = p.lexer.NextToken()
}

func (p *Parser) expect(t TokenType) (Token, error) {
	if p.tok.Type != t {
		return Token{}, fmt.Errorf("expected %d, got %d (%q) at line %d, col %d",
			t, p.tok.Type, p.tok.Value, p.tok.Pos.Line, p.tok.Pos.Col)
	}
	tok := p.tok
	p.nextToken()
	return tok, nil
}

func (p *Parser) Parse() (*Query, error) {
	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}

	q := &Query{Expr: expr}

	if p.tok.Type == TokenOver {
		over, err := p.parseOverClause()
		if err != nil {
			return nil, err
		}
		q.Over = over
	}

	if p.tok.Type == TokenGroup {
		groupBy, err := p.parseGroupByClause()
		if err != nil {
			return nil, err
		}
		q.GroupBy = groupBy
	}

	if p.tok.Type != TokenEOF {
		return nil, fmt.Errorf("unexpected token %q at line %d, col %d",
			p.tok.Value, p.tok.Pos.Line, p.tok.Pos.Col)
	}

	return q, nil
}

func (p *Parser) parseExpr() (Expr, error) {
	return p.parseBinaryExpr(lowestPrec)
}

func (p *Parser) parseBinaryExpr(precedence int) (Expr, error) {
	lhs, err := p.parsePrimaryExpr()
	if err != nil {
		return nil, err
	}

	for {
		op, ok := p.binaryOpFromToken(p.tok.Type)
		if !ok || opPrecedence(op) < precedence {
			break
		}
		p.nextToken()
		rhs, err := p.parseBinaryExpr(opPrecedence(op) + 1)
		if err != nil {
			return nil, err
		}
		lhs = &BinaryExpr{Op: op, LHS: lhs, RHS: rhs}
	}

	return lhs, nil
}

func (p *Parser) parsePrimaryExpr() (Expr, error) {
	switch p.tok.Type {
	case TokenSum, TokenAvg, TokenCount, TokenMin, TokenMax, TokenTopK, TokenBottomK, TokenQuantile:
		return p.parseAggregationExpr()
	case TokenRate, TokenDerivative, TokenIncrease, TokenIrate,
		TokenResample, TokenPredictLinear, TokenStddev, TokenStdvar,
		TokenAbs, TokenCeil, TokenFloor, TokenRound,
		TokenClamp, TokenClampMax, TokenClampMin,
		TokenLog2, TokenLog10, TokenLn, TokenExp, TokenSqrt,
		TokenTime, TokenHistogramQuantile:
		return p.parseCallExpr()
	case TokenIdent:
		if p.peek.Type == TokenLParen {
			return p.parseCallExpr()
		}
		return p.parseVectorSelector()
	case TokenLParen:
		p.nextToken()
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenRParen); err != nil {
			return nil, err
		}
		return expr, nil
	case TokenNumber:
		val := p.tok.Value
		p.nextToken()
		return &NumberLiteral{Value: val}, nil
	case TokenDuration:
		val := p.tok.Value
		p.nextToken()
		return &NumberLiteral{Value: val}, nil
	default:
		return nil, fmt.Errorf("unexpected token %q at line %d, col %d",
			p.tok.Value, p.tok.Pos.Line, p.tok.Pos.Col)
	}
}

func (p *Parser) parseAggregationExpr() (Expr, error) {
	aggFunc, err := p.aggFuncFromToken(p.tok.Type)
	if err != nil {
		return nil, err
	}
	p.nextToken()

	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}

	var param Expr
	if aggFunc == AggTopK || aggFunc == AggBottomK || aggFunc == AggQuantile {
		param, err = p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenComma); err != nil {
			return nil, err
		}
	}

	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}

	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}

	return &AggregationExpr{Func: aggFunc, Expr: expr, Param: param}, nil
}

func (p *Parser) parseCallExpr() (Expr, error) {
	funcName := p.tok.Value
	funcType := p.funcTypeFromToken(p.tok.Type)
	p.nextToken()

	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}

	var args []Expr
	for p.tok.Type != TokenRParen && p.tok.Type != TokenEOF {
		arg, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		args = append(args, arg)

		if p.tok.Type == TokenComma {
			p.nextToken()
		}
	}

	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}

	return &CallExpr{
		Func: FunctionExpr{Name: funcName, FuncType: funcType},
		Args: args,
	}, nil
}

func (p *Parser) parseVectorSelector() (Expr, error) {
	name := p.tok.Value
	p.nextToken()

	if p.tok.Type == TokenLBrace {
		selector := &VectorSelector{Name: name}
		p.nextToken()
		matchers, err := p.parseLabelMatchers()
		if err != nil {
			return nil, err
		}
		selector.Matchers = matchers
		if _, err := p.expect(TokenRBrace); err != nil {
			return nil, err
		}
		return selector, nil
	}

	return &MetricExpr{Name: name}, nil
}

func (p *Parser) parseLabelMatchers() ([]*LabelMatcher, error) {
	var matchers []*LabelMatcher

	for p.tok.Type != TokenRBrace && p.tok.Type != TokenEOF {
		name := p.tok.Value
		if p.tok.Type != TokenIdent {
			return nil, fmt.Errorf("expected label name, got %q", p.tok.Value)
		}
		p.nextToken()

		var matchType MatchType
		switch p.tok.Type {
		case TokenEq:
			matchType = MatchEqual
		case TokenNeq:
			matchType = MatchNotEqual
		case TokenRegexMatch:
			matchType = MatchRegex
		case TokenRegexNotMatch:
			matchType = MatchNotRegex
		default:
			return nil, fmt.Errorf("expected matcher operator, got %q", p.tok.Value)
		}
		p.nextToken()

		value, err := p.expect(TokenString)
		if err != nil {
			return nil, err
		}

		matchers = append(matchers, &LabelMatcher{
			Type:  matchType,
			Name:  name,
			Value: value.Value,
		})

		if p.tok.Type == TokenComma {
			p.nextToken()
		}
	}

	return matchers, nil
}

func (p *Parser) parseOverClause() (*OverClause, error) {
	if _, err := p.expect(TokenOver); err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}

	over := &OverClause{}

	for p.tok.Type != TokenRParen && p.tok.Type != TokenEOF {
		if p.tok.Type == TokenWindow {
			p.nextToken()
			if _, err := p.expect(TokenColon); err != nil {
				return nil, err
			}
			duration, err := p.expect(TokenDuration)
			if err != nil {
				return nil, err
			}
			over.Window = duration.Value
		} else if p.tok.Type == TokenStep {
			p.nextToken()
			if _, err := p.expect(TokenColon); err != nil {
				return nil, err
			}
			duration, err := p.expect(TokenDuration)
			if err != nil {
				return nil, err
			}
			over.Step = duration.Value
		} else if p.tok.Type == TokenComma {
			p.nextToken()
		} else {
			return nil, fmt.Errorf("unexpected token %q in OVER clause", p.tok.Value)
		}
	}

	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}

	if over.Window == "" {
		return nil, fmt.Errorf("OVER clause requires window parameter")
	}

	return over, nil
}

func (p *Parser) parseGroupByClause() (*GroupByClause, error) {
	if _, err := p.expect(TokenGroup); err != nil {
		return nil, err
	}

	groupBy := &GroupByClause{}

	if p.tok.Type == TokenWithout {
		groupBy.Without = true
		p.nextToken()
	} else {
		if _, err := p.expect(TokenBy); err != nil {
			return nil, err
		}
	}

	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}

	for p.tok.Type != TokenRParen && p.tok.Type != TokenEOF {
		label, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		groupBy.Labels = append(groupBy.Labels, label.Value)

		if p.tok.Type == TokenComma {
			p.nextToken()
		}
	}

	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}

	return groupBy, nil
}

func (p *Parser) aggFuncFromToken(t TokenType) (AggFunc, error) {
	switch t {
	case TokenSum:
		return AggSum, nil
	case TokenAvg:
		return AggAvg, nil
	case TokenCount:
		return AggCount, nil
	case TokenMin:
		return AggMin, nil
	case TokenMax:
		return AggMax, nil
	case TokenTopK:
		return AggTopK, nil
	case TokenBottomK:
		return AggBottomK, nil
	case TokenQuantile:
		return AggQuantile, nil
	default:
		return 0, fmt.Errorf("not an aggregation function: %d", t)
	}
}

func (p *Parser) funcTypeFromToken(t TokenType) FuncType {
	switch t {
	case TokenRate:
		return FuncTypeRate
	case TokenDerivative:
		return FuncTypeDerivative
	case TokenIncrease:
		return FuncTypeIncrease
	case TokenIrate:
		return FuncTypeIrate
	case TokenResample:
		return FuncTypeResample
	case TokenPredictLinear:
		return FuncTypePredictLinear
	case TokenStddev:
		return FuncTypeStddev
	case TokenStdvar:
		return FuncTypeStdvar
	case TokenAbs:
		return FuncTypeAbs
	case TokenCeil:
		return FuncTypeCeil
	case TokenFloor:
		return FuncTypeFloor
	case TokenRound:
		return FuncTypeRound
	case TokenClamp:
		return FuncTypeClamp
	case TokenClampMax:
		return FuncTypeClampMax
	case TokenClampMin:
		return FuncTypeClampMin
	case TokenLog2:
		return FuncTypeLog2
	case TokenLog10:
		return FuncTypeLog10
	case TokenLn:
		return FuncTypeLn
	case TokenExp:
		return FuncTypeExp
	case TokenSqrt:
		return FuncTypeSqrt
	case TokenTime:
		return FuncTypeTime
	case TokenHistogramQuantile:
		return FuncTypeHistogramQuantile
	default:
		return FuncTypeGeneric
	}
}

const lowestPrec = 0

func opPrecedence(op BinaryOp) int {
	switch op {
	case BinaryOr:
		return 1
	case BinaryAnd:
		return 2
	case BinaryAdd, BinarySub:
		return 3
	case BinaryMul, BinaryDiv:
		return 4
	default:
		return 0
	}
}

func (p *Parser) binaryOpFromToken(t TokenType) (BinaryOp, bool) {
	switch t {
	case TokenPlus:
		return BinaryAdd, true
	case TokenMinus:
		return BinarySub, true
	case TokenMul:
		return BinaryMul, true
	case TokenDiv:
		return BinaryDiv, true
	case TokenAnd:
		return BinaryAnd, true
	case TokenOr:
		return BinaryOr, true
	default:
		return 0, false
	}
}

func Parse(input string) (*Query, error) {
	p := NewParser(input)
	return p.Parse()
}

func FormatAST(q *Query) string {
	var buf strings.Builder
	formatNode(&buf, q, 0)
	return buf.String()
}

func formatNode(buf *strings.Builder, n Node, indent int) {
	prefix := strings.Repeat("  ", indent)
	switch node := n.(type) {
	case *Query:
		buf.WriteString(prefix + "Query:\n")
		if node.Expr != nil {
			buf.WriteString(prefix + "  Expr:\n")
			formatNode(buf, node.Expr, indent+2)
		}
		if node.Over != nil {
			buf.WriteString(prefix + "  Over:\n")
			formatNode(buf, node.Over, indent+2)
		}
		if node.GroupBy != nil {
			buf.WriteString(prefix + "  GroupBy:\n")
			formatNode(buf, node.GroupBy, indent+2)
		}
	case *AggregationExpr:
		buf.WriteString(prefix + fmt.Sprintf("AggregationExpr[func=%s]:\n", node.Func))
		if node.Param != nil {
			buf.WriteString(prefix + "  Param:\n")
			formatNode(buf, node.Param, indent+2)
		}
		buf.WriteString(prefix + "  Expr:\n")
		formatNode(buf, node.Expr, indent+2)
	case *CallExpr:
		buf.WriteString(prefix + fmt.Sprintf("CallExpr[func=%s, type=%s]:\n", node.Func.Name, node.Func.FuncType))
		for i, arg := range node.Args {
			buf.WriteString(prefix + fmt.Sprintf("  Arg[%d]:\n", i))
			formatNode(buf, arg, indent+2)
		}
	case *BinaryExpr:
		buf.WriteString(prefix + fmt.Sprintf("BinaryExpr[op=%s]:\n", node.Op))
		buf.WriteString(prefix + "  LHS:\n")
		formatNode(buf, node.LHS, indent+2)
		buf.WriteString(prefix + "  RHS:\n")
		formatNode(buf, node.RHS, indent+2)
	case *VectorSelector:
		buf.WriteString(prefix + fmt.Sprintf("VectorSelector[name=%s", node.Name))
		if len(node.Matchers) > 0 {
			buf.WriteString(", matchers=[")
			for i, m := range node.Matchers {
				if i > 0 {
					buf.WriteString(", ")
				}
				buf.WriteString(m.String())
			}
			buf.WriteString("]")
		}
		buf.WriteString("]\n")
	case *MetricExpr:
		buf.WriteString(prefix + fmt.Sprintf("MetricExpr[name=%s]\n", node.Name))
	case *NumberLiteral:
		buf.WriteString(prefix + fmt.Sprintf("NumberLiteral[value=%s]\n", node.Value))
	case *OverClause:
		buf.WriteString(prefix + fmt.Sprintf("OverClause[window=%s", node.Window))
		if node.Step != "" {
			buf.WriteString(fmt.Sprintf(", step=%s", node.Step))
		}
		buf.WriteString("]\n")
	case *GroupByClause:
		without := ""
		if node.Without {
			without = ", without=true"
		}
		buf.WriteString(prefix + fmt.Sprintf("GroupByClause[labels=%v%s]\n", node.Labels, without))
	}
}
