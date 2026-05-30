package planner

import (
	"testing"

	"github.com/tsdb-fenbu/pkg/dsl"
	rpc "github.com/tsdb-fenbu/pkg/rpc"
)

func TestPlanner_Basic(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "simple sum with over and group by", input: "SUM(CPU_USAGE) OVER(window: 5m) GROUP BY (hostname)"},
		{name: "avg with labels", input: `AVG(MEMORY_USAGE{env="prod"}) OVER(window: 1h)`},
		{name: "topk", input: "TOPK(10, LATENCY) GROUP BY (service)"},
		{name: "binary expression", input: "SUM(CPU_USAGE) + AVG(MEMORY_USAGE)"},
		{name: "rate with over", input: "RATE(HTTP_REQUESTS) OVER(window: 1m)"},
		{name: "count without group by", input: "COUNT(ERRORS) OVER(window: 5m)"},
		{name: "binary with number", input: "SUM(CPU_USAGE) * 100"},
		{name: "nested function", input: "AVG(DERIVATIVE(MEMORY))"},
		{name: "deeply nested", input: `SUM(DERIVATIVE(RATE(CPU{env="prod"})))`},
		{name: "nested with binary", input: "AVG(DERIVATIVE(MEMORY)) + SUM(CPU_USAGE)"},
		{name: "nested with precedence", input: "AVG(DERIVATIVE(MEMORY)) * 2 + SUM(CPU_USAGE)"},
		{name: "generic call", input: "MY_FUNC(CPU_USAGE)"},
		{name: "derivative with over", input: "DERIVATIVE(MEMORY) OVER(window: 5m)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := dsl.Parse(tt.input)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}

			plan, err := PlanAST(ast)
			if (err != nil) != tt.wantErr {
				t.Errorf("PlanAST() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if plan == nil {
				t.Fatal("PlanAST returned nil")
			}
		})
	}
}

func TestPlanner_AggregationType(t *testing.T) {
	testCases := []struct {
		input    string
		wantType rpc.AggregationType
	}{
		{"SUM(CPU_USAGE)", rpc.AggregationType_AGG_SUM},
		{"AVG(CPU_USAGE)", rpc.AggregationType_AGG_AVG},
		{"COUNT(CPU_USAGE)", rpc.AggregationType_AGG_COUNT},
		{"MIN(CPU_USAGE)", rpc.AggregationType_AGG_MIN},
		{"MAX(CPU_USAGE)", rpc.AggregationType_AGG_MAX},
		{"RATE(CPU_USAGE)", rpc.AggregationType_AGG_RATE},
		{"DERIVATIVE(CPU_USAGE)", rpc.AggregationType_AGG_DERIVATIVE},
		{"INCREASE(CPU_USAGE)", rpc.AggregationType_AGG_INCREASE},
		{"TOPK(5, CPU_USAGE)", rpc.AggregationType_AGG_TOPK},
		{"BOTTOMK(5, CPU_USAGE)", rpc.AggregationType_AGG_BOTTOMK},
		{"QUANTILE(0.95, CPU_USAGE)", rpc.AggregationType_AGG_QUANTILE},
	}

	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			ast, err := dsl.Parse(tc.input)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			plan, err := PlanAST(ast)
			if err != nil {
				t.Fatalf("PlanAST error: %v", err)
			}

			agg := plan.GetAggregation()
			if agg == nil {
				t.Fatalf("Expected aggregation node, got %T", plan.Node)
			}

			if agg.AggType != tc.wantType {
				t.Errorf("Expected aggregation type %v, got %v", tc.wantType, agg.AggType)
			}
		})
	}
}

func TestPlanner_NestedFunctionPlan(t *testing.T) {
	input := "AVG(DERIVATIVE(MEMORY))"
	ast, err := dsl.Parse(input)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	plan, err := PlanAST(ast)
	if err != nil {
		t.Fatalf("PlanAST error: %v", err)
	}

	outerAgg := plan.GetAggregation()
	if outerAgg == nil {
		t.Fatal("Expected outer aggregation node")
	}
	if outerAgg.AggType != rpc.AggregationType_AGG_AVG {
		t.Errorf("Expected AGG_AVG, got %v", outerAgg.AggType)
	}

	innerAgg := outerAgg.GetInput().GetAggregation()
	if innerAgg == nil {
		t.Fatalf("Expected inner aggregation node, got %T", outerAgg.GetInput().Node)
	}
	if innerAgg.AggType != rpc.AggregationType_AGG_DERIVATIVE {
		t.Errorf("Expected AGG_DERIVATIVE, got %v", innerAgg.AggType)
	}

	metric := innerAgg.GetInput().GetMetric()
	if metric == nil {
		t.Fatal("Expected metric source node")
	}
	if metric.Name != "MEMORY" {
		t.Errorf("Expected MEMORY, got %s", metric.Name)
	}
}

