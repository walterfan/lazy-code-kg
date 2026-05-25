package llm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
	"github.com/walterfan/lazy-rabbit-coder/internal/model"
)

func TestPromptRendererSubstitution(t *testing.T) {
	renderer := PromptRenderer{
		SystemPrompt: "sys",
		UserTemplate: "Name={{.QualifiedName}} Kind={{.Kind}} Body={{.Body}}",
	}
	_, user, hash, err := renderer.RenderEntity(model.CodeEntity{
		Type: model.EntityTypeFunction, Name: "Run", Body: "return true",
		Metadata: map[string]string{"qualified_name": "pkg.Run"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(user, "Name=pkg.Run") || !strings.Contains(user, "Body=return true") {
		t.Fatalf("unexpected user prompt: %q", user)
	}
	if hash == "" {
		t.Fatal("empty hash")
	}
}

func TestPromptRendererMissingField(t *testing.T) {
	renderer := PromptRenderer{SystemPrompt: "sys", UserTemplate: "{{.Nope}}"}
	if _, _, _, err := renderer.RenderEntity(model.CodeEntity{}); err == nil {
		t.Fatal("expected missing field error")
	}
}

func TestPromptHashStable(t *testing.T) {
	a := PromptHash("system", "user")
	b := PromptHash("system", "user")
	c := PromptHash("system", "different")
	if a != b {
		t.Fatalf("hash not stable: %q %q", a, b)
	}
	if a == c {
		t.Fatalf("hash should change when prompt changes")
	}
	if len(a) != 16 {
		t.Fatalf("hash len=%d", len(a))
	}
}

func TestPromptRendererLoadsSystemPromptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "system.txt")
	if err := os.WriteFile(path, []byte("file system prompt"), 0o644); err != nil {
		t.Fatal(err)
	}
	renderer, err := NewPromptRenderer(config.LLMConfig{
		SystemPromptPath:   path,
		UserPromptTemplate: "Name={{.QualifiedName}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	system, user, _, err := renderer.RenderEntity(model.CodeEntity{Name: "Run"})
	if err != nil {
		t.Fatal(err)
	}
	if system != "file system prompt" || user != "Name=Run" {
		t.Fatalf("system=%q user=%q", system, user)
	}
}
