package syncer

import (
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
)

func TestBuildUnresolvedRelationsStagesGoCall(t *testing.T) {
	src := []byte(`package main
import "fmt"
func Run() {
    fmt.Println("x")
}
`)
	entities := []model.CodeEntity{{
		ID: "run", Name: "Run", Type: model.EntityTypeFunction,
		FilePath: "main.go", StartLine: 3, EndLine: 5,
	}}
	got := buildUnresolvedRelations(entities, nil, src)
	if len(got) != 1 {
		t.Fatalf("expected 1 unresolved call, got %d: %+v", len(got), got)
	}
	if got[0].SourceID != "run" || got[0].TargetName != "Println" || got[0].TargetQualified != "fmt.Println" || got[0].Type != model.RelationCalls {
		t.Fatalf("unexpected relation: %+v", got[0])
	}
}

func TestBuildUnresolvedRelationsStagesSyntheticExtends(t *testing.T) {
	entities := []model.CodeEntity{
		{ID: "worker", Name: "Worker", Type: model.EntityTypeClass, FilePath: "worker.py", Metadata: map[string]string{"qualified_name": "app.Worker"}},
		{ID: "base-synth", Name: "Base", Type: model.EntityTypeClass, FilePath: "@types/Base", Metadata: map[string]string{"qualified_name": "Base"}},
	}
	relations := []model.CodeRelation{{SourceID: "worker", TargetID: "base-synth", Type: model.RelationExtends, Context: "Base"}}
	got := buildUnresolvedRelations(entities, relations, nil)
	if len(got) != 1 {
		t.Fatalf("expected 1 unresolved extends, got %d: %+v", len(got), got)
	}
	if got[0].Type != model.RelationExtends || got[0].TargetName != "Base" {
		t.Fatalf("unexpected relation: %+v", got[0])
	}
}

func TestBuildUnresolvedRelationsSkipsFunctionDeclarationSelfCall(t *testing.T) {
	src := []byte(`package main
func Run() {}
`)
	entities := []model.CodeEntity{{
		ID: "run", Name: "Run", Type: model.EntityTypeFunction,
		FilePath: "main.go", StartLine: 2, EndLine: 2,
	}}
	if got := buildUnresolvedRelations(entities, nil, src); len(got) != 0 {
		t.Fatalf("expected declaration to be skipped, got %+v", got)
	}
}
