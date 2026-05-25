package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
	"github.com/walterfan/lazy-rabbit-coder/internal/enricher/embedding"
	"github.com/walterfan/lazy-rabbit-coder/internal/enricher/llm"
	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
)

func execCmd(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := NewRootCmd()
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())
	return stdout.String(), stderr.String(), err
}

func TestVersionFlag(t *testing.T) {
	stdout, _, err := execCmd(t, "--version")
	if err != nil {
		t.Fatalf("--version: %v", err)
	}
	if !strings.Contains(stdout, "codekg") {
		t.Fatalf("expected version output to mention codekg, got %q", stdout)
	}
}

func TestHelpListsAllSubcommands(t *testing.T) {
	stdout, _, err := execCmd(t, "--help")
	if err != nil {
		t.Fatalf("--help: %v", err)
	}
	for _, sc := range []string{"init", "update", "list", "query", "agent", "parsers", "graph", "repo", "mcp"} {
		if !strings.Contains(stdout, sc) {
			t.Errorf("--help missing subcommand %q", sc)
		}
	}
}

func TestHelpHidesLegacyIndexCommand(t *testing.T) {
	stdout, _, err := execCmd(t, "--help")
	if err != nil {
		t.Fatalf("--help: %v", err)
	}
	if strings.Contains(stdout, "\n  index ") {
		t.Fatalf("--help should hide legacy index command, got:\n%s", stdout)
	}
}

func TestDeferredMCPReturnsActionableError(t *testing.T) {
	_, _, err := execCmd(t, "mcp")
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "codekg-mcp-server") {
		t.Fatalf("error should name the deferring change, got %q", err.Error())
	}
}

func TestDeferredRepoListReturnsActionableError(t *testing.T) {
	_, _, err := execCmd(t, "repo", "list")
	if err == nil || !strings.Contains(err.Error(), "deferred") {
		t.Fatalf("expected deferred error, got %v", err)
	}
}

func TestIndexRequiresPathArg(t *testing.T) {
	_, _, err := execCmd(t, "index")
	if err == nil {
		t.Fatalf("expected error when path arg missing")
	}
}

func TestInitDefaultsToCurrentDirectory(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\nfunc main(){}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(t.TempDir(), "kg.db")
	stdout, _, err := execCmd(t, "--db", dbPath, "init")
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if !strings.Contains(stdout, "index_summary") {
		t.Fatalf("expected init summary, got:\n%s", stdout)
	}
}

func TestUpdateDefaultsToCurrentDirectory(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\nfunc main(){}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(t.TempDir(), "kg.db")
	if _, _, err := execCmd(t, "--db", dbPath, "init"); err != nil {
		t.Fatalf("init: %v", err)
	}
	stdout, _, err := execCmd(t, "--db", dbPath, "update")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if !strings.Contains(stdout, "index_summary") {
		t.Fatalf("expected update summary, got:\n%s", stdout)
	}
}

func TestIndexRejectsMissingPath(t *testing.T) {
	_, _, err := execCmd(t, "index", filepath.Join(t.TempDir(), "definitely-not-here"))
	if err == nil {
		t.Fatalf("expected error for missing path")
	}
}

func TestGraphJSONOutput(t *testing.T) {
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{
		cliEntity("a", "A", "pkg.A"),
		cliEntity("b", "B", "pkg.B"),
	}, []model.CodeRelation{{SourceID: "a", TargetID: "b", Type: model.RelationCalls, Weight: 1, Context: "test"}})

	stdout, _, err := execCmd(t, "--db", dbPath, "graph", "--entity", "pkg.A", "--hops", "1", "--json")
	if err != nil {
		t.Fatalf("graph: %v", err)
	}
	var got model.SubGraph
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if len(got.Nodes) != 2 || len(got.Edges) != 1 {
		t.Fatalf("unexpected graph: %+v", got)
	}
}

func TestGraphHopLimit(t *testing.T) {
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{
		cliEntity("a", "A", "pkg.A"),
		cliEntity("b", "B", "pkg.B"),
		cliEntity("c", "C", "pkg.C"),
	}, []model.CodeRelation{
		{SourceID: "a", TargetID: "b", Type: model.RelationCalls, Weight: 1},
		{SourceID: "b", TargetID: "c", Type: model.RelationCalls, Weight: 1},
	})

	stdout, _, err := execCmd(t, "--db", dbPath, "graph", "--entity", "pkg.A", "--hops", "1")
	if err != nil {
		t.Fatalf("graph: %v", err)
	}
	if strings.Contains(stdout, "pkg.C") {
		t.Fatalf("hop limit should exclude pkg.C, got:\n%s", stdout)
	}
}

