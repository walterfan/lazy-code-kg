package retriever

import (
	"context"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

type fakeIntentStore struct {
	known map[string]bool
}

func (f fakeIntentStore) FindEntities(_ context.Context, _, ref string) ([]model.CodeEntity, error) {
	if f.known[ref] {
		return []model.CodeEntity{{ID: ref, Name: ref}}, nil
	}
	return nil, nil
}
func (f fakeIntentStore) ListUnresolvedRelations(context.Context, string) ([]model.UnresolvedRelation, error) {
	return nil, nil
}
func (f fakeIntentStore) ResolveUnresolvedRelation(context.Context, model.UnresolvedRelation, []model.CodeEntity, string) error {
	return nil
}
func (f fakeIntentStore) CountUnresolvedRelations(context.Context, string) (int, error) {
	return 0, nil
}
func (f fakeIntentStore) FindRelationCandidates(context.Context, string, model.UnresolvedRelation) ([]model.CodeEntity, string, error) {
	return nil, "", nil
}
func (f fakeIntentStore) GetEntity(context.Context, string) (model.CodeEntity, error) {
	return model.CodeEntity{}, nil
}
func (f fakeIntentStore) NeighborEdges(context.Context, string, []model.RelationType, store.GraphDirection) ([]store.GraphEdge, error) {
	return nil, nil
}

func TestIntentParserClassifiesImpact(t *testing.T) {
	p := IntentParser{Store: fakeIntentStore{known: map[string]bool{"Service.Start": true}}}
	got, err := p.Parse(context.Background(), "", "what depends on Service.Start")
	if err != nil {
		t.Fatal(err)
	}
	if got.IntentType != "impact" {
		t.Fatalf("intent = %q", got.IntentType)
	}
	if len(got.Entities) != 1 || got.Entities[0] != "Service.Start" {
		t.Fatalf("entities = %+v", got.Entities)
	}
}

func TestIntentParserClassifiesExplain(t *testing.T) {
	p := IntentParser{Store: fakeIntentStore{known: map[string]bool{"Authenticator": true}}}
	got, err := p.Parse(context.Background(), "", "explain how Authenticator works")
	if err != nil {
		t.Fatal(err)
	}
	if got.IntentType != "explain" {
		t.Fatalf("intent = %q", got.IntentType)
	}
	if len(got.Entities) != 1 || got.Entities[0] != "Authenticator" {
		t.Fatalf("entities = %+v", got.Entities)
	}
}

func TestIntentParserDefaultsToSearch(t *testing.T) {
	got, err := (&IntentParser{}).Parse(context.Background(), "", "session token")
	if err != nil {
		t.Fatal(err)
	}
	if got.IntentType != "search" {
		t.Fatalf("intent = %q", got.IntentType)
	}
}

func TestIntentParserDropsUnknownCandidate(t *testing.T) {
	p := IntentParser{Store: fakeIntentStore{known: map[string]bool{"Known": true}}}
	got, err := p.Parse(context.Background(), "", "explain Known Unknown")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entities) != 1 || got.Entities[0] != "Known" {
		t.Fatalf("entities = %+v", got.Entities)
	}
}
