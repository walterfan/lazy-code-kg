package syncer

import (
	"strconv"
	"strings"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
)

// buildChunks produces one CodeChunk per real (non-synthetic) entity.
//
// Chunk content is built from the entity's signature + doc string + body
// (body only when IncludeBody=true at parse time, which is what populates
// entity.Body). Entities whose chunk content would be empty are skipped:
// embedding empty strings provides no retrieval signal and burns tokens.
//
// Synthetic entities — import placeholders whose FilePath starts with "@"
// (e.g. "@imports/foo") and have no real source location — are skipped.
// Embedding "@imports/foo" cannot return useful code.
//
// Each chunk records the source file path and line range in metadata so
// vector hits can render "where" without rejoining to the entities row.
//
// Chunk IDs are deterministic — `<entity_id>:0` — so re-indexing an
// unchanged entity hits the chunks ON CONFLICT(id) DO UPDATE branch in
// the store and keeps the FTS5 chunks_fts content row in sync.
func buildChunks(entities []model.CodeEntity) []model.CodeChunk {
	if len(entities) == 0 {
		return nil
	}
	out := make([]model.CodeChunk, 0, len(entities))
	for _, e := range entities {
		if isSyntheticEntity(e) {
			continue
		}
		content := chunkContent(e)
		if strings.TrimSpace(content) == "" {
			continue
		}
		meta := map[string]string{
			"file_path":  e.FilePath,
			"language":   e.Language,
			"kind":       string(e.Type),
			"start_line": strconv.Itoa(e.StartLine),
			"end_line":   strconv.Itoa(e.EndLine),
		}
		if q, ok := e.Metadata["qualified_name"]; ok && q != "" {
			meta["qualified_name"] = q
		}
		if e.Name != "" {
			meta["name"] = e.Name
		}
		out = append(out, model.CodeChunk{
			ID:         e.ID + ":0",
			EntityID:   e.ID,
			ChunkIndex: 0,
			Content:    content,
			Metadata:   meta,
		})
	}
	return out
}

// isSyntheticEntity returns true for parser-emitted placeholder entities
// (imports, type references) that have no real source location. They use
// FilePath strings that begin with "@" — the convention documented in
// internal/store/sqlite/sqlite.go's DeleteFiles comment.
func isSyntheticEntity(e model.CodeEntity) bool {
	return strings.HasPrefix(e.FilePath, "@")
}

// chunkContent builds the embedding-time text for one entity. The shape
// is intentionally simple: a header line with the qualified name (so an
// embedder sees the symbol verbatim), then doc string, signature, and
// body in that order — each section omitted when empty.
//
// The header trick dramatically improves recall for symbol-style queries
// like "Authenticate"; without it, the entity body alone often pushes the
// symbol past the embedding window or dilutes its salience.
func chunkContent(e model.CodeEntity) string {
	var b strings.Builder
	if name := chunkHeaderName(e); name != "" {
		b.WriteString(name)
		b.WriteByte('\n')
	}
	if e.DocString != "" {
		b.WriteString(strings.TrimSpace(e.DocString))
		b.WriteByte('\n')
	}
	if e.Signature != "" {
		b.WriteString(strings.TrimSpace(e.Signature))
		b.WriteByte('\n')
	}
	if e.Body != "" {
		b.WriteString(strings.TrimSpace(e.Body))
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

func chunkHeaderName(e model.CodeEntity) string {
	if q, ok := e.Metadata["qualified_name"]; ok && q != "" {
		return q
	}
	return e.Name
}
