// Package retriever implements code retrieval. Tier-1 ships an FTS5
// keyword retriever; vector and graph retrieval land in later changes.
package retriever

import (
	"context"
	"fmt"
	"strings"

	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

// KeywordSearcher is satisfied by *sqlite.DB.
type KeywordSearcher interface {
	SearchEntities(ctx context.Context, repoID, query string, limit int) ([]store.ScoredEntity, error)
}

// FTSRetriever runs FTS5 keyword queries via the store layer and returns
// source-tagged scored entities.
type FTSRetriever struct {
	Store KeywordSearcher
}

// Search runs an FTS5 query. RepoID may be empty to search across all repos
// in the DB.
func (r *FTSRetriever) Search(ctx context.Context, repoID, query string, limit int) ([]store.ScoredEntity, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("empty query")
	}
	if limit <= 0 {
		limit = 10
	}
	return r.Store.SearchEntities(ctx, repoID, q, limit)
}
