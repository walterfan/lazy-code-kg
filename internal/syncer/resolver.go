package syncer

import (
	"context"
	"fmt"

	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

// Resolver binds staged cross-file relation candidates to concrete entity IDs.
// It is intentionally best-effort: ambiguous matches become multiple weighted
// edges; no-match rows remain in relations_unresolved for inspection.
type Resolver struct {
	Store store.GraphStore
}

// Resolve runs one full resolver pass for repoID.
func (r *Resolver) Resolve(ctx context.Context, repoID string) (store.ResolveSummary, error) {
	var sum store.ResolveSummary
	if r.Store == nil {
		return sum, fmt.Errorf("resolver: nil store")
	}
	rows, err := r.Store.ListUnresolvedRelations(ctx, repoID)
	if err != nil {
		return sum, err
	}
	for _, row := range rows {
		matches, rule, err := r.Store.FindRelationCandidates(ctx, repoID, row)
		if err != nil {
			return sum, err
		}
		if len(matches) == 0 {
			continue
		}
		if err := r.Store.ResolveUnresolvedRelation(ctx, row, matches, rule); err != nil {
			return sum, err
		}
		sum.ResolvedEdges += len(matches)
	}
	remaining, err := r.Store.CountUnresolvedRelations(ctx, repoID)
	if err != nil {
		return sum, err
	}
	sum.UnresolvedRelations = remaining
	return sum, nil
}
