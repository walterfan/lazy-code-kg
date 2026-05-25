// Package treesitter contains tree-sitter-backed parsers. The Go parser
// is the only implementation in this change; others land in
// codekg-multi-language-parsers.
package treesitter

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
)

// RepoID derives a stable repo identifier from an absolute path.
// Used for both the SQLite filename hash and the entity ID prefix.
func RepoID(absPath string) string {
	clean := filepath.Clean(absPath)
	sum := sha256.Sum256([]byte(clean))
	return hex.EncodeToString(sum[:])[:12]
}

// EntityID computes the deterministic 16-hex entity ID per design.md.
//
//	id = sha256(repoID + "\x00" + relPath + "\x00" + kind + "\x00" + qualifiedName + "\x00" + signatureHash)[:16]
//	signatureHash = sha256(normalizedSignature)[:8]
func EntityID(repoID, relPath, kind, qualifiedName, signature string) string {
	normRel := filepath.ToSlash(relPath)
	sigHash := sha256.Sum256([]byte(normalizeSignature(signature)))
	sigHashHex := hex.EncodeToString(sigHash[:])[:8]
	parts := strings.Join([]string{repoID, normRel, kind, qualifiedName, sigHashHex}, "\x00")
	sum := sha256.Sum256([]byte(parts))
	return hex.EncodeToString(sum[:])[:16]
}

// normalizeSignature collapses whitespace so trivial formatting changes
// (gofmt re-runs, comment additions) don't change entity IDs.
func normalizeSignature(s string) string {
	var b strings.Builder
	prevSpace := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	return strings.TrimSpace(b.String())
}
