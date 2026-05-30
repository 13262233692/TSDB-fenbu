package completer

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExtractPrefix(t *testing.T) {
	tests := []struct {
		name string
		line string
		pos  int
		want string
	}{
		{"empty", "", 0, ""},
		{"start of word", "SU", 2, "SU"},
		{"middle", "SUM(CPU", 7, "CPU"},
		{"after paren", "SUM(", 4, ""},
		{"with underscore", "CPU_USAGE", 5, "CPU_U"},
		{"cursor at end", "SUM(CPU_USAGE", 14, "CPU_USAGE"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractPrefix(tt.line, tt.pos)
			if got != tt.want {
				t.Errorf("extractPrefix(%q, %d) = %q, want %q", tt.line, tt.pos, got, tt.want)
			}
		})
	}
}

func TestLocalSuggest(t *testing.T) {
	c := NewCompleter(WithLocalFallback(true))

	tests := []struct {
		name      string
		prefix    string
		context   string
		wantCount int
	}{
		{"agg sum", "SU", "SU", 1},
		{"agg avg", "AV", "AV", 1},
		{"function rate", "RA", "RA", 1},
		{"function derivative", "DER", "DER", 1},
		{"metric cpu", "CPU", "CPU", 1},
		{"clause over", "OV", "OV", 1},
		{"label host", "host", "CPU_USAGE{host", 1},
		{"unknown xxx", "XXX", "XXX", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := c.localSuggest(tt.prefix, tt.context, len(tt.context))
			if len(got) < tt.wantCount {
				t.Errorf("localSuggest(%q) returned %d suggestions, want at least %d", tt.prefix, len(got), tt.wantCount)
			}
			for _, s := range got {
				t.Logf("  %s (%s) - %s", s.Text, s.Type, s.Description)
			}
		})
	}
}

func TestDetectContext(t *testing.T) {
	tests := []struct {
		name    string
		line    string
		wantCtx contextType
	}{
		{"empty", "", ctxUnknown},
		{"agg start", "SUM(", ctxMetric},
		{"inside label", "CPU_USAGE{", ctxLabel},
		{"inside group by", "GROUP BY (", ctxLabel},
		{"over window", "OVER(window: ", ctxDuration},
		{"metric", "SUM(CPU_USAGE) GRO", ctxUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := detectContext(tt.line, len(tt.line))
			if got != tt.wantCtx {
				t.Errorf("detectContext(%q) = %d, want %d", tt.line, got, tt.wantCtx)
			}
		})
	}
}

func TestFindLastFunction(t *testing.T) {
	tests := []struct {
		name string
		line string
		want string
	}{
		{"empty", "", ""},
		{"sum", "SUM(", "SUM"},
		{"sum group by", "SUM(CPU_USAGE) GROUP BY (", "GROUP BY"},
		{"avg over", "AVG(CPU) OVER(", "OVER"},
		{"nested", "AVG(DERIVATIVE(MEMORY))", "DERIVATIVE"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := findLastFunction(tt.line)
			if got != tt.want {
				t.Errorf("findLastFunction(%q) = %q, want %q", tt.line, got, tt.want)
			}
		})
	}
}

func TestComplete(t *testing.T) {
	c := NewCompleter(
		WithServerURL(""),
		WithLocalFallback(true),
	)

	tests := []struct {
		name    string
		line    string
		pos     int
		wantMin int
	}{
		{"empty", "", 0, 0},
		{"sum agg", "SU", 2, 1},
		{"rate func", "RA", 2, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := c.Complete(tt.line, tt.pos)
			if got == nil && tt.wantMin > 0 {
				t.Errorf("Complete(%q) returned nil, want at least %d suggestions", tt.line, tt.wantMin)
			}
		})
	}
}

func TestFetchFromServer(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/suggest" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		var req SuggestRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode error: %v", err)
		}

		resp := SuggestResponse{
			Suggestions: []Suggestion{
				{Text: req.Prefix + "_SUGGESTION", Type: "test", Description: "test suggestion"},
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer mockServer.Close()

	c := NewCompleter(WithServerURL(mockServer.URL + "/api/v1/suggest"))

	suggestions, err := c.fetchFromServer("SU", "SUM", 2)
	if err != nil {
		t.Fatalf("fetchFromServer error: %v", err)
	}

	if len(suggestions) != 1 {
		t.Errorf("want 1 suggestion, got %d", len(suggestions))
	}
}

func TestBuildSuggestURL(t *testing.T) {
	tests := []struct {
		name string
		base string
		want string
	}{
		{"with slash", "http://localhost:8080/", "http://localhost:8080/api/v1/suggest"},
		{"without slash", "http://localhost:8080", "http://localhost:8080/api/v1/suggest"},
		{"with path", "http://localhost:8080/v1", "http://localhost:8080/v1/api/v1/suggest"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildSuggestURL(tt.base)
			if got != tt.want {
				t.Errorf("BuildSuggestURL(%q) = %q, want %q", tt.base, got, tt.want)
			}
		})
	}
}

func TestCompleterOptions(t *testing.T) {
	c := NewCompleter(
		WithServerURL("http://example.com"),
		WithLocalFallback(false),
	)

	if c.serverURL != "http://example.com" {
		t.Errorf("unexpected server URL: %s", c.serverURL)
	}

	if c.useLocalFallback {
		t.Error("local fallback should be disabled")
	}
}

func TestGetSuggestions(t *testing.T) {
	c := NewCompleter(
		WithServerURL(""),
		WithLocalFallback(true),
	)

	suggestions, err := c.GetSuggestions("SUM(CPU", 7)
	if err != nil {
		t.Fatalf("GetSuggestions error: %v", err)
	}

	if len(suggestions) == 0 {
		t.Error("expected suggestions")
	}
}
