package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"

	"github.com/tsdb-fenbu/pkg/dsl"
)

type SuggestRequest struct {
	Prefix    string `json:"prefix"`
	CursorPos int    `json:"cursor_pos"`
	Context   string `json:"context"`
}

type Suggestion struct {
	Text        string `json:"text"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Score       int    `json:"score,omitempty"`
}

type SuggestResponse struct {
	Suggestions []Suggestion `json:"suggestions"`
	QueryID     string       `json:"query_id,omitempty"`
}

var (
	aggregationFuncs = []Suggestion{
		{Text: "SUM(", Type: "aggregation", Description: "Calculate sum of values", Score: 100},
		{Text: "AVG(", Type: "aggregation", Description: "Calculate average of values", Score: 100},
		{Text: "COUNT(", Type: "aggregation", Description: "Count number of values", Score: 100},
		{Text: "MIN(", Type: "aggregation", Description: "Find minimum value", Score: 100},
		{Text: "MAX(", Type: "aggregation", Description: "Find maximum value", Score: 100},
		{Text: "TOPK(", Type: "aggregation", Description: "Top K values by label", Score: 90},
		{Text: "BOTTOMK(", Type: "aggregation", Description: "Bottom K values by label", Score: 90},
		{Text: "QUANTILE(", Type: "aggregation", Description: "Calculate quantile", Score: 90},
	}

	rangeFuncs = []Suggestion{
		{Text: "RATE(", Type: "function", Description: "Calculate per-second rate", Score: 100},
		{Text: "DERIVATIVE(", Type: "function", Description: "Calculate derivative", Score: 90},
		{Text: "INCREASE(", Type: "function", Description: "Calculate increase", Score: 90},
		{Text: "IRATE(", Type: "function", Description: "Calculate instant rate", Score: 85},
	}

	allMetrics = []Suggestion{
		{Text: "CPU_USAGE", Type: "metric", Description: "CPU usage percentage", Score: 50},
		{Text: "MEMORY_USAGE", Type: "metric", Description: "Memory usage bytes", Score: 50},
		{Text: "DISK_READ", Type: "metric", Description: "Disk read operations", Score: 45},
		{Text: "DISK_WRITE", Type: "metric", Description: "Disk write operations", Score: 45},
		{Text: "NETWORK_RX", Type: "metric", Description: "Network received bytes", Score: 45},
		{Text: "NETWORK_TX", Type: "metric", Description: "Network transmitted bytes", Score: 45},
		{Text: "HTTP_REQUESTS", Type: "metric", Description: "HTTP request count", Score: 50},
		{Text: "HTTP_ERRORS", Type: "metric", Description: "HTTP error count", Score: 50},
		{Text: "REQUEST_LATENCY", Type: "metric", Description: "Request latency in ms", Score: 50},
		{Text: "QUEUE_SIZE", Type: "metric", Description: "Queue pending items", Score: 40},
		{Text: "THREAD_COUNT", Type: "metric", Description: "Active thread count", Score: 40},
		{Text: "GC_PAUSE", Type: "metric", Description: "GC pause duration", Score: 40},
	}

	allLabels = []Suggestion{
		{Text: "hostname", Type: "label", Description: "Hostname", Score: 80},
		{Text: "region", Type: "label", Description: "Cloud region", Score: 75},
		{Text: "zone", Type: "label", Description: "Availability zone", Score: 70},
		{Text: "env", Type: "label", Description: "Environment (prod/staging/dev)", Score: 75},
		{Text: "service", Type: "label", Description: "Service name", Score: 70},
		{Text: "instance", Type: "label", Description: "Instance ID", Score: 70},
		{Text: "pod", Type: "label", Description: "Kubernetes pod name", Score: 65},
		{Text: "namespace", Type: "label", Description: "Kubernetes namespace", Score: 65},
		{Text: "app", Type: "label", Description: "Application name", Score: 70},
		{Text: "version", Type: "label", Description: "Application version", Score: 60},
		{Text: "device", Type: "label", Description: "Device name", Score: 65},
		{Text: "endpoint", Type: "label", Description: "API endpoint", Score: 65},
		{Text: "method", Type: "label", Description: "HTTP method", Score: 60},
		{Text: "status", Type: "label", Description: "HTTP status code", Score: 60},
		{Text: "user", Type: "label", Description: "User ID", Score: 55},
		{Text: "tenant", Type: "label", Description: "Tenant ID", Score: 55},
	}

	durations = []Suggestion{
		{Text: "1s", Type: "duration", Description: "1 second"},
		{Text: "5s", Type: "duration", Description: "5 seconds"},
		{Text: "15s", Type: "duration", Description: "15 seconds"},
		{Text: "30s", Type: "duration", Description: "30 seconds"},
		{Text: "1m", Type: "duration", Description: "1 minute"},
		{Text: "5m", Type: "duration", Description: "5 minutes"},
		{Text: "10m", Type: "duration", Description: "10 minutes"},
		{Text: "15m", Type: "duration", Description: "15 minutes"},
		{Text: "30m", Type: "duration", Description: "30 minutes"},
		{Text: "1h", Type: "duration", Description: "1 hour"},
		{Text: "2h", Type: "duration", Description: "2 hours"},
		{Text: "6h", Type: "duration", Description: "6 hours"},
		{Text: "12h", Type: "duration", Description: "12 hours"},
		{Text: "1d", Type: "duration", Description: "1 day"},
		{Text: "7d", Type: "duration", Description: "7 days"},
		{Text: "30d", Type: "duration", Description: "30 days"},
	}
)

func main() {
	var port int
	flag.IntVar(&port, "port", 8080, "Server port")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/suggest", handleSuggest)
	mux.HandleFunc("/api/v1/health", handleHealth)

	addr := fmt.Sprintf(":%d", port)
	log.Printf("Mock TSDB Suggest Server starting on %s", addr)
	log.Printf("  POST /api/v1/suggest - Suggestion endpoint")
	log.Printf("  GET  /api/v1/health - Health check")
	log.Fatal(http.ListenAndServe(addr, mux))
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func handleSuggest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req SuggestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("Invalid request body: %v", err), http.StatusBadRequest)
		return
	}

	suggestions := getSuggestions(req)

	resp := SuggestResponse{
		Suggestions: suggestions,
		QueryID:     fmt.Sprintf("q-%d", len(suggestions)),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)

	log.Printf("Suggest: prefix=%q, context=%q, returned %d suggestions",
		req.Prefix, req.Context, len(suggestions))
}

func getSuggestions(req SuggestRequest) []Suggestion {
	prefixUpper := strings.ToUpper(req.Prefix)
	prefixLower := strings.ToLower(req.Prefix)

	ctx := detectContext(req.Context, req.CursorPos)

	var candidates []Suggestion

	switch ctx {
	case ctxLabel:
		candidates = allLabels
	case ctxDuration:
		candidates = durations
	case ctxMetric:
		candidates = append(append(append([]Suggestion{}, aggregationFuncs...), rangeFuncs...), allMetrics...)
	case ctxAggregation:
		candidates = append(append([]Suggestion{}, aggregationFuncs...), rangeFuncs...)
	default:
		candidates = append(append(append([]Suggestion{}, aggregationFuncs...), rangeFuncs...), allMetrics...)
	}

	var result []Suggestion
	for _, s := range candidates {
		if strings.HasPrefix(strings.ToUpper(s.Text), prefixUpper) ||
			strings.HasPrefix(strings.ToLower(s.Text), prefixLower) {
			s.Text = req.Prefix + s.Text[len(req.Prefix):]
			result = append(result, s)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Score > result[j].Score
	})

	if len(result) > 10 {
		result = result[:10]
	}

	return result
}

type contextType int

const (
	ctxUnknown contextType = iota
	ctxAggregation
	ctxFunction
	ctxLabel
	ctxDuration
	ctxMetric
)

func detectContext(line string, pos int) contextType {
	if pos > len(line) {
		pos = len(line)
	}
	before := line[:pos]

	upperBefore := strings.ToUpper(before)
	if strings.Contains(upperBefore, "WINDOW:") || strings.Contains(upperBefore, "STEP:") {
		return ctxDuration
	}

	if strings.Contains(before, "{") && !strings.Contains(before, "}") {
		return ctxLabel
	}

	parenCount := strings.Count(before, "(") - strings.Count(before, ")")
	if parenCount > 0 {
		lastFunc := findLastFunction(before)
		if lastFunc == "GROUP BY" || lastFunc == "WITHOUT" {
			return ctxLabel
		}
		return ctxMetric
	}

	return ctxUnknown
}

func findLastFunction(line string) string {
	re := dsl.NewLexer(line)
	tokens := re.Tokenize()

	var lastKw string
	for _, tok := range tokens {
		if tok.Type >= dsl.TokenSum && tok.Type <= dsl.TokenHistogramQuantile {
			lastKw = strings.ToUpper(tok.Value)
		} else if tok.Type == dsl.TokenGroup {
			lastKw = "GROUP BY"
		} else if tok.Type == dsl.TokenWithout {
			lastKw = "WITHOUT"
		} else if tok.Type == dsl.TokenOver {
			lastKw = "OVER"
		}
	}

	return lastKw
}
