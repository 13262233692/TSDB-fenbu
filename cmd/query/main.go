package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/tsdb-fenbu/pkg/dsl"
	"github.com/tsdb-fenbu/pkg/planner"
	rpc "github.com/tsdb-fenbu/pkg/rpc"
)

func main() {
	query := "SUM(CPU_USAGE) OVER(window: 5m) GROUP BY (hostname)"

	if len(os.Args) > 1 {
		query = os.Args[1]
	}

	fmt.Println("=== TSDB Distributed Query DSL Parser ===")
	fmt.Printf("Input Query: %s\n\n", query)

	fmt.Println("--- Step 1: Tokenize (Lexer) ---")
	lexer := dsl.NewLexer(query)
	tokens := lexer.Tokenize()
	for i, tok := range tokens {
		fmt.Printf("  [%2d] Type: %-3d Value: %-20s Pos: %+v\n", i, tok.Type, tok.Value, tok.Pos)
	}
	fmt.Println()

	fmt.Println("--- Step 2: Parse (Parser -> AST) ---")
	ast, err := dsl.Parse(query)
	if err != nil {
		log.Fatalf("Parse error: %v", err)
	}
	fmt.Println(dsl.FormatAST(ast))

	fmt.Println("--- Step 3: Plan (AST -> Distributed Execution Plan) ---")
	plan, err := planner.PlanAST(ast)
	if err != nil {
		log.Fatalf("Plan error: %v", err)
	}
	fmt.Println(planner.FormatPlan(plan, 0))

	fmt.Println("--- Step 4: Build RPC Request ---")
	now := time.Now()
	queryID := fmt.Sprintf("query-%d", now.UnixNano())

	rpcRequest := &rpc.QueryRequest{
		QueryId:     queryID,
		Plan:        plan,
		StartTimeMs: now.Add(-1 * time.Hour).UnixMilli(),
		EndTimeMs:   now.UnixMilli(),
		DefaultOver: &rpc.OverSpec{
			WindowMs: 5 * 60 * 1000,
			StepMs:   1 * 60 * 1000,
		},
	}

	fmt.Printf("Query ID: %s\n", rpcRequest.QueryId)
	fmt.Printf("Time Range: %d - %d\n", rpcRequest.StartTimeMs, rpcRequest.EndTimeMs)
	fmt.Printf("Default Window: %dms, Step: %dms\n",
		rpcRequest.DefaultOver.WindowMs, rpcRequest.DefaultOver.StepMs)
	fmt.Println()

	fmt.Println("=== Additional Examples ===")
	examples := []string{
		`AVG(MEMORY_USAGE{env="prod"}) OVER(window: 1h, step: 5m) GROUP BY (region)`,
		`TOPK(10, LATENCY) GROUP BY (service)`,
		`RATE(HTTP_REQUESTS{status=~"5.."}) OVER(window: 1m)`,
		`SUM(CPU_USAGE) + AVG(MEMORY_USAGE) OVER(window: 10m)`,
		`QUANTILE(0.95, RESPONSE_TIME) GROUP BY (endpoint)`,
	}

	for i, ex := range examples {
		fmt.Printf("\nExample %d: %s\n", i+1, ex)
		ast, err := dsl.Parse(ex)
		if err != nil {
			fmt.Printf("  Error: %v\n", err)
			continue
		}
		plan, err := planner.PlanAST(ast)
		if err != nil {
			fmt.Printf("  Plan Error: %v\n", err)
			continue
		}
		fmt.Println(planner.FormatPlan(plan, 1))
	}
}
