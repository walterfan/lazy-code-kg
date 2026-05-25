package retriever

import (
	"context"
	"regexp"
	"strings"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

var intentTokenRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_.:]*`)

// IntentParser classifies lightweight natural-language query intent and
// validates entity candidates against the indexed entity table when a store is
// provided. It never calls an LLM.
type IntentParser struct {
	Store store.GraphStore
}

// Parse returns a heuristic QueryIntent for query. repoID may be empty.
func (p *IntentParser) Parse(ctx context.Context, repoID, query string) (model.QueryIntent, error) {
	intent := model.QueryIntent{
		OriginalQuery: query,
		IntentType:    classifyIntent(query),
	}
	tokens := intentTokenRe.FindAllString(query, -1)
	for _, tok := range tokens {
		if isIntentStopword(tok) {
			continue
		}
		if looksLikeEntity(tok) {
			if p.Store == nil {
				intent.Entities = appendUniqueString(intent.Entities, tok)
				continue
			}
			matches, err := p.Store.FindEntities(ctx, repoID, tok)
			if err != nil {
				return intent, err
			}
			if len(matches) > 0 {
				intent.Entities = appendUniqueString(intent.Entities, tok)
				continue
			}
		}
		intent.Keywords = appendUniqueString(intent.Keywords, strings.ToLower(tok))
	}
	return intent, nil
}

func classifyIntent(query string) string {
	q := strings.ToLower(query)
	switch {
	case strings.Contains(q, "who calls ") || strings.Contains(q, "what calls ") ||
		strings.Contains(q, "depends on ") || strings.Contains(q, "impact of ") ||
		strings.Contains(q, "affected by "):
		return "impact"
	case strings.Contains(q, "how does ") || strings.Contains(q, "explain ") ||
		strings.Contains(q, "what is ") || strings.Contains(q, "what's "):
		return "explain"
	case strings.Contains(q, "trace ") || strings.Contains(q, " from ") && strings.Contains(q, " to "):
		return "trace"
	default:
		return "search"
	}
}

func looksLikeEntity(tok string) bool {
	if strings.ContainsAny(tok, ".:") {
		return true
	}
	if tok == "" {
		return false
	}
	r := rune(tok[0])
	return r >= 'A' && r <= 'Z'
}

func isIntentStopword(tok string) bool {
	switch strings.ToLower(tok) {
	case "what", "what's", "who", "calls", "call", "depends", "on", "impact", "of",
		"how", "does", "work", "works", "explain", "is", "trace", "from", "to",
		"the", "a", "an", "and", "or", "in", "for":
		return true
	default:
		return false
	}
}

func appendUniqueString(xs []string, x string) []string {
	if x == "" {
		return xs
	}
	for _, existing := range xs {
		if existing == x {
			return xs
		}
	}
	return append(xs, x)
}
