package retriever

import (
	"context"
	"fmt"

	"github.com/walterfan/lazy-rabbit-coder/internal/enricher/embedding"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

// VectorIndex is the storage interface VectorRetriever needs. It is the
// vector-relevant subset of store.VectorStore so callers can inject a
// fake in tests.
type VectorIndex interface {
	LookupVecTable(ctx context.Context, provider, model string) (string, int, error)
	SearchVector(ctx context.Context, repoID string, in store.VectorQuery) ([]store.ScoredEntity, error)
}

// VectorRetriever embeds the query string and runs KNN against the
// per-(provider, model) virtual table. It rejects model mismatches with
// the actionable error spelled out in design.md.
type VectorRetriever struct {
	Index    VectorIndex
	Provider embedding.Provider
}

// Search embeds the query and runs vector KNN. repoID="" spans all repos.
func (r *VectorRetriever) Search(ctx context.Context, repoID, query string, limit int) ([]store.ScoredEntity, error) {
	if r.Index == nil {
		return nil, fmt.Errorf("vector retriever: nil index")
	}
	if r.Provider == nil {
		return nil, fmt.Errorf("vector retriever: nil provider")
	}
	if query == "" {
		return nil, fmt.Errorf("vector retriever: empty query")
	}
	if limit <= 0 {
		limit = 10
	}

	tableName, dim, err := r.Index.LookupVecTable(ctx, r.Provider.Name(), r.Provider.Model())
	if err != nil {
		return nil, err
	}

	vectors, err := r.Provider.Embed(ctx, []string{query})
	if err != nil {
		return nil, fmt.Errorf("vector retriever: embed query: %w", err)
	}
	if len(vectors) != 1 {
		return nil, fmt.Errorf("vector retriever: provider returned %d vectors for 1 input", len(vectors))
	}
	if len(vectors[0]) != dim {
		return nil, fmt.Errorf("vector retriever: provider returned dim %d but stored embeddings have dim %d. "+
			"This usually means the provider was reconfigured after embedding; re-embed with the new model or revert config",
			len(vectors[0]), dim)
	}

	return r.Index.SearchVector(ctx, repoID, store.VectorQuery{
		VecTable:    tableName,
		QueryVector: vectors[0],
		Limit:       limit,
	})
}
