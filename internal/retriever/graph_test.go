package retriever

import (
	"context"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

type fakeGraphStore struct {
	entities map[string]model.CodeEntity
	edges    []store.GraphEdge
}

func (f fakeGraphStore) GetEntity(_ context.Context, id string) (model.CodeEntity, error) {
	return f.entities[id], nil
}
func (f fakeGraphStore) NeighborEdges(_ context.Context, entityID string, types []model.RelationType, direction store.GraphDirection) ([]store.GraphEdge, error) {
	var out []store.GraphEdge
	for _, e := range f.edges {
		if len(types) > 0 && !relationTypeAllowed(e.Type, types) {
			continue
		}
		if (direction == store.GraphOutgoing || direction == store.GraphBoth || direction == "") && e.SourceID == entityID {
			out = append(out, e)
		}
		if (direction == store.GraphIncoming || direction == store.GraphBoth || direction == "") && e.TargetID == entityID {
			out = append(out, e)
		}
	}
	return out, nil
}
func (f fakeGraphStore) ListUnresolvedRelations(context.Context, string) ([]model.UnresolvedRelation, error) {
	return nil, nil
}
func (f fakeGraphStore) ResolveUnresolvedRelation(context.Context, model.UnresolvedRelation, []model.CodeEntity, string) error {
	return nil
}
func (f fakeGraphStore) CountUnresolvedRelations(context.Context, string) (int, error) { return 0, nil }
func (f fakeGraphStore) FindRelationCandidates(context.Context, string, model.UnresolvedRelation) ([]model.CodeEntity, string, error) {
	return nil, "", nil
}
func (f fakeGraphStore) FindEntities(context.Context, string, string) ([]model.CodeEntity, error) {
	return nil, nil
}

func TestGraphRetrieverMaxHops(t *testing.T) {
	gr := GraphRetriever{Store: testGraph()}
	res, err := gr.Expand(context.Background(), []model.CodeEntity{entity("a")}, GraphOptions{MaxHops: 1, Direction: store.GraphOutgoing})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := nodeIDs(res.SubGraph)["c"]; ok {
		t.Fatalf("maxHops=1 should not include c: %+v", res.SubGraph.Nodes)
	}
	if _, ok := nodeIDs(res.SubGraph)["b"]; !ok {
		t.Fatalf("expected b in graph: %+v", res.SubGraph.Nodes)
	}
}

func TestGraphRetrieverRelationFilter(t *testing.T) {
	gr := GraphRetriever{Store: testGraph()}
	res, err := gr.Expand(context.Background(), []model.CodeEntity{entity("a")}, GraphOptions{
		MaxHops:       2,
		Direction:     store.GraphOutgoing,
		RelationTypes: []model.RelationType{model.RelationCalls},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := nodeIDs(res.SubGraph)["d"]; ok {
		t.Fatalf("DEPENDS_ON edge should be filtered out: %+v", res.SubGraph.Nodes)
	}
}

func TestGraphRetrieverDirectionIncoming(t *testing.T) {
	gr := GraphRetriever{Store: testGraph()}
	res, err := gr.Expand(context.Background(), []model.CodeEntity{entity("b")}, GraphOptions{MaxHops: 1, Direction: store.GraphIncoming})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := nodeIDs(res.SubGraph)["a"]; !ok {
		t.Fatalf("incoming from b should include a: %+v", res.SubGraph.Nodes)
	}
}

func TestGraphRetrieverDistanceScore(t *testing.T) {
	gr := GraphRetriever{Store: testGraph()}
	res, err := gr.Expand(context.Background(), []model.CodeEntity{entity("a")}, GraphOptions{MaxHops: 2, Direction: store.GraphOutgoing})
	if err != nil {
		t.Fatal(err)
	}
	score := map[string]float64{}
	for _, hit := range res.Results {
		score[hit.Entity.ID] = hit.Score
	}
	if !(score["b"] > score["c"]) {
		t.Fatalf("expected one-hop b score > two-hop c score, got b=%v c=%v", score["b"], score["c"])
	}
}

func TestRRFThreeSourceMerge(t *testing.T) {
	fts := []store.ScoredEntity{mkHit("A", "fulltext")}
	vec := []store.ScoredEntity{mkHit("A", "vector")}
	graph := []store.ScoredEntity{mkHit("A", "graph"), mkHit("B", "graph")}
	out := MergeRRF(10, fts, vec, graph)
	if len(out) != 2 {
		t.Fatalf("got %d results", len(out))
	}
	if out[0].Entity.ID != "A" || out[0].Source != "fulltext,vector,graph" {
		t.Fatalf("unexpected merged result: %+v", out[0])
	}
}

func testGraph() fakeGraphStore {
	return fakeGraphStore{
		entities: map[string]model.CodeEntity{
			"a": entity("a"),
			"b": entity("b"),
			"c": entity("c"),
			"d": entity("d"),
		},
		edges: []store.GraphEdge{
			{SourceID: "a", TargetID: "b", Type: model.RelationCalls, Weight: 1},
			{SourceID: "b", TargetID: "c", Type: model.RelationCalls, Weight: 1},
			{SourceID: "a", TargetID: "d", Type: model.RelationDependsOn, Weight: 1},
		},
	}
}

func entity(id string) model.CodeEntity {
	return model.CodeEntity{ID: id, Name: id, Metadata: map[string]string{"qualified_name": id}}
}

func nodeIDs(g model.SubGraph) map[string]bool {
	out := map[string]bool{}
	for _, n := range g.Nodes {
		out[n.ID] = true
	}
	return out
}

func relationTypeAllowed(t model.RelationType, allowed []model.RelationType) bool {
	for _, a := range allowed {
		if a == t {
			return true
		}
	}
	return false
}
