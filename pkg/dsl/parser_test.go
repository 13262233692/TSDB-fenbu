package dsl

import (
	"testing"
)

func TestParser_Simple(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "simple metric", input: "CPU_USAGE"},
		{name: "simple aggregation", input: "SUM(CPU_USAGE)"},
		{name: "avg with metric", input: "AVG(MEMORY_USAGE)"},
		{name: "count", input: "COUNT(REQUESTS)"},
		{name: "topk", input: "TOPK(5, CPU_USAGE)"},
		{name: "quantile", input: "QUANTILE(0.95, LATENCY)"},
		{name: "rate", input: "RATE(HTTP_REQUESTS)"},
		{name: "derivative", input: "DERIVATIVE(MEMORY)"},
		{name: "sum with over clause", input: "SUM(CPU_USAGE) OVER(window: 5m)"},
		{name: "sum with over and step", input: "SUM(CPU_USAGE) OVER(window: 5m, step: 1m)"},
		{name: "sum with group by", input: "SUM(CPU_USAGE) GROUP BY (hostname)"},
		{name: "sum with group by multiple", input: "SUM(CPU_USAGE) GROUP BY (hostname, region)"},
		{name: "full example", input: "SUM(CPU_USAGE) OVER(window: 5m) GROUP BY (hostname)"},
		{name: "binary expr add", input: "CPU_USAGE + MEMORY_USAGE"},
		{name: "binary expr with agg", input: "SUM(CPU_USAGE) + AVG(MEMORY_USAGE)"},
		{name: "vector selector with label", input: `CPU_USAGE{hostname="server1"}`},
		{name: "vector selector with multiple labels", input: `CPU_USAGE{hostname="server1", region="us-east"}`},
		{name: "agg with vector selector", input: `SUM(CPU_USAGE{env="prod"})`},
		{name: "agg with vector selector over group by", input: `SUM(CPU_USAGE{env="prod"}) OVER(window: 1h) GROUP BY (region)`},
		{name: "binary with number", input: "CPU_USAGE * 100"},
		{name: "complex binary", input: "(CPU_USAGE + 10) * 2"},
		{name: "max with over and group by", input: "MAX(DISK_IO) OVER(window: 10m) GROUP BY (device)"},
		{name: "nested function", input: "AVG(DERIVATIVE(MEMORY))"},
		{name: "deeply nested", input: "SUM(DERIVATIVE(RATE(CPU{env=\"prod\"})))"},
		{name: "nested with binary", input: "AVG(DERIVATIVE(MEMORY)) + SUM(CPU_USAGE)"},
		{name: "nested with precedence", input: "AVG(DERIVATIVE(MEMORY)) * 2 + SUM(CPU_USAGE)"},
		{name: "triple nesting", input: "SUM(AVG(DERIVATIVE(MEMORY)))"},
		{name: "function inside binary in aggregation", input: "SUM(DERIVATIVE(A) + DERIVATIVE(B))"},
		{name: "generic call", input: "MY_CUSTOM_FUNC(CPU_USAGE)"},
		{name: "rate with vector selector", input: `RATE(CPU{env="prod"})`},
		{name: "increase", input: "INCREASE(HTTP_REQUESTS)"},
		{name: "stddev", input: "STDDEV(LATENCY)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("Parse() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
		})
	}
}

func TestParser_NestedFunction_AST(t *testing.T) {
	input := "AVG(DERIVATIVE(MEMORY))"
	ast, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	outer, ok := ast.Expr.(*AggregationExpr)
	if !ok {
		t.Fatalf("Expected AggregationExpr, got %T", ast.Expr)
	}
	if outer.Func != AggAvg {
		t.Errorf("Expected AggAvg, got %v", outer.Func)
	}

	call, ok := outer.Expr.(*CallExpr)
	if !ok {
		t.Fatalf("Expected CallExpr, got %T", outer.Expr)
	}
	if call.Func.FuncType != FuncTypeDerivative {
		t.Errorf("Expected FuncTypeDerivative, got %v", call.Func.FuncType)
	}
	if len(call.Args) != 1 {
		t.Fatalf("Expected 1 arg, got %d", len(call.Args))
	}

	metric, ok := call.Args[0].(*MetricExpr)
	if !ok {
		t.Fatalf("Expected MetricExpr, got %T", call.Args[0])
	}
	if metric.Name != "MEMORY" {
		t.Errorf("Expected MEMORY, got %s", metric.Name)
	}
}

func TestParser_DeeplyNested_AST(t *testing.T) {
	input := `SUM(DERIVATIVE(RATE(CPU{env="prod"})))`
	ast, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	sumAgg, ok := ast.Expr.(*AggregationExpr)
	if !ok {
		t.Fatalf("Expected AggregationExpr, got %T", ast.Expr)
	}
	if sumAgg.Func != AggSum {
		t.Errorf("Expected AggSum, got %v", sumAgg.Func)
	}

	derivCall, ok := sumAgg.Expr.(*CallExpr)
	if !ok {
		t.Fatalf("Expected CallExpr (derivative), got %T", sumAgg.Expr)
	}
	if derivCall.Func.FuncType != FuncTypeDerivative {
		t.Errorf("Expected FuncTypeDerivative, got %v", derivCall.Func.FuncType)
	}

	rateCall, ok := derivCall.Args[0].(*CallExpr)
	if !ok {
		t.Fatalf("Expected CallExpr (rate), got %T", derivCall.Args[0])
	}
	if rateCall.Func.FuncType != FuncTypeRate {
		t.Errorf("Expected FuncTypeRate, got %v", rateCall.Func.FuncType)
	}

	vecSel, ok := rateCall.Args[0].(*VectorSelector)
	if !ok {
		t.Fatalf("Expected VectorSelector, got %T", rateCall.Args[0])
	}
	if vecSel.Name != "CPU" {
		t.Errorf("Expected CPU, got %s", vecSel.Name)
	}
}

