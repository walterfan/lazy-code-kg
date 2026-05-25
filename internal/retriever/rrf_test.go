package retriever

import (
	"strings"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

func mkHit(id, source string) store.ScoredEntity {
	return store.ScoredEntity{
		Entity: model.CodeEntity{ID: id, Name: id, Metadata: map[string]string{}},
		Source: source,
		Score:  1.0,
	}
}

func TestRRFCombinesSources(t *testing.T) {
	fts := []store.ScoredEntity{mkHit("A", "fulltext"), mkHit("B", "fulltext"), mkHit("C", "fulltext")}
	vec := []store.ScoredEntity{mkHit("B", "vector"), mkHit("D", "vector")}

	out := MergeRRF(10, fts, vec)
	if len(out) != 4 {
		t.Fatalf("want 4 unique entities, got %d", len(out))
	}
	// B is in both lists at rank 2 (fts) and rank 1 (vec) -> highest fused score.
	if out[0].Entity.ID != "B" {
		t.Errorf("expected B first (multi-source winner), got %s", out[0].Entity.ID)
	}
	if !strings.Contains(out[0].Source, "fulltext") || !strings.Contains(out[0].Source, "vector") {
		t.Errorf("B should be tagged with both sources, got %q", out[0].Source)
	}
	if explain := out[0].Entity.Metadata["rrf_explain"]; !strings.Contains(explain, "fulltext@rank2") || !strings.Contains(explain, "vector@rank1") {
		t.Errorf("rrf_explain should trace both contributions, got %q", explain)
	}
}

func TestRRFEmpty(t *testing.T) {
	if got := MergeRRF(10, nil, nil); len(got) != 0 {
		t.Fatalf("empty in -> empty out, got %v", got)
	}
}

func TestRRFRespectsLimit(t *testing.T) {
	a := []store.ScoredEntity{mkHit("A", "fulltext"), mkHit("B", "fulltext"), mkHit("C", "fulltext")}
	out := MergeRRF(2, a)
	if len(out) != 2 {
		t.Fatalf("limit=2 should cap, got %d", len(out))
	}
}

func TestRRFOrderByScore(t *testing.T) {
	// Single source: order should match input order.
	a := []store.ScoredEntity{mkHit("A", "fulltext"), mkHit("B", "fulltext"), mkHit("C", "fulltext")}
	out := MergeRRF(0, a)
	wantOrder := []string{"A", "B", "C"}
	for i, w := range wantOrder {
		if out[i].Entity.ID != w {
			t.Fatalf("at %d: want %s got %s", i, w, out[i].Entity.ID)
		}
	}
}
