package planner

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tsdb-fenbu/pkg/dsl"
	rpc "github.com/tsdb-fenbu/pkg/rpc"
)

type Planner struct {
}

func NewPlanner() *Planner {
	return &Planner{}
}

func (p *Planner) Plan(q *dsl.Query) (*rpc.QueryNode, error) {
	node, err := p.translateExpr(q.Expr)
	if err != nil {
		return nil, err
	}

	if q.Over != nil {
		node = p.applyOver(node, q.Over)
	}

	if q.GroupBy != nil {
		node, err = p.applyGroupBy(node, q.GroupBy)
		if err != nil {
			return nil, err
		}
	}

	return node, nil
}

func (p *Planner) translateExpr(expr dsl.Expr) (*rpc.QueryNode, error) {
	switch e := expr.(type) {
	case *dsl.MetricExpr:
		return p.translateMetricExpr(e)
	case *dsl.VectorSelector:
		return p.translateVectorSelector(e)
	case *dsl.AggregationExpr:
		return p.translateAggregationExpr(e)
	case *dsl.CallExpr:
		return p.translateCallExpr(e)
	case *dsl.BinaryExpr:
		return p.translateBinaryExpr(e)
	case *dsl.NumberLiteral:
		return p.translateNumberLiteral(e)
	default:
		return nil, fmt.Errorf("unsupported expression type: %T", expr)
	}
}

func (p *Planner) translateMetricExpr(e *dsl.MetricExpr) (*rpc.QueryNode, error) {
	return &rpc.QueryNode{
		Node: &rpc.QueryNode_Metric{
			Metric: &rpc.MetricSource{
				Name:          e.Name,
				LabelMatchers: []*rpc.LabelMatcher{},
			},
		},
	}, nil
}

func (p *Planner) translateVectorSelector(e *dsl.VectorSelector) (*rpc.QueryNode, error) {
	matchers := make([]*rpc.LabelMatcher, 0, len(e.Matchers))
	for _, m := range e.Matchers {
		op, err := translateMatchType(m.Type)
		if err != nil {
			return nil, err
		}
		matchers = append(matchers, &rpc.LabelMatcher{
			Op:    op,
			Name:  m.Name,
			Value: m.Value,
		})
	}

	return &rpc.QueryNode{
		Node: &rpc.QueryNode_Metric{
			Metric: &rpc.MetricSource{
				Name:          e.Name,
				LabelMatchers: matchers,
			},
		},
	}, nil
}

func (p *Planner) translateAggregationExpr(e *dsl.AggregationExpr) (*rpc.QueryNode, error) {
	aggType, err := translateAggFunc(e.Func)
	if err != nil {
		return nil, err
	}

	input, err := p.translateExpr(e.Expr)
	if err != nil {
		return nil, err
	}

	var param float64
	if e.Param != nil {
		if num, ok := e.Param.(*dsl.NumberLiteral); ok {
			param, err = strconv.ParseFloat(num.Value, 64)
			if err != nil {
				return nil, fmt.Errorf("invalid aggregation parameter: %s", num.Value)
			}
		} else {
			return nil, fmt.Errorf("aggregation parameter must be a number literal")
		}
	}

	return &rpc.QueryNode{
		Node: &rpc.QueryNode_Aggregation{
			Aggregation: &rpc.AggregationNode{
				AggType:      aggType,
				Input:        input,
				NumericParam: param,
			},
		},
	}, nil
}

func (p *Planner) translateCallExpr(e *dsl.CallExpr) (*rpc.QueryNode, error) {
	aggType, isAgg := callExprToAggType(e.Func.FuncType)
	if isAgg {
		if len(e.Args) == 0 {
			return nil, fmt.Errorf("function %s requires at least one argument", e.Func.Name)
		}
		input, err := p.translateExpr(e.Args[0])
		if err != nil {
			return nil, err
		}
		var param float64
		if len(e.Args) > 1 {
			if num, ok := e.Args[1].(*dsl.NumberLiteral); ok {
				param, _ = strconv.ParseFloat(num.Value, 64)
			}
		}
		return &rpc.QueryNode{
			Node: &rpc.QueryNode_Aggregation{
				Aggregation: &rpc.AggregationNode{
					AggType:      aggType,
					Input:        input,
					NumericParam: param,
				},
			},
		}, nil
	}

	args := make([]*rpc.QueryNode, 0, len(e.Args))
	for _, arg := range e.Args {
		node, err := p.translateExpr(arg)
		if err != nil {
			return nil, err
		}
		args = append(args, node)
	}

	return &rpc.QueryNode{
		Node: &rpc.QueryNode_Call{
			Call: &rpc.CallNode{
				FuncName: e.Func.Name,
				FuncType: e.Func.FuncType.String(),
				Args:     args,
			},
		},
	}, nil
}

