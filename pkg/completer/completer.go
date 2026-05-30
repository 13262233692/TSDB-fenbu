package completer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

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

type Completer struct {
	serverURL        string
	httpClient       *http.Client
	localCache       map[string][]Suggestion
	cacheMutex       sync.RWMutex
	cacheTTL         time.Duration
	useLocalFallback bool
}

type CompleterOption func(*Completer)

func WithServerURL(url string) CompleterOption {
	return func(c *Completer) {
		c.serverURL = url
	}
}

func WithTimeout(timeout time.Duration) CompleterOption {
	return func(c *Completer) {
		c.httpClient.Timeout = timeout
	}
}

func WithLocalFallback(enabled bool) CompleterOption {
	return func(c *Completer) {
		c.useLocalFallback = enabled
	}
}

func NewCompleter(opts ...CompleterOption) *Completer {
	c := &Completer{
		serverURL:        "http://localhost:8080/api/v1/suggest",
		httpClient:       &http.Client{Timeout: 500 * time.Millisecond},
		localCache:       make(map[string][]Suggestion),
		cacheTTL:         30 * time.Second,
		useLocalFallback: true,
	}

	for _, opt := range opts {
		opt(c)
	}

	return c
}

func (c *Completer) Complete(line string, pos int) []string {
	prefix := extractPrefix(line, pos)
	if prefix == "" {
		return nil
	}

	var suggestions []Suggestion
	var err error

	if c.serverURL != "" {
		suggestions, err = c.fetchFromServer(prefix, line, pos)
		if err != nil && !c.useLocalFallback {
			return nil
		}
	}

	if (err != nil || len(suggestions) == 0) && c.useLocalFallback {
		suggestions = c.localSuggest(prefix, line, pos)
	}

	var result []string
	for _, s := range suggestions {
		result = append(result, s.Text)
	}

	return result
}

func (c *Completer) fetchFromServer(prefix, queryContext string, cursorPos int) ([]Suggestion, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.httpClient.Timeout)
	defer cancel()

	reqBody := SuggestRequest{
		Prefix:    prefix,
		CursorPos: cursorPos,
		Context:   queryContext,
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.serverURL,
		strings.NewReader(string(jsonBody)))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("server error %d: %s", resp.StatusCode, string(body))
	}

	var suggestResp SuggestResponse
	if err := json.NewDecoder(resp.Body).Decode(&suggestResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	c.cacheMutex.Lock()
	c.localCache[prefix] = suggestResp.Suggestions
	c.cacheMutex.Unlock()

	return suggestResp.Suggestions, nil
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
		{Text: "RESAMPLE(", Type: "function", Description: "Resample to different resolution", Score: 80},
		{Text: "PREDICT_LINEAR(", Type: "function", Description: "Predict future values", Score: 75},
	}

	mathFuncs = []Suggestion{
		{Text: "ABS(", Type: "function", Description: "Absolute value", Score: 70},
		{Text: "CEIL(", Type: "function", Description: "Round up to integer", Score: 70},
		{Text: "FLOOR(", Type: "function", Description: "Round down to integer", Score: 70},
		{Text: "ROUND(", Type: "function", Description: "Round to nearest integer", Score: 70},
		{Text: "CLAMP(", Type: "function", Description: "Clamp to range", Score: 65},
		{Text: "CLAMP_MAX(", Type: "function", Description: "Clamp to maximum", Score: 65},
		{Text: "CLAMP_MIN(", Type: "function", Description: "Clamp to minimum", Score: 65},
		{Text: "LOG2(", Type: "function", Description: "Base-2 logarithm", Score: 60},
		{Text: "LOG10(", Type: "function", Description: "Base-10 logarithm", Score: 60},
		{Text: "LN(", Type: "function", Description: "Natural logarithm", Score: 60},
		{Text: "EXP(", Type: "function", Description: "Exponential function", Score: 60},
		{Text: "SQRT(", Type: "function", Description: "Square root", Score: 60},
	}

	clauseKeywords = []Suggestion{
		{Text: "OVER(", Type: "clause", Description: "Specify window", Score: 100},
		{Text: "GROUP BY (", Type: "clause", Description: "Group results by labels", Score: 100},
		{Text: "WITHOUT (", Type: "clause", Description: "Exclude labels from grouping", Score: 80},
		{Text: "WINDOW:", Type: "parameter", Description: "Window parameter", Score: 90},
		{Text: "STEP:", Type: "parameter", Description: "Step parameter", Score: 90},
	}

	commonMetrics = []Suggestion{
		{Text: "CPU_USAGE", Type: "metric", Description: "CPU usage percentage", Score: 50},
		{Text: "MEMORY_USAGE", Type: "metric", Description: "Memory usage", Score: 50},
		{Text: "DISK_IO", Type: "metric", Description: "Disk I/O operations", Score: 45},
		{Text: "NETWORK_IO", Type: "metric", Description: "Network I/O bytes", Score: 45},
		{Text: "HTTP_REQUESTS", Type: "metric", Description: "HTTP request count", Score: 50},
		{Text: "LATENCY", Type: "metric", Description: "Request latency", Score: 50},
		{Text: "ERRORS", Type: "metric", Description: "Error count", Score: 45},
	}

	commonLabels = []Suggestion{
		{Text: "hostname", Type: "label", Description: "Hostname label", Score: 80},
		{Text: "region", Type: "label", Description: "Region label", Score: 75},
		{Text: "env", Type: "label", Description: "Environment label", Score: 75},
		{Text: "service", Type: "label", Description: "Service name label", Score: 70},
		{Text: "instance", Type: "label", Description: "Instance ID label", Score: 70},
		{Text: "device", Type: "label", Description: "Device label", Score: 65},
		{Text: "endpoint", Type: "label", Description: "Endpoint label", Score: 65},
		{Text: "status", Type: "label", Description: "HTTP status label", Score: 60},
	}

	durations = []Suggestion{
		{Text: "5s", Type: "duration", Description: "5 seconds"},
		{Text: "1m", Type: "duration", Description: "1 minute"},
		{Text: "5m", Type: "duration", Description: "5 minutes"},
		{Text: "10m", Type: "duration", Description: "10 minutes"},
		{Text: "30m", Type: "duration", Description: "30 minutes"},
		{Text: "1h", Type: "duration", Description: "1 hour"},
		{Text: "6h", Type: "duration", Description: "6 hours"},
		{Text: "12h", Type: "duration", Description: "12 hours"},
		{Text: "1d", Type: "duration", Description: "1 day"},
		{Text: "7d", Type: "duration", Description: "7 days"},
	}
)