func TestPlanner_DeeplyNestedPlan(t *testing.T) {
	input := `SUM(DERIVATIVE(RATE(CPU{env="prod"})))`
	ast, err := dsl.Parse(input)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	plan, err := PlanAST(ast)
	if err != nil {
		t.Fatalf("PlanAST error: %v", err)
	}

	sumAgg := plan.GetAggregation()
	if sumAgg == nil || sumAgg.AggType != rpc.AggregationType_AGG_SUM {
		t.Fatal("Expected SUM aggregation at top")
	}

	derivAgg := sumAgg.GetInput().GetAggregation()
	if derivAgg == nil || derivAgg.AggType != rpc.AggregationType_AGG_DERIVATIVE {
		t.Fatal("Expected DERIVATIVE aggregation at second level")
	}

	rateAgg := derivAgg.GetInput().GetAggregation()
	if rateAgg == nil || rateAgg.AggType != rpc.AggregationType_AGG_RATE {
		t.Fatal("Expected RATE aggregation at third level")
	}

	metric := rateAgg.GetInput().GetMetric()
	if metric == nil || metric.Name != "CPU" {
		t.Fatal("Expected CPU metric at bottom")
	}
}

func TestPlanner_GenericCallPlan(t *testing.T) {
	input := "STDDEV(LATENCY)"
	ast, err := dsl.Parse(input)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	plan, err := PlanAST(ast)
	if err != nil {
		t.Fatalf("PlanAST error: %v", err)
	}

	call := plan.GetCall()
	if call == nil {
		t.Fatalf("Expected call node, got %T", plan.Node)
	}
	if call.FuncName != "stddev" {
		t.Errorf("Expected stddev, got %s", call.FuncName)
	}
	if len(call.Args) != 1 {
		t.Errorf("Expected 1 arg, got %d", len(call.Args))
	}
}

func TestPlanner_NestedWithPrecedencePlan(t *testing.T) {
	input := "AVG(DERIVATIVE(MEMORY)) * 2 + SUM(CPU_USAGE)"
	ast, err := dsl.Parse(input)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	plan, err := PlanAST(ast)
	if err != nil {
		t.Fatalf("PlanAST error: %v", err)
	}

	root := plan.GetBinary()
	if root == nil || root.Op != rpc.BinaryOperator_BINARY_ADD {
		t.Fatal("Expected ADD at root")
	}

	lhs := root.GetLhs().GetBinary()
	if lhs == nil || lhs.Op != rpc.BinaryOperator_BINARY_MUL {
		t.Fatal("Expected MUL on LHS")
	}

	avgAgg := lhs.GetLhs().GetAggregation()
	if avgAgg == nil || avgAgg.AggType != rpc.AggregationType_AGG_AVG {
		t.Fatal("Expected AVG on LHS of MUL")
	}

	derivAgg := avgAgg.GetInput().GetAggregation()
	if derivAgg == nil || derivAgg.AggType != rpc.AggregationType_AGG_DERIVATIVE {
		t.Fatal("Expected DERIVATIVE inside AVG")
	}

	rhs := root.GetRhs().GetAggregation()
	if rhs == nil || rhs.AggType != rpc.AggregationType_AGG_SUM {
		t.Fatal("Expected SUM on RHS of ADD")
	}
}

func TestPlanner_OverClause(t *testing.T) {
	input := "SUM(CPU_USAGE) OVER(window: 5m, step: 1m)"
	ast, err := dsl.Parse(input)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	plan, err := PlanAST(ast)
	if err != nil {
		t.Fatalf("PlanAST error: %v", err)
	}

	agg := plan.GetAggregation()
	if agg == nil {
		t.Fatal("Expected aggregation node")
	}

	if agg.Over == nil {
		t.Fatal("Expected Over spec")
	}

	expectedWindow := int64(5 * 60 * 1000)
	if agg.Over.WindowMs != expectedWindow {
		t.Errorf("Expected window %dms, got %dms", expectedWindow, agg.Over.WindowMs)
	}

	expectedStep := int64(1 * 60 * 1000)
	if agg.Over.StepMs != expectedStep {
		t.Errorf("Expected step %dms, got %dms", expectedStep, agg.Over.StepMs)
	}
}