func TestGraphAmbiguousName(t *testing.T) {
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{
		cliEntity("s1", "Start", "pkg1.Start"),
		cliEntity("s2", "Start", "pkg2.Start"),
	}, nil)

	_, stderr, err := execCmd(t, "--db", dbPath, "graph", "--entity", "Start")
	if err == nil || !strings.Contains(err.Error(), "ambiguous entity") {
		t.Fatalf("expected ambiguous entity error, got %v", err)
	}
	if !strings.Contains(stderr, "pkg1.Start") || !strings.Contains(stderr, "pkg2.Start") {
		t.Fatalf("stderr should list candidates, got %q", stderr)
	}
}

func TestListEntitiesTable(t *testing.T) {
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{
		cliEntity("a", "Authenticate", "auth.Authenticate"),
		cliEntity("b", "SessionStore", "auth.SessionStore"),
	}, nil)

	stdout, _, err := execCmd(t, "--db", dbPath, "list")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(stdout, "auth.Authenticate") || !strings.Contains(stdout, "graph.go:1-1") {
		t.Fatalf("expected entity names and paths, got:\n%s", stdout)
	}
}

func TestListEntitiesJSONAndKindFilter(t *testing.T) {
	entity := cliEntity("a", "Authenticate", "auth.Authenticate")
	entity.Type = model.EntityTypeFunction
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{
		entity,
		{ID: "c", RepoID: "r1", Type: model.EntityTypeClass, Name: "Client", FilePath: "client.ts", Language: "typescript", StartLine: 2, EndLine: 8, Metadata: map[string]string{"qualified_name": "Client"}},
	}, nil)

	stdout, _, err := execCmd(t, "--db", dbPath, "list", "--kind", "class", "--json")
	if err != nil {
		t.Fatalf("list --json: %v", err)
	}
	var got []model.CodeEntity
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if len(got) != 1 || got[0].Name != "Client" || got[0].FilePath != "client.ts" {
		t.Fatalf("unexpected entities: %+v", got)
	}
}

func TestQueryGraphAddsNeighbors(t *testing.T) {
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{
		cliEntity("a", "Authenticate", "auth.Authenticate"),
		cliEntity("b", "SessionStore", "auth.SessionStore"),
	}, []model.CodeRelation{{SourceID: "a", TargetID: "b", Type: model.RelationCalls, Weight: 1}})

	stdout, _, err := execCmd(t, "--db", dbPath, "query", "Authenticate", "--graph", "--max-hops", "1")
	if err != nil {
		t.Fatalf("query --graph: %v", err)
	}
	if !strings.Contains(stdout, "auth.Authenticate") || !strings.Contains(stdout, "auth.SessionStore") {
		t.Fatalf("expected seed and graph neighbor, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "graph") {
		t.Fatalf("expected graph source tag, got:\n%s", stdout)
	}
}

func TestQueryDefaultsToRRFVectorKeywordGraph(t *testing.T) {
	dbPath := seedHybridQueryDB(t)
	restore, _ := installFakeEmbeddingProvider([]float32{1, 0}, nil)
	defer restore()
	t.Setenv("EMBEDDING_URL", "https://example.invalid/v1")
	t.Setenv("EMBEDDING_MODEL", "text-embedding-3-small")
	t.Setenv("EMBEDDING_API_KEY", "test-key")

	stdout, _, err := execCmd(t, "--db", dbPath, "query", "Authenticate", "--verbose")
	if err != nil {
		t.Fatalf("query: %v\n%s", err, stdout)
	}
	for _, want := range []string{
		"RRF RESULTS",
		"KEYWORD RESULTS",
		"VECTOR RESULTS",
		"GRAPH RESULTS",
		"auth.Authenticate",
		"auth.SessionStore",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected %q in verbose output:\n%s", want, stdout)
		}
	}
	if !strings.Contains(stdout, "fulltext") || !strings.Contains(stdout, "vector") || !strings.Contains(stdout, "graph") {
		t.Fatalf("expected all source tags in output:\n%s", stdout)
	}
}

func TestQueryDefaultsToKeywordWhenVectorUnavailable(t *testing.T) {
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{
		cliEntity("a", "Authenticate", "auth.Authenticate"),
	}, nil)
	t.Setenv("EMBEDDING_URL", "")
	t.Setenv("EMBEDDING_MODEL", "")
	t.Setenv("EMBEDDING_API_KEY", "")

	stdout, _, err := execCmd(t, "--db", dbPath, "query", "Authenticate")
	if err != nil {
		t.Fatalf("query should fallback to keyword: %v", err)
	}
	if !strings.Contains(stdout, "auth.Authenticate") || !strings.Contains(stdout, "fulltext") {
		t.Fatalf("expected keyword fallback, got:\n%s", stdout)
	}
}

