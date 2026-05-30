package highlight

import (
	"testing"
)

func TestHighlight(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty", ""},
		{"simple metric", "CPU_USAGE"},
		{"aggregation", "SUM(CPU_USAGE)"},
		{"nested function", "AVG(DERIVATIVE(MEMORY))"},
		{"with over clause", "SUM(CPU_USAGE) OVER(window: 5m)"},
		{"with group by", "SUM(CPU_USAGE) GROUP BY (hostname)"},
		{"full query", "SUM(CPU_USAGE) OVER(window: 5m) GROUP BY (hostname)"},
		{"binary expr", "SUM(CPU_USAGE) + AVG(MEMORY_USAGE)"},
		{"with labels", `CPU_USAGE{hostname="server1", env="prod"}`},
		{"with numbers", "TOPK(10, CPU_USAGE)"},
		{"complex", `AVG(RATE(CPU{env=~"prod.*"})) OVER(window: 5m, step: 1m) GROUP BY (region)`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Highlight(tt.input)
			if tt.input == "" && result != "" {
				t.Errorf("Expected empty string, got %q", result)
			}
			if tt.input != "" && result == "" {
				t.Errorf("Expected non-empty result for input %q", tt.input)
			}
			t.Logf("Input:  %s", tt.input)
			t.Logf("Output: %s", result)
		})
	}
}

func TestHighlight_NoColor(t *testing.T) {
	DisableColor()
	defer EnableColor()

	result := Highlight("SUM(CPU_USAGE)")
	if result != "SUM(CPU_USAGE)" {
		t.Errorf("Expected no color output, got %q", result)
	}
}

func TestHighlightLine(t *testing.T) {
	line := "SUM(CPU_USAGE)"
	cursorPos := 5

	result, newPos := HighlightLine(line, cursorPos)
	if result == "" {
		t.Error("Expected highlighted result")
	}
	if newPos != cursorPos {
		t.Errorf("Expected cursor position %d, got %d", cursorPos, newPos)
	}
}
