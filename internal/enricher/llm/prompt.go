package llm

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"text/template"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
	"github.com/walterfan/lazy-rabbit-coder/internal/model"
)

const DefaultSystemPrompt = "You are a code summarizer. Produce a 1-2 sentence summary describing what this code does, focused on intent. Do not invent behavior. Do not include code in the response."

const DefaultUserPromptTemplate = `Language: {{.Language}}
Kind: {{.Kind}}
Qualified name: {{.QualifiedName}}
Signature: {{.Signature}}
Doc: {{.DocString}}
Body:
{{.Body}}`

// PromptData is the variable set available to user prompt templates.
type PromptData struct {
	Language      string
	Kind          string
	QualifiedName string
	Signature     string
	DocString     string
	Body          string
	Summary       string
	FilePath      string
	StartLine     int
	EndLine       int
}

// PromptRenderer renders system/user prompts and their idempotency hash.
type PromptRenderer struct {
	SystemPrompt string
	UserTemplate string
}

// NewPromptRenderer builds a renderer from LLM config. system_prompt_path wins
// for the system prompt, and user_prompt_template wins for the user template.
func NewPromptRenderer(cfg config.LLMConfig) (PromptRenderer, error) {
	renderer := PromptRenderer{
		SystemPrompt: DefaultSystemPrompt,
		UserTemplate: DefaultUserPromptTemplate,
	}
	if cfg.SystemPromptPath != "" {
		b, err := os.ReadFile(cfg.SystemPromptPath)
		if err != nil {
			return renderer, fmt.Errorf("read system prompt %s: %w", cfg.SystemPromptPath, err)
		}
		renderer.SystemPrompt = string(b)
	}
	if cfg.UserPromptTemplate != "" {
		renderer.UserTemplate = cfg.UserPromptTemplate
	}
	return renderer, nil
}

// RenderEntity renders prompts for e.
func (r PromptRenderer) RenderEntity(e model.CodeEntity) (system, user, promptHash string, err error) {
	tpl, err := template.New("enrich-user").Option("missingkey=error").Parse(r.UserTemplate)
	if err != nil {
		return "", "", "", fmt.Errorf("parse user prompt template: %w", err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, PromptData{
		Language:      e.Language,
		Kind:          string(e.Type),
		QualifiedName: qualifiedName(e),
		Signature:     e.Signature,
		DocString:     e.DocString,
		Body:          e.Body,
		Summary:       e.Summary,
		FilePath:      e.FilePath,
		StartLine:     e.StartLine,
		EndLine:       e.EndLine,
	}); err != nil {
		return "", "", "", fmt.Errorf("render user prompt: %w", err)
	}
	system = r.SystemPrompt
	user = buf.String()
	return system, user, PromptHash(system, user), nil
}

// PromptHash returns sha256(system + "\x00" + user) truncated to 16 hex chars.
func PromptHash(system, user string) string {
	sum := sha256.Sum256([]byte(system + "\x00" + user))
	return hex.EncodeToString(sum[:])[:16]
}

func qualifiedName(e model.CodeEntity) string {
	if e.Metadata != nil {
		if q := e.Metadata["qualified_name"]; q != "" {
			return q
		}
	}
	return e.Name
}