func TestQueryDoesNotCallLLM(t *testing.T) {
	dbPath := seedHybridQueryDB(t)
	restoreLLM, fakeLLM := installFakeLLMProvider("LLM answer should not appear", nil)
	defer restoreLLM()

	stdout, _, err := execCmd(t, "--db", dbPath, "query", "Authenticate")
	if err != nil {
		t.Fatalf("query: %v\n%s", err, stdout)
	}
	if fakeLLM.calls != 0 {
		t.Fatalf("query should not call LLM, calls=%d", fakeLLM.calls)
	}
	if strings.Contains(stdout, "LLM answer should not appear") || !strings.Contains(stdout, "auth.Authenticate") {
		t.Fatalf("query output should remain retrieval rows, got:\n%s", stdout)
	}
}

func TestAgentAnswersFromRetrievedContext(t *testing.T) {
	dbPath := seedHybridQueryDB(t)
	restoreEmbed, _ := installFakeEmbeddingProvider([]float32{1, 0}, nil)
	defer restoreEmbed()
	restoreLLM, fakeLLM := installFakeLLMProvider("The entry point is `func main()` in `cmd/codekg/main.go:16-21`.", nil)
	defer restoreLLM()
	t.Setenv("EMBEDDING_URL", "https://example.invalid/v1")
	t.Setenv("EMBEDDING_MODEL", "text-embedding-3-small")
	t.Setenv("EMBEDDING_API_KEY", "test-key")

	stdout, _, err := execCmd(t, "--db", dbPath, "agent", "what's the entry point")
	if err != nil {
		t.Fatalf("agent: %v\n%s", err, stdout)
	}
	if !strings.Contains(stdout, "The entry point is `func main()`") {
		t.Fatalf("unexpected answer:\n%s", stdout)
	}
	if fakeLLM.calls != 1 {
		t.Fatalf("llm calls=%d, want 1", fakeLLM.calls)
	}
	if !strings.Contains(fakeLLM.lastRequest.UserPrompt, "cmd/codekg/main.go:16-21") {
		t.Fatalf("LLM prompt missing citation context:\n%s", fakeLLM.lastRequest.UserPrompt)
	}
}

