package llm

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCodexCLICompletePassesPromptOnStdin(t *testing.T) {
	cmdPath := writeFakeCodex(t, `#!/bin/sh
while [ "$#" -gt 0 ]; do
  echo "$1" >> "$CODEX_ARGS_FILE"
  shift
done
stdin="$(cat)"
printf "%s" "$stdin" > "$CODEX_STDIN_FILE"
printf "codex answer\n"
`)
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	stdinFile := filepath.Join(t.TempDir(), "stdin.txt")
	t.Setenv("CODEX_ARGS_FILE", argsFile)
	t.Setenv("CODEX_STDIN_FILE", stdinFile)

	provider := NewCodexCLI(Config{Command: cmdPath, Model: "gpt-5.1-codex", Timeout: time.Second})
	got, err := provider.Complete(context.Background(), Request{
		SystemPrompt: "answer only from context",
		UserPrompt:   "Question: where is main?",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != "codex answer" {
		t.Fatalf("got %q", got)
	}
	stdinBytes, err := os.ReadFile(stdinFile)
	if err != nil {
		t.Fatal(err)
	}
	stdin := string(stdinBytes)
	if !strings.Contains(stdin, "System:\nanswer only from context") || !strings.Contains(stdin, "User:\nQuestion: where is main?") {
		t.Fatalf("stdin missing prompt sections:\n%s", stdin)
	}
	argsBytes, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	args := string(argsBytes)
	for _, want := range []string{"exec", "--skip-git-repo-check", "--color", "never", "-m", "gpt-5.1-codex", "-"} {
		if !strings.Contains(args, want) {
			t.Fatalf("args missing %q:\n%s", want, args)
		}
	}
}

func TestCodexCLINonZeroIncludesStderr(t *testing.T) {
	cmdPath := writeFakeCodex(t, `#!/bin/sh
echo "not logged in" >&2
exit 7
`)
	provider := NewCodexCLI(Config{Command: cmdPath, Timeout: time.Second})
	_, err := provider.Complete(context.Background(), Request{UserPrompt: "hello"})
	if err == nil || !strings.Contains(err.Error(), "not logged in") {
		t.Fatalf("expected stderr in error, got %v", err)
	}
}

func TestNewCodexCLISkipsAPIConfigRequirements(t *testing.T) {
	provider, err := New(Config{Provider: "codex-cli", Command: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if provider.Name() != "codex-cli" {
		t.Fatalf("provider name = %q", provider.Name())
	}
}

func writeFakeCodex(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake codex is unix-only")
	}
	path := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
