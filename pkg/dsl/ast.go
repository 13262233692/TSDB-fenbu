package dsl

type Node interface {
	node()
	String() string
}

type Query struct {
	Expr    Expr
	Over    *OverClause
	GroupBy *GroupByClause
}

func (q *Query) node() {}
func (q *Query) String() string {
	s := q.Expr.String()
	if q.Over != nil {
		s += " " + q.Over.String()
	}
	if q.GroupBy != nil {
		s += " " + q.GroupBy.String()
	}
	return s
}

type Expr interface {
	Node
	expr()
}

type MetricExpr struct {
	Name string
}

func (m *MetricExpr) node()          {}
func (m *MetricExpr) expr()          {}
func (m *MetricExpr) String() string { return m.Name }

type AggregationExpr struct {
	Func  AggFunc
	Expr  Expr
	Param Expr
}

type AggFunc int

const (
	AggSum AggFunc = iota
	AggAvg
	AggCount
	AggMin
	AggMax
	AggTopK
	AggBottomK
	AggQuantile
)

func (a AggFunc) String() string {
	switch a {
	case AggSum:
		return "SUM"
	case AggAvg:
		return "AVG"
	case AggCount:
		return "COUNT"
	case AggMin:
		return "MIN"
	case AggMax:
		return "MAX"
	case AggTopK:
		return "TOPK"
	case AggBottomK:
		return "BOTTOMK"
	case AggQuantile:
		return "QUANTILE"
	default:
		return "UNKNOWN"
	}
}

func (a *AggregationExpr) node() {}
func (a *AggregationExpr) expr() {}
func (a *AggregationExpr) String() string {
	s := a.Func.String() + "("
	if a.Param != nil {
		s += a.Param.String() + ", "
	}
	s += a.Expr.String() + ")"
	return s
}

type CallExpr struct {
	Func FunctionExpr
	Args []Expr
}

type FunctionExpr struct {
	Name     string
	FuncType FuncType
}

type FuncType int

const (
	FuncTypeGeneric FuncType = iota
	FuncTypeRate
	FuncTypeDerivative
	FuncTypeIncrease
	FuncTypeIrate
	FuncTypeResample
	FuncTypePredictLinear
	FuncTypeStddev
	FuncTypeStdvar
	FuncTypeAbs
	FuncTypeCeil
	FuncTypeFloor
	FuncTypeRound
	FuncTypeClamp
	FuncTypeClampMax
	FuncTypeClampMin
	FuncTypeLog2
	FuncTypeLog10
	FuncTypeLn
	FuncTypeExp
	FuncTypeSqrt
	FuncTypeTime
	FuncTypeHistogramQuantile
)

func (f FuncType) String() string {
	switch f {
	case FuncTypeRate:
		return "RATE"
	case FuncTypeDerivative:
		return "DERIVATIVE"
	case FuncTypeIncrease:
		return "INCREASE"
	case FuncTypeIrate:
		return "IRATE"
	case FuncTypeResample:
		return "RESAMPLE"
	case FuncTypePredictLinear:
		return "PREDICT_LINEAR"
	case FuncTypeStddev:
		return "STDDEV"
	case FuncTypeStdvar:
		return "STDVAR"
	case FuncTypeAbs:
		return "ABS"
	case FuncTypeCeil:
		return "CEIL"
	case FuncTypeFloor:
		return "FLOOR"
	case FuncTypeRound:
		return "ROUND"
	case FuncTypeClamp:
		return "CLAMP"
	case FuncTypeClampMax:
		return "CLAMP_MAX"
	case FuncTypeClampMin:
		return "CLAMP_MIN"
	case FuncTypeLog2:
		return "LOG2"
	case FuncTypeLog10:
		return "LOG10"
	case FuncTypeLn:
		return "LN"
	case FuncTypeExp:
		return "EXP"
	case FuncTypeSqrt:
		return "SQRT"
	case FuncTypeTime:
		return "TIME"
	case FuncTypeHistogramQuantile:
		return "HISTOGRAM_QUANTILE"
	default:
		return "UNKNOWN"
	}
}

func (c *CallExpr) node() {}
func (c *CallExpr) expr() {}
func (c *CallExpr) String() string {
	s := c.Func.Name + "("
	for i, arg := range c.Args {
		if i > 0 {
			s += ", "
		}
		s += arg.String()
	}
	s += ")"
	return s
}

type BinaryExpr struct {
	Op  BinaryOp
	LHS Expr
	RHS Expr
}

type BinaryOp int

const (
	BinaryAdd BinaryOp = iota
	BinarySub
	BinaryMul
	BinaryDiv
	BinaryAnd
	BinaryOr
)

func (o BinaryOp) String() string {
	switch o {
	case BinaryAdd:
		return "+"
	case BinarySub:
		return "-"
	case BinaryMul:
		return "*"
	case BinaryDiv:
		return "/"
	case BinaryAnd:
		return "AND"
	case BinaryOr:
		return "OR"
	default:
		return "UNKNOWN"
	}
}

func (b *BinaryExpr) node() {}
func (b *BinaryExpr) expr() {}
func (b *BinaryExpr) String() string {
	return b.LHS.String() + " " + b.Op.String() + " " + b.RHS.String()
}

type LabelMatcher struct {
	Type  MatchType
	Name  string
	Value string
}

type MatchType int

const (
	MatchEqual MatchType = iota
	MatchNotEqual
	MatchRegex
	MatchNotRegex
)

func (m MatchType) String() string {
	switch m {
	case MatchEqual:
		return "="
	case MatchNotEqual:
		return "!="
	case MatchRegex:
		return "~="
	case MatchNotRegex:
		return "!~"
	default:
		return "UNKNOWN"
	}
}

func (l *LabelMatcher) String() string {
	return l.Name + l.Type.String() + "\"" + l.Value + "\""
}

type VectorSelector struct {
	Name     string
	Matchers []*LabelMatcher
}

func (v *VectorSelector) node() {}
func (v *VectorSelector) expr() {}
func (v *VectorSelector) String() string {
	s := v.Name
	if len(v.Matchers) > 0 {
		s += "{"
		for i, m := range v.Matchers {
			if i > 0 {
				s += ", "
			}
			s += m.String()
		}
		s += "}"
	}
	return s
}

type OverClause struct {
	Window string
	Step   string
}

func (o *OverClause) node() {}
func (o *OverClause) String() string {
	s := "OVER(window: " + o.Window
	if o.Step != "" {
		s += ", step: " + o.Step
	}
	s += ")"
	return s
}

type GroupByClause struct {
	Labels  []string
	Without bool
}

func (g *GroupByClause) node() {}
func (g *GroupByClause) String() string {
	if g.Without {
		s := "GROUP WITHOUT ("
		for i, l := range g.Labels {
			if i > 0 {
				s += ", "
			}
			s += l
		}
		s += ")"
		return s
	}
	s := "GROUP BY ("
	for i, l := range g.Labels {
		if i > 0 {
			s += ", "
		}
		s += l
	}
	s += ")"
	return s
}

type NumberLiteral struct {
	Value string
}

func (n *NumberLiteral) node()          {}
func (n *NumberLiteral) expr()          {}
func (n *NumberLiteral) String() string { return n.Value }