func TestPlanner_GroupBy(t *testing.T) {
	input := "SUM(CPU_USAGE) GROUP BY (hostname, region)"
	ast, err := dsl.Parse(input)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	plan, err := PlanAST(ast)
	if err != nil {
		t.Fatalf("PlanAST error: %v", err)
	}

	agg := plan.GetAggregation()
	if agg == nil {
		t.Fatal("Expected aggregation node")
	}

	if agg.GroupBy == nil {
		t.Fatal("Expected GroupBy spec")
	}

	if len(agg.GroupBy.Labels) != 2 {
		t.Errorf("Expected 2 labels, got %d", len(agg.GroupBy.Labels))
	}

	if agg.GroupBy.Labels[0] != "hostname" || agg.GroupBy.Labels[1] != "region" {
		t.Errorf("Expected [hostname, region], got %v", agg.GroupBy.Labels)
	}

	if agg.GroupBy.Without {
		t.Error("Expected Without=false")
	}
}

func TestPlanner_LabelMatchers(t *testing.T) {
	input := `SUM(CPU_USAGE{env="prod", region!="staging"})`
	ast, err := dsl.Parse(input)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	plan, err := PlanAST(ast)
	if err != nil {
		t.Fatalf("PlanAST error: %v", err)
	}

	agg := plan.GetAggregation()
	if agg == nil {
		t.Fatal("Expected aggregation node")
	}

	metric := agg.GetInput().GetMetric()
	if metric == nil {
		t.Fatal("Expected metric source node")
	}

	if len(metric.LabelMatchers) != 2 {
		t.Errorf("Expected 2 matchers, got %d", len(metric.LabelMatchers))
	}

	if metric.LabelMatchers[0].Name != "env" ||
		metric.LabelMatchers[0].Op != rpc.MatchOperator_MATCH_EQUAL ||
		metric.LabelMatchers[0].Value != "prod" {
		t.Errorf("Unexpected first matcher: %+v", metric.LabelMatchers[0])
	}

	if metric.LabelMatchers[1].Name != "region" ||
		metric.LabelMatchers[1].Op != rpc.MatchOperator_MATCH_NOT_EQUAL ||
		metric.LabelMatchers[1].Value != "staging" {
		t.Errorf("Unexpected second matcher: %+v", metric.LabelMatchers[1])
	}
}

func TestPlanner_BinaryOp(t *testing.T) {
	input := "SUM(CPU_USAGE) + AVG(MEMORY_USAGE)"
	ast, err := dsl.Parse(input)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	plan, err := PlanAST(ast)
	if err != nil {
		t.Fatalf("PlanAST error: %v", err)
	}

	bin := plan.GetBinary()
	if bin == nil {
		t.Fatal("Expected binary node")
	}

	if bin.Op != rpc.BinaryOperator_BINARY_ADD {
		t.Errorf("Expected ADD operator, got %v", bin.Op)
	}

	if bin.GetLhs().GetAggregation() == nil {
		t.Error("Expected LHS to be aggregation")
	}

	if bin.GetRhs().GetAggregation() == nil {
		t.Error("Expected RHS to be aggregation")
	}
}

func TestPlanner_NumberLiteral(t *testing.T) {
	input := "CPU_USAGE * 2"
	ast, err := dsl.Parse(input)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	plan, err := PlanAST(ast)
	if err != nil {
		t.Fatalf("PlanAST error: %v", err)
	}

	bin := plan.GetBinary()
	if bin == nil {
		t.Fatal("Expected binary node")
	}

	if bin.GetRhs().GetNumberLiteral() == nil {
		t.Fatal("Expected number literal on RHS")
	}

	if bin.GetRhs().GetNumberLiteral().Value != 2 {
		t.Errorf("Expected value 2, got %f", bin.GetRhs().GetNumberLiteral().Value)
	}
}

func TestPlanner_FormatPlan(t *testing.T) {
	input := "AVG(DERIVATIVE(MEMORY)) OVER(window: 5m) GROUP BY (hostname)"
	ast, err := dsl.Parse(input)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	plan, err := PlanAST(ast)
	if err != nil {
		t.Fatalf("PlanAST error: %v", err)
	}

	formatted := FormatPlan(plan, 0)
	if formatted == "" {
		t.Error("FormatPlan returned empty string")
	}

	t.Log("\n" + formatted)
}

func TestParseDuration(t *testing.T) {
	tests := []struct {
		input string
		want  int64
	}{
		{"5s", 5 * 1000},
		{"5m", 5 * 60 * 1000},
		{"2h", 2 * 3600 * 1000},
		{"1d", 24 * 3600 * 1000},
		{"1w", 7 * 24 * 3600 * 1000},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := parseDuration(tt.input)
			if got != tt.want {
				t.Errorf("parseDuration(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}
