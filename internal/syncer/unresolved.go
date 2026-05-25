package syncer

import (
	"regexp"
	"strings"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
)

var callExprRe = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]*(?:(?:\.|::)[A-Za-z_][A-Za-z0-9_]*)*\s*\(`)

var callKeywordDeny = map[string]bool{
	"if": true, "for": true, "switch": true, "select": true, "return": true,
	"go": true, "defer": true, "func": true, "range": true,
	"while": true, "catch": true, "new": true, "class": true, "def": true,
	"sizeof": true, "static_cast": true, "dynamic_cast": true, "reinterpret_cast": true,
}

// buildUnresolvedRelations derives cross-file candidate relations from parsed
// entities and already-emitted synthetic type edges. It deliberately keeps
// parser interfaces stable: language parsers emit entities/relations; the
// indexer stages best-effort unresolved edges from those parse products plus
// source text.
func buildUnresolvedRelations(entities []model.CodeEntity, relations []model.CodeRelation, src []byte) []model.UnresolvedRelation {
	entityByID := map[string]model.CodeEntity{}
	for _, e := range entities {
		entityByID[e.ID] = e
	}
	dedup := map[string]model.UnresolvedRelation{}
	for _, rel := range relations {
		if rel.Type != model.RelationExtends && rel.Type != model.RelationImplements {
			continue
		}
		target, ok := entityByID[rel.TargetID]
		if !ok || !strings.HasPrefix(target.FilePath, "@types/") {
			continue
		}
		targetName := target.Name
		if targetName == "" {
			targetName = strings.TrimPrefix(target.FilePath, "@types/")
		}
		addUnresolved(dedup, model.UnresolvedRelation{
			SourceID:        rel.SourceID,
			TargetName:      targetName,
			TargetQualified: target.Metadata["qualified_name"],
			Type:            rel.Type,
			Context:         rel.Context,
		})
	}

	for _, e := range entities {
		if e.Type != model.EntityTypeFunction || strings.HasPrefix(e.FilePath, "@") {
			continue
		}
		text := entitySourceText(src, e.StartLine, e.EndLine)
		for _, match := range callExprRe.FindAllString(text, -1) {
			target := strings.TrimSpace(strings.TrimSuffix(match, "("))
			target = strings.TrimSpace(target)
			if target == "" {
				continue
			}
			targetName := lastRelationSegment(target)
			if targetName == "" || callKeywordDeny[targetName] {
				continue
			}
			// Skip the function declaration itself, e.g. `func Foo(`.
			if targetName == e.Name && strings.HasPrefix(strings.TrimSpace(text), "func ") {
				continue
			}
			addUnresolved(dedup, model.UnresolvedRelation{
				SourceID:        e.ID,
				TargetName:      targetName,
				TargetQualified: target,
				Type:            model.RelationCalls,
				Context:         shortContext(target),
			})
		}
	}

	out := make([]model.UnresolvedRelation, 0, len(dedup))
	for _, rel := range dedup {
		out = append(out, rel)
	}
	return out
}

func addUnresolved(m map[string]model.UnresolvedRelation, rel model.UnresolvedRelation) {
	if rel.SourceID == "" || rel.TargetName == "" || rel.Type == "" {
		return
	}
	key := rel.SourceID + "\x00" + string(rel.Type) + "\x00" + rel.TargetName
	if _, ok := m[key]; ok {
		return
	}
	m[key] = rel
}

func entitySourceText(src []byte, startLine, endLine int) string {
	if startLine <= 0 || endLine < startLine {
		return ""
	}
	lines := strings.Split(string(src), "\n")
	if startLine > len(lines) {
		return ""
	}
	if endLine > len(lines) {
		endLine = len(lines)
	}
	return strings.Join(lines[startLine-1:endLine], "\n")
}

func lastRelationSegment(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "::"); i >= 0 {
		return s[i+2:]
	}
	if i := strings.LastIndex(s, "."); i >= 0 {
		return s[i+1:]
	}
	return s
}

func shortContext(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 120 {
		return s
	}
	return s[:117] + "..."
}
