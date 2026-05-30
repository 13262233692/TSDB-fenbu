package highlight

import (
	"regexp"
	"strings"

	"github.com/fatih/color"
)

var (
	colorKeyword  = color.New(color.FgCyan, color.Bold)
	colorFunction = color.New(color.FgMagenta, color.Bold)
	colorAggFunc  = color.New(color.FgYellow, color.Bold)
	colorMetric   = color.New(color.FgGreen)
	colorString   = color.New(color.FgRed)
	colorNumber   = color.New(color.FgBlue)
	colorOperator = color.New(color.FgWhite, color.Bold)
	colorLabel    = color.New(color.FgHiCyan)
	colorClause   = color.New(color.FgHiMagenta)
	colorPunct    = color.New(color.FgHiBlack)
	colorNormal   = color.New(color.FgWhite)
)

var keywordPatterns = []struct {
	pattern *regexp.Regexp
	color   *color.Color
}{}

func init() {
	keywords := []string{
		"SUM", "AVG", "COUNT", "MIN", "MAX", "TOPK", "BOTTOMK", "QUANTILE",
		"RATE", "DERIVATIVE", "INCREASE", "IRATE", "RESAMPLE", "PREDICT_LINEAR",
		"STDDEV", "STDVAR", "ABS", "CEIL", "FLOOR", "ROUND", "CLAMP",
		"CLAMP_MAX", "CLAMP_MIN", "LOG2", "LOG10", "LN", "EXP", "SQRT", "TIME",
		"HISTOGRAM_QUANTILE",
	}

	aggKeywords := []string{"SUM", "AVG", "COUNT", "MIN", "MAX", "TOPK", "BOTTOMK", "QUANTILE"}

	clauseKeywords := []string{"OVER", "GROUP", "BY", "WITHOUT", "WINDOW", "STEP", "AND", "OR"}

	aggSet := make(map[string]bool)
	for _, k := range aggKeywords {
		aggSet[k] = true
	}

	clauseSet := make(map[string]bool)
	for _, k := range clauseKeywords {
		clauseSet[k] = true
	}

	for _, kw := range keywords {
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(kw) + `\b`)
		if aggSet[kw] {
			keywordPatterns = append(keywordPatterns, struct {
				pattern *regexp.Regexp
				color   *color.Color
			}{re, colorAggFunc})
		} else {
			keywordPatterns = append(keywordPatterns, struct {
				pattern *regexp.Regexp
				color   *color.Color
			}{re, colorFunction})
		}
	}

	for _, kw := range clauseKeywords {
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(kw) + `\b`)
		keywordPatterns = append(keywordPatterns, struct {
			pattern *regexp.Regexp
			color   *color.Color
		}{re, colorClause})
	}
}

type token struct {
	text  string
	start int
	end   int
	color *color.Color
}

func Highlight(query string) string {
	if query == "" {
		return ""
	}

	tokens := tokenize(query)
	tokens = mergeTokens(tokens)
	return renderTokens(query, tokens)
}

func tokenize(query string) []token {
	var tokens []token

	for _, kp := range keywordPatterns {
		matches := kp.pattern.FindAllStringIndex(query, -1)
		for _, m := range matches {
			tokens = append(tokens, token{
				text:  query[m[0]:m[1]],
				start: m[0],
				end:   m[1],
				color: kp.color,
			})
		}
	}

	strRe := regexp.MustCompile(`"[^"\\]*(?:\\.[^"\\]*)*"`)
	matches := strRe.FindAllStringIndex(query, -1)
	for _, m := range matches {
		tokens = append(tokens, token{
			text:  query[m[0]:m[1]],
			start: m[0],
			end:   m[1],
			color: colorString,
		})
	}

	numRe := regexp.MustCompile(`\b\d+\.?\d*[smhdwy]?\b`)
	matches = numRe.FindAllStringIndex(query, -1)
	for _, m := range matches {
		isKeyword := false
		for _, t := range tokens {
			if m[0] >= t.start && m[1] <= t.end {
				isKeyword = true
				break
			}
		}
		if !isKeyword {
			tokens = append(tokens, token{
				text:  query[m[0]:m[1]],
				start: m[0],
				end:   m[1],
				color: colorNumber,
			})
		}
	}

	labelRe := regexp.MustCompile(`(\w+)\s*(=~|!=~|!=|=)\s*"`)
	matches = labelRe.FindAllStringSubmatchIndex(query, -1)
	for _, m := range matches {
		nameStart, nameEnd := m[2], m[3]
		isOverlap := false
		for _, t := range tokens {
			if (nameStart >= t.start && nameStart < t.end) ||
				(nameEnd > t.start && nameEnd <= t.end) {
				isOverlap = true
				break
			}
		}
		if !isOverlap {
			tokens = append(tokens, token{
				text:  query[nameStart:nameEnd],
				start: nameStart,
				end:   nameEnd,
				color: colorLabel,
			})
		}
	}

	metricRe := regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\s*[{(]`)
	matches = metricRe.FindAllStringSubmatchIndex(query, -1)
	for _, m := range matches {
		nameStart, nameEnd := m[2], m[3]
		isOverlap := false
		for _, t := range tokens {
			if (nameStart >= t.start && nameStart < t.end) ||
				(nameEnd > t.start && nameEnd <= t.end) {
				isOverlap = true
				break
			}
		}
		if !isOverlap {
			tokens = append(tokens, token{
				text:  query[nameStart:nameEnd],
				start: nameStart,
				end:   nameEnd,
				color: colorMetric,
			})
		}
	}

	punctRe := regexp.MustCompile(`[(){},:]`)
	matches = punctRe.FindAllStringIndex(query, -1)
	for _, m := range matches {
		tokens = append(tokens, token{
			text:  query[m[0]:m[1]],
			start: m[0],
			end:   m[1],
			color: colorPunct,
		})
	}

	opRe := regexp.MustCompile(`[+\-*/]`)
	matches = opRe.FindAllStringIndex(query, -1)
	for _, m := range matches {
		tokens = append(tokens, token{
			text:  query[m[0]:m[1]],
			start: m[0],
			end:   m[1],
			color: colorOperator,
		})
	}

	return tokens
}

func mergeTokens(tokens []token) []token {
	if len(tokens) == 0 {
		return tokens
	}

	for i := 0; i < len(tokens); i++ {
		for j := 0; j < len(tokens); j++ {
			if i == j {
				continue
			}
			if tokens[i].start <= tokens[j].start && tokens[i].end >= tokens[j].end {
				tokens = append(tokens[:j], tokens[j+1:]...)
				if j < i {
					i--
				}
				j--
			}
		}
	}

	return tokens
}

func renderTokens(query string, tokens []token) string {
	if len(tokens) == 0 {
		return query
	}

	var sb strings.Builder
	lastEnd := 0

	for i := 0; i < len(tokens); i++ {
		for j := i + 1; j < len(tokens); j++ {
			if tokens[j].start < tokens[i].start {
				tokens[i], tokens[j] = tokens[j], tokens[i]
			}
		}
	}

	for _, tok := range tokens {
		if tok.start > lastEnd {
			sb.WriteString(query[lastEnd:tok.start])
		}
		sb.WriteString(tok.color.Sprint(tok.text))
		lastEnd = tok.end
	}

	if lastEnd < len(query) {
		sb.WriteString(query[lastEnd:])
	}

	return sb.String()
}

func HighlightLine(line string, cursorPos int) (string, int) {
	return Highlight(line), cursorPos
}

func DisableColor() {
	color.NoColor = true
}

func EnableColor() {
	color.NoColor = false
}
