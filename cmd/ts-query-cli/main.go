package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/fatih/color"
	"github.com/peterh/liner"

	"github.com/tsdb-fenbu/pkg/completer"
	"github.com/tsdb-fenbu/pkg/dsl"
	"github.com/tsdb-fenbu/pkg/highlight"
	"github.com/tsdb-fenbu/pkg/planner"
)

const (
	historyFile = ".ts_query_history"
	prompt      = "ts-query> "
)

var (
	green   = color.New(color.FgGreen, color.Bold).SprintFunc()
	cyan    = color.New(color.FgCyan, color.Bold).SprintFunc()
	yellow  = color.New(color.FgYellow, color.Bold).SprintFunc()
	red     = color.New(color.FgRed, color.Bold).SprintFunc()
	magenta = color.New(color.FgMagenta, color.Bold).SprintFunc()
	white   = color.New(color.FgWhite).SprintFunc()
)

func main() {
	var serverURL string
	var noColor bool
	var noHighlight bool
	var execute string

	flag.StringVar(&serverURL, "server", "http://localhost:8080", "Backend server URL for suggestions")
	flag.BoolVar(&noColor, "no-color", false, "Disable colored output")
	flag.BoolVar(&noHighlight, "no-highlight", false, "Disable syntax highlighting")
	flag.StringVar(&execute, "exec", "", "Execute a single query and exit")
	flag.Parse()

	if noColor {
		highlight.DisableColor()
		color.NoColor = true
	}

	comp := completer.NewCompleter(
		completer.WithServerURL(completer.BuildSuggestURL(serverURL)),
		completer.WithLocalFallback(true),
	)

	if execute != "" {
		processQuery(execute, noHighlight)
		return
	}

	runInteractive(comp, noHighlight)
}

func runInteractive(comp *completer.Completer, noHighlight bool) {
	line := liner.NewLiner()
	defer line.Close()

	line.SetCtrlCAborts(true)

	line.SetCompleter(func(line string) []string {
		pos := len(line)
		return comp.Complete(line, pos)
	})

	historyPath := filepath.Join(os.Getenv("HOME"), historyFile)
	if f, err := os.Open(historyPath); err == nil {
		line.ReadHistory(f)
		f.Close()
	}

	setupSignalHandler(line, historyPath)

	fmt.Println(cyan("╔════════════════════════════════════════════════════════════╗"))
	fmt.Println(cyan("║      ") + yellow("TSDB Query CLI") + cyan(" - Interactive Query Shell       ") + cyan("║"))
	fmt.Println(cyan("╚════════════════════════════════════════════════════════════╝"))
	fmt.Println()
	fmt.Println(white("  Tab") + "    - Auto-complete")
	fmt.Println(white("  ↑↓") + "     - Navigate history")
	fmt.Println(white("  Ctrl+C") + " - Cancel / Exit")
	fmt.Println(white("  Ctrl+D") + " - Exit")
	fmt.Println()
	fmt.Println(white("Example: ") + green(`SUM(CPU_USAGE) OVER(window: 5m) GROUP BY (hostname)`))
	fmt.Println()

	for {
		input, err := line.Prompt(prompt)
		if err != nil {
			if err == liner.ErrPromptAborted {
				fmt.Println()
				continue
			}
			break
		}

		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}

		if input == "exit" || input == "quit" {
			break
		}

		if input == "help" {
			printHelp()
			continue
		}

		line.AppendHistory(input)
		processQuery(input, noHighlight)
	}

	saveHistory(line, historyPath)
	fmt.Println("\n" + yellow("Goodbye!"))
}

func processQuery(input string, noHighlight bool) {
	var displayInput string
	if !noHighlight {
		displayInput = highlight.Highlight(input)
	} else {
		displayInput = input
	}

	fmt.Printf("\n  %s %s\n", yellow("→"), displayInput)
	fmt.Println()

	ast, err := dsl.Parse(input)
	if err != nil {
		fmt.Printf("  %s %s\n", red("✗ Parse Error:"), err)
		fmt.Println()
		return
	}

	fmt.Printf("  %s\n", green("✓ Parsed AST:"))
	astStr := dsl.FormatAST(ast)
	lines := strings.Split(astStr, "\n")
	for _, l := range lines {
		if l != "" {
			fmt.Printf("      %s\n", white(l))
		}
	}
	fmt.Println()

	plan, err := planner.PlanAST(ast)
	if err != nil {
		fmt.Printf("  %s %s\n", red("✗ Planning Error:"), err)
		fmt.Println()
		return
	}

	fmt.Printf("  %s\n", green("✓ Execution Plan:"))
	planStr := planner.FormatPlan(plan, 1)
	planLines := strings.Split(planStr, "\n")
	for _, l := range planLines {
		if l != "" {
			fmt.Printf("      %s\n", white(l))
		}
	}
	fmt.Println()

	fmt.Println(cyan("  RPC Query Ready for distributed execution"))
	fmt.Println()
}

func printHelp() {
	fmt.Println()
	fmt.Println(cyan("  Available Commands:"))
	fmt.Printf("    %-20s %s\n", yellow("help"), "Show this help")
	fmt.Printf("    %-20s %s\n", yellow("exit/quit"), "Exit the shell")
	fmt.Println()
	fmt.Println(cyan("  Query Syntax Examples:"))
	fmt.Printf("    %s\n", green(`SUM(CPU_USAGE)`))
	fmt.Printf("    %s\n", green(`SUM(CPU_USAGE) OVER(window: 5m)`))
	fmt.Printf("    %s\n", green(`SUM(CPU_USAGE) GROUP BY (hostname)`))
	fmt.Printf("    %s\n", green(`AVG(DERIVATIVE(MEMORY)) OVER(window: 1h) GROUP BY (region)`))
	fmt.Printf("    %s\n", green(`RATE(HTTP_REQUESTS{status=~"5.."})) OVER(window: 1m)`))
	fmt.Printf("    %s\n", green(`TOPK(10, LATENCY) GROUP BY (service)`))
	fmt.Println()
}

func setupSignalHandler(line *liner.State, historyPath string) {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-sigChan
		fmt.Printf("\nReceived signal: %s\n", sig)
		saveHistory(line, historyPath)
		os.Exit(0)
	}()
}

func saveHistory(line *liner.State, historyPath string) {
	if f, err := os.Create(historyPath); err == nil {
		line.WriteHistory(f)
		f.Close()
	}
}