func callExprToAggType(ft dsl.FuncType) (rpc.AggregationType, bool) {
	switch ft {
	case dsl.FuncTypeRate:
		return rpc.AggregationType_AGG_RATE, true
	case dsl.FuncTypeDerivative:
		return rpc.AggregationType_AGG_DERIVATIVE, true
	case dsl.FuncTypeIncrease:
		return rpc.AggregationType_AGG_INCREASE, true
	case dsl.FuncTypeIrate:
		return rpc.AggregationType_AGG_IRATE, true
	default:
		return rpc.AggregationType_AGG_UNSPECIFIED, false
	}
}

func (p *Planner) translateBinaryExpr(e *dsl.BinaryExpr) (*rpc.QueryNode, error) {
	op, err := translateBinaryOp(e.Op)
	if err != nil {
		return nil, err
	}

	lhs, err := p.translateExpr(e.LHS)
	if err != nil {
		return nil, err
	}

	rhs, err := p.translateExpr(e.RHS)
	if err != nil {
		return nil, err
	}

	return &rpc.QueryNode{
		Node: &rpc.QueryNode_Binary{
			Binary: &rpc.BinaryNode{
				Op:  op,
				Lhs: lhs,
				Rhs: rhs,
			},
		},
	}, nil
}

func (p *Planner) translateNumberLiteral(e *dsl.NumberLiteral) (*rpc.QueryNode, error) {
	val, err := strconv.ParseFloat(e.Value, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid number literal: %s", e.Value)
	}

	return &rpc.QueryNode{
		Node: &rpc.QueryNode_NumberLiteral{
			NumberLiteral: &rpc.NumberLiteralNode{
				Value: val,
			},
		},
	}, nil
}

func (p *Planner) applyOver(node *rpc.QueryNode, over *dsl.OverClause) *rpc.QueryNode {
	overSpec := &rpc.OverSpec{
		WindowMs: parseDuration(over.Window),
		StepMs:   parseDuration(over.Step),
	}

	return p.wrapWithOver(node, overSpec)
}

func (p *Planner) wrapWithOver(node *rpc.QueryNode, over *rpc.OverSpec) *rpc.QueryNode {
	if agg := node.GetAggregation(); agg != nil {
		agg.Over = over
		if agg.GetInput() != nil {
			agg.Input = p.wrapWithOver(agg.GetInput(), over)
		}
		return node
	}
	if bin := node.GetBinary(); bin != nil {
		bin.Lhs = p.wrapWithOver(bin.GetLhs(), over)
		bin.Rhs = p.wrapWithOver(bin.GetRhs(), over)
		return node
	}
	return node
}

func (p *Planner) applyGroupBy(node *rpc.QueryNode, groupBy *dsl.GroupByClause) (*rpc.QueryNode, error) {
	groupBySpec := &rpc.GroupBySpec{
		Labels:  groupBy.Labels,
		Without: groupBy.Without,
	}

	return p.wrapWithGroupBy(node, groupBySpec), nil
}

func (p *Planner) wrapWithGroupBy(node *rpc.QueryNode, groupBy *rpc.GroupBySpec) *rpc.QueryNode {
	if agg := node.GetAggregation(); agg != nil {
		if agg.GroupBy == nil {
			agg.GroupBy = groupBy
		} else if agg.GetInput() != nil {
			agg.Input = p.wrapWithGroupBy(agg.GetInput(), groupBy)
		}
		return node
	}
	if bin := node.GetBinary(); bin != nil {
		bin.Lhs = p.wrapWithGroupBy(bin.GetLhs(), groupBy)
		bin.Rhs = p.wrapWithGroupBy(bin.GetRhs(), groupBy)
		return node
	}
	return node
}

func translateMatchType(t dsl.MatchType) (rpc.MatchOperator, error) {
	switch t {
	case dsl.MatchEqual:
		return rpc.MatchOperator_MATCH_EQUAL, nil
	case dsl.MatchNotEqual:
		return rpc.MatchOperator_MATCH_NOT_EQUAL, nil
	case dsl.MatchRegex:
		return rpc.MatchOperator_MATCH_REGEX, nil
	case dsl.MatchNotRegex:
		return rpc.MatchOperator_MATCH_NOT_REGEX, nil
	default:
		return rpc.MatchOperator_MATCH_UNSPECIFIED, fmt.Errorf("unsupported match type: %d", t)
	}
}

func translateAggFunc(f dsl.AggFunc) (rpc.AggregationType, error) {
	switch f {
	case dsl.AggSum:
		return rpc.AggregationType_AGG_SUM, nil
	case dsl.AggAvg:
		return rpc.AggregationType_AGG_AVG, nil
	case dsl.AggCount:
		return rpc.AggregationType_AGG_COUNT, nil
	case dsl.AggMin:
		return rpc.AggregationType_AGG_MIN, nil
	case dsl.AggMax:
		return rpc.AggregationType_AGG_MAX, nil
	case dsl.AggTopK:
		return rpc.AggregationType_AGG_TOPK, nil
	case dsl.AggBottomK:
		return rpc.AggregationType_AGG_BOTTOMK, nil
	case dsl.AggQuantile:
		return rpc.AggregationType_AGG_QUANTILE, nil
	default:
		return rpc.AggregationType_AGG_UNSPECIFIED, fmt.Errorf("unsupported aggregation function: %d", f)
	}
}