func TestAgentJSONIncludesCitationsAndContext(t *testing.T) {
	dbPath := seedHybridQueryDB(t)
	restoreEmbed, _ := installFakeEmbeddingProvider([]float32{1, 0}, nil)
	defer restoreEmbed()
	restoreLLM, _ := installFakeLLMProvider("The entry point is `func main()` in `cmd/codekg/main.go:16-21`.", nil)
	defer restoreLLM()
	t.Setenv("EMBEDDING_URL", "https://example.invalid/v1")
	t.Setenv("EMBEDDING_MODEL", "text-embedding-3-small")
	t.Setenv("EMBEDDING_API_KEY", "test-key")

	stdout, _, err := execCmd(t, "--db", dbPath, "agent", "what's the entry point", "--json", "--limit", "1")
	if err != nil {
		t.Fatalf("agent --json: %v\n%s", err, stdout)
	}
	var got struct {
		Answer    string   `json:"answer"`
		Citations []string `json:"citations"`
		Context   []struct {
			QualifiedName string `json:"qualified_name"`
			Location      string `json:"location"`
		} `json:"context"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if got.Answer == "" || len(got.Citations) == 0 || got.Citations[0] != "cmd/codekg/main.go:16-21" {
		t.Fatalf("unexpected json: %+v", got)
	}
	if len(got.Context) != 1 || got.Context[0].QualifiedName != "main.main" {
		t.Fatalf("unexpected context: %+v", got.Context)
	}
}

func TestAgentShowContext(t *testing.T) {
	dbPath := seedHybridQueryDB(t)
	restoreEmbed, _ := installFakeEmbeddingProvider([]float32{1, 0}, nil)
	defer restoreEmbed()
	restoreLLM, _ := installFakeLLMProvider("Answer.", nil)
	defer restoreLLM()
	t.Setenv("EMBEDDING_URL", "https://example.invalid/v1")
	t.Setenv("EMBEDDING_MODEL", "text-embedding-3-small")
	t.Setenv("EMBEDDING_API_KEY", "test-key")

	stdout, _, err := execCmd(t, "--db", dbPath, "agent", "what's the entry point", "--show-context")
	if err != nil {
		t.Fatalf("agent --show-context: %v\n%s", err, stdout)
	}
	if !strings.Contains(stdout, "Answer.") || !strings.Contains(stdout, "CONTEXT") || !strings.Contains(stdout, "main.main") {
		t.Fatalf("expected answer and context, got:\n%s", stdout)
	}
}

func TestAgentVerbosePrintsLLMRequestAndResponse(t *testing.T) {
	dbPath := seedHybridQueryDB(t)
	restoreEmbed, _ := installFakeEmbeddingProvider([]float32{1, 0}, nil)
	defer restoreEmbed()
	restoreLLM, _ := installFakeLLMProvider("The graph query flow starts in the CLI.", nil)
	defer restoreLLM()
	t.Setenv("EMBEDDING_URL", "https://example.invalid/v1")
	t.Setenv("EMBEDDING_MODEL", "text-embedding-3-small")
	t.Setenv("EMBEDDING_API_KEY", "test-key")

	stdout, _, err := execCmd(t, "--db", dbPath, "agent", "what's the flow of graph query", "--verbose")
	if err != nil {
		t.Fatalf("agent --verbose: %v\n%s", err, stdout)
	}
	for _, want := range []string{
		"LLM REQUEST",
		"system_prompt:",
		"user_prompt:",
		"Question: what's the flow of graph query",
		"LLM RESPONSE",
		"The graph query flow starts in the CLI.",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected %q in verbose output:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "test-key") {
		t.Fatalf("verbose output must not include API keys:\n%s", stdout)
	}
}

func TestAgentMissingLLMConfigFails(t *testing.T) {
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{
		cliEntity("a", "Authenticate", "auth.Authenticate"),
	}, nil)
	t.Setenv("LLM_BASE_URL", "")
	t.Setenv("LLM_MODEL", "")
	t.Setenv("LLM_API_KEY", "")

	_, _, err := execCmd(t, "--db", dbPath, "agent", "Authenticate")
	if err == nil || !strings.Contains(err.Error(), "LLM") {
		t.Fatalf("expected LLM config error, got %v", err)
	}
}

func TestEnrichDryRun(t *testing.T) {
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{
		cliEntity("a", "Authenticate", "auth.Authenticate"),
	}, nil)
	t.Setenv("LLM_MODEL", "gpt-test")

	stdout, _, err := execCmd(t, "--db", dbPath, "enrich", "--dry-run", "--kind", "function")
	if err != nil {
		t.Fatalf("enrich --dry-run: %v", err)
	}
	if !strings.Contains(stdout, "dry_run=true") || !strings.Contains(stdout, "selected_entities=1") || !strings.Contains(stdout, "auth.Authenticate") {
		t.Fatalf("unexpected dry-run output:\n%s", stdout)
	}
}

func TestEnrichLiveIdempotentAndForce(t *testing.T) {
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{
		cliEntity("a", "Authenticate", "auth.Authenticate"),
	}, nil)
	restore, fake := installFakeLLMProvider("summary", nil)
	defer restore()
	t.Setenv("LLM_MODEL", "gpt-test")

	if stdout, _, err := execCmd(t, "--db", dbPath, "enrich", "--kind", "function"); err != nil {
		t.Fatalf("first enrich: %v\n%s", err, stdout)
	}
	if fake.calls != 1 {
		t.Fatalf("calls after first enrich=%d", fake.calls)
	}
	if stdout, _, err := execCmd(t, "--db", dbPath, "enrich", "--kind", "function"); err != nil {
		t.Fatalf("second enrich: %v\n%s", err, stdout)
	}
	if fake.calls != 1 {
		t.Fatalf("idempotent run should skip provider, calls=%d", fake.calls)
	}
	if stdout, _, err := execCmd(t, "--db", dbPath, "enrich", "--kind", "function", "--force"); err != nil {
		t.Fatalf("force enrich: %v\n%s", err, stdout)
	}
	if fake.calls != 2 {
		t.Fatalf("force should call provider again, calls=%d", fake.calls)
	}
}

func TestEnrichDeniedFilter(t *testing.T) {
	entity := cliEntity("a", "LoadSecret", "secrets.LoadSecret")
	entity.FilePath = "secrets/key.go"
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{entity}, nil)
	t.Setenv("LLM_MODEL", "gpt-test")

	stdout, _, err := execCmd(t, "--db", dbPath, "enrich", "--dry-run")
	if err != nil {
		t.Fatalf("enrich --dry-run: %v", err)
	}
	if !strings.Contains(stdout, "selected_entities=0") || !strings.Contains(stdout, "denied_by_privacy_filter=1") {
		t.Fatalf("expected denied count, got:\n%s", stdout)
	}
}

func TestEnrichProviderErrorCounted(t *testing.T) {
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{
		cliEntity("a", "Authenticate", "auth.Authenticate"),
	}, nil)
	restore, _ := installFakeLLMProvider("", errFakeProvider)
	defer restore()
	t.Setenv("LLM_MODEL", "gpt-test")

	stdout, _, err := execCmd(t, "--db", dbPath, "enrich", "--kind", "function")
	if err != nil {
		t.Fatalf("provider errors should be reported, not fatal: %v", err)
	}
	if !strings.Contains(stdout, "errors=1") {
		t.Fatalf("expected errors=1, got:\n%s", stdout)
	}
}

func TestBuildLLMProviderCodexDoesNotRequireAPIKey(t *testing.T) {
	cfg := &config.Config{}
	cfg.Enrichment.LLM.Provider = "codex-cli"
	cfg.Enrichment.LLM.Command = "codex"
	t.Setenv("LLM_API_KEY", "")

	provider, err := buildLLMProvider(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if provider.Name() != "codex-cli" {
		t.Fatalf("provider name = %q", provider.Name())
	}
}

func TestAgentUsesCodexCLIProviderFromConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake codex is unix-only")
	}
	dbPath := seedHybridQueryDB(t)
	cmdPath := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(cmdPath, []byte(`#!/bin/sh
cat >/dev/null
printf "Codex CLI answer\n"
`), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(t.TempDir(), "codekg.yaml")
	cfgBody := `enrichment:
  llm:
    provider: codex-cli
    command: "` + strings.ReplaceAll(cmdPath, `"`, `\"`) + `"
`
	if err := os.WriteFile(cfgPath, []byte(cfgBody), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LLM_API_KEY", "")

	stdout, _, err := execCmd(t, "--config", cfgPath, "--db", dbPath, "agent", "main")
	if err != nil {
		t.Fatalf("agent codex-cli: %v\n%s", err, stdout)
	}
	if !strings.Contains(stdout, "Codex CLI answer") {
		t.Fatalf("unexpected output:\n%s", stdout)
	}
}

func TestQueryFindsTokenOnlyInSummary(t *testing.T) {
	dbPath := seedGraphCLIDB(t, []model.CodeEntity{
		cliEntity("a", "Authenticate", "auth.Authenticate"),
	}, nil)
	db, err := sqlite.Open(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.InsertEnrichment(context.Background(), store.EnrichmentRecord{
		OwnerKind: "entity", OwnerID: "a",
		Provider: "p", Model: "m", PromptHash: "h", ContentSHA256: "c",
		Summary: "contains summaryonlytoken",
	}); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	_ = db.Close()

	stdout, _, err := execCmd(t, "--db", dbPath, "query", "summaryonlytoken")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if !strings.Contains(stdout, "auth.Authenticate") || !strings.Contains(stdout, "fulltext") {
		t.Fatalf("expected summary-backed fulltext hit, got:\n%s", stdout)
	}
}

func TestIndexAndQueryEndToEnd(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "auth.go"), []byte(`package auth

// Authenticate validates a session token.
func Authenticate(token string) bool { return token != "" }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(t.TempDir(), "kg.db")

	stdout, _, err := execCmd(t, "--db", db, "index", repo)
	if err != nil {
		t.Fatalf("index: %v", err)
	}
	if !strings.Contains(stdout, "index_summary files=1") {
		t.Fatalf("missing or wrong summary line: %q", stdout)
	}

	qout, _, err := execCmd(t, "--db", db, "query", "Authenticate")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if !strings.Contains(qout, "Authenticate") || !strings.Contains(qout, "fulltext") {
		t.Fatalf("query output unexpected: %q", qout)
	}

	jsonOut, _, err := execCmd(t, "--db", db, "query", "Authenticate", "--json")
	if err != nil {
		t.Fatalf("query --json: %v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(jsonOut), "{") {
		t.Fatalf("--json should produce JSON, got %q", jsonOut)
	}
}

func TestQueryRejectsMissingDB(t *testing.T) {
	_, _, err := execCmd(t, "--db", filepath.Join(t.TempDir(), "missing.db"), "query", "anything")
	if err == nil {
		t.Fatalf("expected error for missing DB")
	}
	if !strings.Contains(err.Error(), "codekg index") {
		t.Fatalf("expected actionable hint, got %q", err)
	}
}

func TestParsersListsRegisteredLanguages(t *testing.T) {
	stdout, _, err := execCmd(t, "parsers")
	if err != nil {
		t.Fatalf("parsers: %v", err)
	}
	for _, want := range []string{"go", "java", "python", "typescript", "tsx", "javascript", "cpp"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("parsers output missing %q\n%s", want, stdout)
		}
	}
	if !strings.Contains(stdout, "CONTAINS") || !strings.Contains(stdout, "EXTENDS") {
		t.Errorf("parsers output should include relation columns, got:\n%s", stdout)
	}
}

func TestParsersJSON(t *testing.T) {
	stdout, _, err := execCmd(t, "parsers", "--json")
	if err != nil {
		t.Fatalf("parsers --json: %v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(stdout), "[") {
		t.Fatalf("--json should produce a JSON array, got %q", stdout)
	}
}

func TestIndexMultiLanguageRepo(t *testing.T) {
	repo := t.TempDir()
	files := map[string]string{
		"a.go":      "package a\nfunc Hi() {}\n",
		"B.java":    "package z; public class B { public void hi() {} }\n",
		"c.py":      "def hi():\n    return 1\n",
		"d.ts":      "export class D {}\n",
		"e.cpp":     "namespace n { class E { public: void hi(); }; }\n",
		"README.md": "ignore me",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	db := filepath.Join(t.TempDir(), "multi.db")
	stdout, _, err := execCmd(t, "--db", db, "index", repo)
	if err != nil {
		t.Fatalf("index: %v", err)
	}
	if !strings.Contains(stdout, "files=5") {
		t.Errorf("expected 5 source files (md is filtered by ext), summary: %s", stdout)
	}
	if !strings.Contains(stdout, "unsupported=") {
		t.Errorf("summary missing unsupported counter: %s", stdout)
	}
	for _, name := range []string{"Hi", "B", "hi", "D", "E"} {
		out, _, err := execCmd(t, "--db", db, "query", name)
		if err != nil {
			t.Fatalf("query %s: %v", name, err)
		}
		if !strings.Contains(out, name) {
			t.Errorf("query %s did not return any matching row:\n%s", name, out)
		}
	}
}

func TestQueryWithoutIndexedCurrentDirReturnsActionableError(t *testing.T) {
	// With no --db/config path, query now derives the default DB path
	// from cwd. If that DB hasn't been indexed yet, the user should get
	// the usual "run codekg index" hint.
	t.Setenv("CODEKG_DATABASE_PATH", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	_, _, err := execCmd(t, "query", "anything")
	if err == nil || !strings.Contains(err.Error(), "codekg index") {
		t.Fatalf("expected actionable missing DB error, got %v", err)
	}
}

func TestEmbedRegisteredAndDryRun(t *testing.T) {
	// Build a small repo, index it, then run `embed --dry-run`. Dry-run
	// must exit 0 without any network call. We don't set any embedding
	// API key; the dry-run path must not need one.
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "auth.go"), []byte(`package auth

// Authenticate validates a session token.
func Authenticate(token string) bool { return token != "" }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(t.TempDir(), "kg.db")
	if _, _, err := execCmd(t, "--db", db, "index", repo); err != nil {
		t.Fatalf("index: %v", err)
	}

	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("EMBEDDING_URL", "https://gateway.example/v1")
	t.Setenv("EMBEDDING_MODEL", "text-embedding-3-small")
	t.Setenv("EMBEDDING_API_KEY", "")

	stdout, _, err := execCmd(t, "--db", db, "embed", "--dry-run")
	if err != nil {
		t.Fatalf("embed --dry-run: %v", err)
	}
	if !strings.Contains(stdout, "embed_dry_run") {
		t.Fatalf("dry-run output unexpected: %q", stdout)
	}
	// The chunker must have produced chunks for the indexed Authenticate
	// function; otherwise embed has nothing to do and vector retrieval
	// is silently broken.
	if !strings.Contains(stdout, "pending_chunks=") || strings.Contains(stdout, "pending_chunks=0 ") {
		t.Fatalf("expected pending_chunks > 0 (chunker should emit one per real entity), got %q", stdout)
	}
}

func TestEmbedRejectsMissingAPIKey(t *testing.T) {
	// Without --dry-run, missing EMBEDDING_API_KEY must be rejected with
	// an actionable error before any HTTP call.
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "auth.go"), []byte(`package auth
func Authenticate(token string) bool { return token != "" }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(t.TempDir(), "kg.db")
	if _, _, err := execCmd(t, "--db", db, "index", repo); err != nil {
		t.Fatalf("index: %v", err)
	}

	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("EMBEDDING_URL", "https://gateway.example/v1")
	t.Setenv("EMBEDDING_MODEL", "text-embedding-3-small")
	t.Setenv("EMBEDDING_API_KEY", "")

	_, _, err := execCmd(t, "--db", db, "embed")
	if err == nil {
		t.Fatal("expected error for missing API key")
	}
	if !strings.Contains(err.Error(), "EMBEDDING_API_KEY") {
		t.Fatalf("error should name the env var, got %v", err)
	}
}

func TestEmbedResolvesDBFromPositionalPath(t *testing.T) {
	// Mirrors `codekg index .` followed by `codekg embed .` — both
	// commands must resolve the same default DB path so the user does
	// not have to remember the XDG hash.
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "auth.go"), []byte("package auth\nfunc Authenticate(t string) bool { return t != \"\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("EMBEDDING_URL", "https://gateway.example/v1")
	t.Setenv("EMBEDDING_MODEL", "text-embedding-3-small")
	t.Setenv("EMBEDDING_API_KEY", "")

	if _, _, err := execCmd(t, "index", repo); err != nil {
		t.Fatalf("index: %v", err)
	}
	stdout, _, err := execCmd(t, "embed", repo, "--dry-run")
	if err != nil {
		t.Fatalf("embed <path> --dry-run: %v", err)
	}
	if !strings.Contains(stdout, "embed_dry_run") {
		t.Fatalf("expected dry-run line, got %q", stdout)
	}
}

func TestCommandsResolveDBFromCurrentWorkingDirectory(t *testing.T) {
	// Mirrors the common user flow:
	//
	//   cd repo
	//   codekg index .
	//   codekg query "Authenticate"
	//   codekg embed --dry-run
	//
	// query/embed should derive the same XDG-cache DB path from cwd that
	// index derived from ".".
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "auth.go"), []byte(`package auth

// Authenticate validates a token.
func Authenticate(t string) bool { return t != "" }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("CODEKG_DATABASE_PATH", "")
	t.Setenv("EMBEDDING_URL", "https://gateway.example/v1")
	t.Setenv("EMBEDDING_MODEL", "text-embedding-3-small")

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}

	if _, _, err := execCmd(t, "index", "."); err != nil {
		t.Fatalf("index: %v", err)
	}
	qout, _, err := execCmd(t, "query", "Authenticate")
	if err != nil {
		t.Fatalf("query via cwd default DB: %v", err)
	}
	if !strings.Contains(qout, "Authenticate") {
		t.Fatalf("expected query to find Authenticate, got %q", qout)
	}
	eout, _, err := execCmd(t, "embed", "--dry-run")
	if err != nil {
		t.Fatalf("embed via cwd default DB: %v", err)
	}
	if !strings.Contains(eout, "embed_dry_run") {
		t.Fatalf("expected dry-run output, got %q", eout)
	}
}

func TestQueryResolvesDBFromRepoPathFlag(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "auth.go"), []byte("package auth\nfunc Authenticate(t string) bool { return t != \"\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	if _, _, err := execCmd(t, "index", repo); err != nil {
		t.Fatalf("index: %v", err)
	}
	stdout, _, err := execCmd(t, "query", "--repo-path", repo, "Authenticate")
	if err != nil {
		t.Fatalf("query --repo-path: %v", err)
	}
	if !strings.Contains(stdout, "Authenticate") {
		t.Fatalf("expected query to find Authenticate, got %q", stdout)
	}
}

func TestQueryRejectsAllSourcesDisabled(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "x.go"), []byte("package x\nfunc Y() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(t.TempDir(), "kg.db")
	if _, _, err := execCmd(t, "--db", db, "index", repo); err != nil {
		t.Fatalf("index: %v", err)
	}
	_, _, err := execCmd(t, "--db", db, "query", "Y", "--no-fulltext")
	if err == nil || !strings.Contains(err.Error(), "at least one source") {
		t.Fatalf("expected 'at least one source' error, got %v", err)
	}
}

func TestHelpListsEmbed(t *testing.T) {
	stdout, _, err := execCmd(t, "--help")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, "embed") {
		t.Errorf("--help missing embed subcommand:\n%s", stdout)
	}
}

func seedGraphCLIDB(t *testing.T, entities []model.CodeEntity, relations []model.CodeRelation) string {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "graph.db")
	db, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := db.Upsert(ctx, model.Repository{ID: "r1", Name: "repo", URL: "/tmp/repo"}); err != nil {
		t.Fatal(err)
	}
	if err := db.WriteFileBatch(ctx, store.FileBatch{
		File:      store.FileSync{RepoID: "r1", RelPath: "graph.go", Language: "go", ContentSHA256: "abc", SizeBytes: 1},
		Entities:  entities,
		Relations: relations,
	}); err != nil {
		t.Fatal(err)
	}
	return dbPath
}

func cliEntity(id, name, qualified string) model.CodeEntity {
	return model.CodeEntity{
		ID:        id,
		RepoID:    "r1",
		Type:      model.EntityTypeFunction,
		Name:      name,
		FilePath:  "graph.go",
		Language:  "go",
		StartLine: 1,
		EndLine:   1,
		Metadata:  map[string]string{"qualified_name": qualified},
	}
}

func seedHybridQueryDB(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "hybrid.db")
	db, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := db.Upsert(ctx, model.Repository{ID: "r1", Name: "repo", URL: "/tmp/repo"}); err != nil {
		t.Fatal(err)
	}
	entities := []model.CodeEntity{
		cliEntity("a", "Authenticate", "auth.Authenticate"),
		cliEntity("b", "SessionStore", "auth.SessionStore"),
		{
			ID:        "m",
			RepoID:    "r1",
			Type:      model.EntityTypeFunction,
			Name:      "main",
			FilePath:  "cmd/codekg/main.go",
			Language:  "go",
			StartLine: 16,
			EndLine:   21,
			Metadata: map[string]string{
				"qualified_name": "main.main",
				"signature":      "func main()",
			},
		},
	}
	if err := db.WriteFileBatch(ctx, store.FileBatch{
		File:      store.FileSync{RepoID: "r1", RelPath: "auth.go", Language: "go", ContentSHA256: "abc", SizeBytes: 1},
		Entities:  entities,
		Relations: []model.CodeRelation{{SourceID: "a", TargetID: "b", Type: model.RelationCalls, Weight: 1}},
		Chunks: []model.CodeChunk{
			{ID: "chunk-a", EntityID: "a", ChunkIndex: 0, Content: "func Authenticate() {}"},
			{ID: "chunk-b", EntityID: "b", ChunkIndex: 0, Content: "type SessionStore struct{}"},
			{ID: "chunk-m", EntityID: "m", ChunkIndex: 0, Content: "func main() {}"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	tableName, err := db.EnsureModelTable(ctx, "openai-compatible", "text-embedding-3-small", 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.InsertChunkVector(ctx, store.VectorInsert{
		ChunkID: "chunk-m", VecTable: tableName, Provider: "openai-compatible", Model: "text-embedding-3-small",
		Dimension: 2, Vector: []float32{1, 0}, ContentSHA256: "hash-m",
	}); err != nil {
		t.Fatal(err)
	}
	return dbPath
}

var errFakeProvider = errors.New("fake provider failure")

type fakeEmbeddingProvider struct {
	vector []float32
	err    error
}

func (f fakeEmbeddingProvider) Name() string   { return "openai-compatible" }
func (f fakeEmbeddingProvider) Model() string  { return "text-embedding-3-small" }
func (f fakeEmbeddingProvider) Dimension() int { return len(f.vector) }
func (f fakeEmbeddingProvider) Embed(context.Context, []string) ([][]float32, error) {
	if f.err != nil {
		return nil, f.err
	}
	return [][]float32{f.vector}, nil
}

func installFakeEmbeddingProvider(vector []float32, err error) (func(), *fakeEmbeddingProvider) {
	fake := &fakeEmbeddingProvider{vector: vector, err: err}
	prev := newEmbeddingProvider
	newEmbeddingProvider = func(*config.Config, string, string) (embedding.Provider, error) {
		return fake, nil
	}
	return func() { newEmbeddingProvider = prev }, fake
}

type fakeLLMProvider struct {
	summary     string
	err         error
	calls       int
	lastRequest llm.Request
}

func (f *fakeLLMProvider) Name() string  { return "fake" }
func (f *fakeLLMProvider) Model() string { return "fake-model" }
func (f *fakeLLMProvider) Complete(_ context.Context, req llm.Request) (string, error) {
	f.calls++
	f.lastRequest = req
	if f.err != nil {
		return "", f.err
	}
	return f.summary, nil
}

func installFakeLLMProvider(summary string, err error) (func(), *fakeLLMProvider) {
	fake := &fakeLLMProvider{summary: summary, err: err}
	prev := newLLMProvider
	newLLMProvider = func(*config.Config) (llm.Provider, error) {
		return fake, nil
	}
	return func() { newLLMProvider = prev }, fake
}