func TestParser_PrecedenceWithNested(t *testing.T) {
	input := "AVG(DERIVATIVE(MEMORY)) * 2 + SUM(CPU_USAGE)"
	ast, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	root, ok := ast.Expr.(*BinaryExpr)
	if !ok {
		t.Fatalf("Expected BinaryExpr at root, got %T", ast.Expr)
	}
	if root.Op != BinaryAdd {
		t.Errorf("Expected BinaryAdd at root, got %v", root.Op)
	}

	mulExpr, ok := root.LHS.(*BinaryExpr)
	if !ok {
		t.Fatalf("Expected BinaryExpr (mul) on LHS, got %T", root.LHS)
	}
	if mulExpr.Op != BinaryMul {
		t.Errorf("Expected BinaryMul on LHS, got %v", mulExpr.Op)
	}

	avgExpr, ok := mulExpr.LHS.(*AggregationExpr)
	if !ok {
		t.Fatalf("Expected AggregationExpr (avg), got %T", mulExpr.LHS)
	}
	if avgExpr.Func != AggAvg {
		t.Errorf("Expected AggAvg, got %v", avgExpr.Func)
	}

	derivCall, ok := avgExpr.Expr.(*CallExpr)
	if !ok {
		t.Fatalf("Expected CallExpr (derivative), got %T", avgExpr.Expr)
	}
	if derivCall.Func.FuncType != FuncTypeDerivative {
		t.Errorf("Expected FuncTypeDerivative, got %v", derivCall.Func.FuncType)
	}

	sumExpr, ok := root.RHS.(*AggregationExpr)
	if !ok {
		t.Fatalf("Expected AggregationExpr (sum) on RHS, got %T", root.RHS)
	}
	if sumExpr.Func != AggSum {
		t.Errorf("Expected AggSum, got %v", sumExpr.Func)
	}
}

func TestParser_GenericFunctionCall(t *testing.T) {
	input := "MY_FUNC(CPU_USAGE, MEMORY)"
	ast, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	call, ok := ast.Expr.(*CallExpr)
	if !ok {
		t.Fatalf("Expected CallExpr, got %T", ast.Expr)
	}
	if call.Func.Name != "MY_FUNC" {
		t.Errorf("Expected MY_FUNC, got %s", call.Func.Name)
	}
	if call.Func.FuncType != FuncTypeGeneric {
		t.Errorf("Expected FuncTypeGeneric, got %v", call.Func.FuncType)
	}
	if len(call.Args) != 2 {
		t.Errorf("Expected 2 args, got %d", len(call.Args))
	}
}

func TestParser_AST(t *testing.T) {
	input := "SUM(CPU_USAGE) OVER(window: 5m) GROUP BY (hostname)"
	ast, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if ast == nil {
		t.Fatal("AST is nil")
	}

	agg, ok := ast.Expr.(*AggregationExpr)
	if !ok {
		t.Fatalf("Expected AggregationExpr, got %T", ast.Expr)
	}

	if agg.Func != AggSum {
		t.Errorf("Expected AggSum, got %v", agg.Func)
	}

	metric, ok := agg.Expr.(*MetricExpr)
	if !ok {
		t.Fatalf("Expected MetricExpr, got %T", agg.Expr)
	}

	if metric.Name != "CPU_USAGE" {
		t.Errorf("Expected CPU_USAGE, got %s", metric.Name)
	}

	if ast.Over == nil {
		t.Fatal("Expected Over clause")
	}

	if ast.Over.Window != "5m" {
		t.Errorf("Expected window 5m, got %s", ast.Over.Window)
	}

	if ast.GroupBy == nil {
		t.Fatal("Expected GroupBy clause")
	}

	if len(ast.GroupBy.Labels) != 1 || ast.GroupBy.Labels[0] != "hostname" {
		t.Errorf("Expected group by hostname, got %v", ast.GroupBy.Labels)
	}
}

func TestParser_FormatAST(t *testing.T) {
	input := "AVG(DERIVATIVE(MEMORY)) OVER(window: 5m) GROUP BY (hostname)"
	ast, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	formatted := FormatAST(ast)
	if formatted == "" {
		t.Error("FormatAST returned empty string")
	}
	t.Log("\n" + formatted)
}

func TestParser_Error(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "missing paren", input: "SUM(CPU_USAGE"},
		{name: "missing over param", input: "SUM(CPU_USAGE) OVER()"},
		{name: "invalid over keyword", input: "SUM(CPU_USAGE) OVER(foo: 5m)"},
		{name: "unexpected token", input: "SUM(CPU_USAGE) +"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(tt.input)
			if err == nil {
				t.Errorf("expected error for %q, got nil", tt.input)
			}
		})
	}
}
