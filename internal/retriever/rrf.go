package retriever

import (
	"fmt"
	"sort"
	"strings"

	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

// RRFK is the rank-fusion smoothing constant. 60 is the value cited in
// the original Cormack/Clarke/Buettcher paper and is the de facto default
// across hybrid-search systems.
const RRFK = 60

// MergeRRF combines results from multiple sources via Reciprocal Rank
// Fusion. Each source list is assumed to be ordered best-first. The
// returned slice is ordered by fused score descending and capped at
// limit. Each result's `Source` field is rewritten to a comma-joined
// list of contributing sources (e.g. "fulltext,vector"), and the
// metadata key "rrf_explain" is set to a human-readable trace.
//
// limit <= 0 means "return all".
func MergeRRF(limit int, sourceLists ...[]store.ScoredEntity) []store.ScoredEntity {
	type fused struct {
		entity      store.ScoredEntity
		score       float64
		sources     []string
		explanation []string
	}
	byID := map[string]*fused{}

	for _, list := range sourceLists {
		for rank, hit := range list {
			contribution := 1.0 / float64(RRFK+rank+1)
			id := hit.Entity.ID
			f, ok := byID[id]
			if !ok {
				f = &fused{entity: hit}
				byID[id] = f
			}
			f.score += contribution
			f.sources = appendUnique(f.sources, hit.Source)
			f.explanation = append(f.explanation,
				fmt.Sprintf("%s@rank%d=+%.4f", hit.Source, rank+1, contribution))
		}
	}

	out := make([]store.ScoredEntity, 0, len(byID))
	for _, f := range byID {
		merged := f.entity
		merged.Entity.Metadata = cloneMetadata(merged.Entity.Metadata)
		merged.Score = f.score
		merged.Source = strings.Join(f.sources, ",")
		if merged.Entity.Metadata == nil {
			merged.Entity.Metadata = map[string]string{}
		}
		merged.Entity.Metadata["rrf_explain"] = strings.Join(f.explanation, "; ")
		out = append(out, merged)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if limit > 0 && limit < len(out) {
		out = out[:limit]
	}
	return out
}

func appendUnique(xs []string, s string) []string {
	if s == "" {
		return xs
	}
	for _, x := range xs {
		if x == s {
			return xs
		}
	}
	return append(xs, s)
}

func cloneMetadata(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
