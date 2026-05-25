package llm

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// CodexCLI runs `codex exec` as an explicit local LLM provider.
type CodexCLI struct {
	cfg Config
}

// NewCodexCLI constructs a provider backed by the Codex command-line tool.
func NewCodexCLI(cfg Config) *CodexCLI {
	if strings.TrimSpace(cfg.Command) == "" {
		cfg.Command = "codex"
	}
	return &CodexCLI{cfg: cfg}
}

func (p *CodexCLI) Name() string { return "codex-cli" }

func (p *CodexCLI) Model() string {
	if strings.TrimSpace(p.cfg.Model) != "" {
		return p.cfg.Model
	}
	return "codex-cli-default"
}

// Complete sends the prompt to `codex exec` over stdin and returns stdout.
func (p *CodexCLI) Complete(ctx context.Context, req Request) (string, error) {
	args := []string{"exec", "--skip-git-repo-check", "--color", "never"}
	if model := strings.TrimSpace(p.cfg.Model); model != "" {
		args = append(args, "-m", model)
	}
	args = append(args, "-")

	cmd := exec.CommandContext(ctx, p.cfg.Command, args...)
	cmd.Stdin = strings.NewReader(renderCodexPrompt(req))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("llm codex-cli: %s", truncate(msg, 400))
	}
	text := strings.TrimSpace(stdout.String())
	if text == "" {
		return "", fmt.Errorf("llm codex-cli: empty response")
	}
	return text, nil
}

func renderCodexPrompt(req Request) string {
	var b strings.Builder
	if strings.TrimSpace(req.SystemPrompt) != "" {
		fmt.Fprintf(&b, "System:\n%s\n\n", req.SystemPrompt)
	}
	fmt.Fprintf(&b, "User:\n%s\n", req.UserPrompt)
	return b.String()
}