func (c *Completer) localSuggest(prefix, context string, pos int) []Suggestion {
	pos = pos
	upperPrefix := strings.ToUpper(prefix)
	lowerPrefix := strings.ToLower(prefix)

	contextHint := detectContext(context, pos)

	allSuggestions := c.getContextualSuggestions(contextHint)

	var result []Suggestion
	for _, s := range allSuggestions {
		if strings.HasPrefix(strings.ToUpper(s.Text), upperPrefix) ||
			strings.HasPrefix(strings.ToLower(s.Text), lowerPrefix) {
			result = append(result, s)
		}
	}

	for i := range result {
		if len(prefix) < len(result[i].Text) {
			result[i].Text = prefix + result[i].Text[len(prefix):]
		}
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

func (c *Completer) getContextualSuggestions(ctx contextType) []Suggestion {
	switch ctx {
	case ctxAggregation:
		all := make([]Suggestion, 0, len(aggregationFuncs)+len(rangeFuncs))
		all = append(all, aggregationFuncs...)
		all = append(all, rangeFuncs...)
		return all
	case ctxFunction:
		all := make([]Suggestion, 0, len(aggregationFuncs)+len(rangeFuncs)+len(mathFuncs))
		all = append(all, aggregationFuncs...)
		all = append(all, rangeFuncs...)
		all = append(all, mathFuncs...)
		return all
	case ctxLabel:
		return commonLabels
	case ctxDuration:
		return durations
	case ctxMetric:
		all := make([]Suggestion, 0, len(commonMetrics)+len(aggregationFuncs)+len(rangeFuncs)+len(mathFuncs))
		all = append(all, aggregationFuncs...)
		all = append(all, rangeFuncs...)
		all = append(all, mathFuncs...)
		all = append(all, commonMetrics...)
		return all
	default:
		all := make([]Suggestion, 0)
		all = append(all, aggregationFuncs...)
		all = append(all, rangeFuncs...)
		all = append(all, mathFuncs...)
		all = append(all, clauseKeywords...)
		all = append(all, commonMetrics...)
		return all
	}
}

func extractPrefix(line string, pos int) string {
	if pos > len(line) {
		pos = len(line)
	}

	end := pos
	start := pos
	for start > 0 {
		ch := line[start-1]
		if isWordChar(ch) {
			start--
		} else {
			break
		}
	}

	return line[start:end]
}

func isWordChar(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') ||
		(ch >= 'A' && ch <= 'Z') ||
		(ch >= '0' && ch <= '9') ||
		ch == '_'
}

func (c *Completer) GetSuggestions(line string, pos int) ([]Suggestion, error) {
	prefix := extractPrefix(line, pos)
	if prefix == "" {
		return nil, nil
	}

	suggestions, err := c.fetchFromServer(prefix, line, pos)
	if err != nil {
		if c.useLocalFallback {
			return c.localSuggest(prefix, line, pos), nil
		}
		return nil, err
	}

	return suggestions, nil
}

func (c *Completer) SetServerURL(url string) {
	c.serverURL = url
}

func (c *Completer) ClearCache() {
	c.cacheMutex.Lock()
	c.localCache = make(map[string][]Suggestion)
	c.cacheMutex.Unlock()
}

func BuildSuggestURL(baseURL string) string {
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	u, err := url.Parse(baseURL + "api/v1/suggest")
	if err != nil {
		return baseURL
	}
	return u.String()
}