func translateBinaryOp(op dsl.BinaryOp) (rpc.BinaryOperator, error) {
	switch op {
	case dsl.BinaryAdd:
		return rpc.BinaryOperator_BINARY_ADD, nil
	case dsl.BinarySub:
		return rpc.BinaryOperator_BINARY_SUB, nil
	case dsl.BinaryMul:
		return rpc.BinaryOperator_BINARY_MUL, nil
	case dsl.BinaryDiv:
		return rpc.BinaryOperator_BINARY_DIV, nil
	case dsl.BinaryAnd:
		return rpc.BinaryOperator_BINARY_AND, nil
	case dsl.BinaryOr:
		return rpc.BinaryOperator_BINARY_OR, nil
	default:
		return rpc.BinaryOperator_BINARY_UNSPECIFIED, fmt.Errorf("unsupported binary operator: %d", op)
	}
}

func parseDuration(s string) int64 {
	if s == "" {
		return 0
	}

	var total int64
	remaining := s

	for len(remaining) > 0 {
		var numStr string
		var i int
		for i = 0; i < len(remaining); i++ {
			if remaining[i] >= '0' && remaining[i] <= '9' {
				numStr += string(remaining[i])
			} else {
				break
			}
		}

		if i == 0 {
			break
		}

		num, _ := strconv.ParseInt(numStr, 10, 64)
		unit := remaining[i]
		remaining = remaining[i+1:]

		switch unit {
		case 's':
			total += num * 1000
		case 'm':
			total += num * 60 * 1000
		case 'h':
			total += num * 3600 * 1000
		case 'd':
			total += num * 24 * 3600 * 1000
		case 'w':
			total += num * 7 * 24 * 3600 * 1000
		case 'y':
			total += num * 365 * 24 * 3600 * 1000
		}
	}

	return total
}

func PlanAST(q *dsl.Query) (*rpc.QueryNode, error) {
	p := NewPlanner()
	return p.Plan(q)
}

func FormatPlan(node *rpc.QueryNode, indent int) string {
	var sb strings.Builder
	prefix := strings.Repeat("  ", indent)

	switch n := node.Node.(type) {
	case *rpc.QueryNode_Metric:
		sb.WriteString(fmt.Sprintf("%sMetric: %s\n", prefix, n.Metric.Name))
		if len(n.Metric.LabelMatchers) > 0 {
			for _, m := range n.Metric.LabelMatchers {
				sb.WriteString(fmt.Sprintf("%s  [%s] %s=%q\n", prefix, m.Op, m.Name, m.Value))
			}
		}
	case *rpc.QueryNode_Aggregation:
		agg := n.Aggregation
		sb.WriteString(fmt.Sprintf("%sAggregation: %s", prefix, agg.AggType))
		if agg.Over != nil {
			sb.WriteString(fmt.Sprintf(" [window=%dms, step=%dms]", agg.Over.WindowMs, agg.Over.StepMs))
		}
		if agg.GroupBy != nil {
			sb.WriteString(fmt.Sprintf(" [group_by=%v without=%v]", agg.GroupBy.Labels, agg.GroupBy.Without))
		}
		sb.WriteString("\n")
		if agg.Input != nil {
			sb.WriteString(FormatPlan(agg.Input, indent+1))
		}
	case *rpc.QueryNode_Binary:
		bin := n.Binary
		sb.WriteString(fmt.Sprintf("%sBinary: %s\n", prefix, bin.Op))
		sb.WriteString(fmt.Sprintf("%s  LHS:\n", prefix))
		sb.WriteString(FormatPlan(bin.Lhs, indent+2))
		sb.WriteString(fmt.Sprintf("%s  RHS:\n", prefix))
		sb.WriteString(FormatPlan(bin.Rhs, indent+2))
	case *rpc.QueryNode_NumberLiteral:
		sb.WriteString(fmt.Sprintf("%sNumber: %f\n", prefix, n.NumberLiteral.Value))
	case *rpc.QueryNode_Call:
		call := n.Call
		sb.WriteString(fmt.Sprintf("%sCall: %s (%s)\n", prefix, call.FuncName, call.FuncType))
		for i, arg := range call.Args {
			sb.WriteString(fmt.Sprintf("%s  Arg[%d]:\n", prefix, i))
			sb.WriteString(FormatPlan(arg, indent+2))
		}
	}

	return sb.String()
}
