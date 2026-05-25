package retriever

import (
	"context"
	"strings"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

type fakeProvider struct {
	name  string
	model string
	dim   int
	vec   []float32
	err   error
}

func (f *fakeProvider) Name() string   { return f.name }
func (f *fakeProvider) Model() string  { return f.model }
func (f *fakeProvider) Dimension() int { return f.dim }
func (f *fakeProvider) Embed(_ context.Context, _ []string) ([][]float32, error) {
	if f.err != nil {
		return nil, f.err
	}
	return [][]float32{f.vec}, nil
}

type fakeIndex struct {
	table string
	dim   int
	hits  []store.ScoredEntity
	err   error
}

func (f *fakeIndex) LookupVecTable(_ context.Context, _, _ string) (string, int, error) {
	return f.table, f.dim, f.err
}
func (f *fakeIndex) SearchVector(_ context.Context, _ string, _ store.VectorQuery) ([]store.ScoredEntity, error) {
	return f.hits, nil
}

func TestVectorRetrieverHappyPath(t *testing.T) {
	idx := &fakeIndex{
		table: "vec_chunks_p_m",
		dim:   3,
		hits:  []store.ScoredEntity{{Entity: model.CodeEntity{ID: "e1", Name: "Foo"}, Source: "vector", Score: -0.1}},
	}
	r := &VectorRetriever{Index: idx, Provider: &fakeProvider{name: "p", model: "m", dim: 3, vec: []float32{0.1, 0.2, 0.3}}}

	hits, err := r.Search(context.Background(), "", "anything", 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 1 || hits[0].Entity.ID != "e1" {
		t.Fatalf("unexpected hits: %+v", hits)
	}
}

func TestVectorRetrieverMissingModelError(t *testing.T) {
	missing := &fakeIndex{err: errMissing}
	r := &VectorRetriever{Index: missing, Provider: &fakeProvider{name: "p", model: "m", dim: 3, vec: []float32{0, 0, 0}}}
	_, err := r.Search(context.Background(), "", "q", 5)
	if err == nil || !strings.Contains(err.Error(), "no embeddings exist") {
		t.Fatalf("expected actionable missing-model error, got %v", err)
	}
}

func TestVectorRetrieverDimensionMismatch(t *testing.T) {
	idx := &fakeIndex{table: "t", dim: 4}
	r := &VectorRetriever{Index: idx, Provider: &fakeProvider{name: "p", model: "m", dim: 3, vec: []float32{1, 2, 3}}}
	_, err := r.Search(context.Background(), "", "q", 5)
	if err == nil || !strings.Contains(err.Error(), "dim 3") || !strings.Contains(err.Error(), "dim 4") {
		t.Fatalf("expected dim mismatch error, got %v", err)
	}
}

// errMissing mimics the error returned by sqlite.LookupVecTable when no
// vec table exists for the configured (provider, model). The retriever
// must surface it verbatim.
var errMissing = stringError("no embeddings exist for provider \"p\" model \"m\". Run `codekg embed --provider p --model m` first")

type stringError string

func (s stringError) Error() string { return string(s) }
