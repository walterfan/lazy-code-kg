package sqlite

// sqlite-vec support for the codekg vector embedding path.
//
// We rely on `modernc.org/sqlite/vec`'s init-time auto-registration; no
// manual extension load is required. The virtual table for a given
// (provider, model, dimension) is created on demand the first time we
// embed a chunk with that combination.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	_ "modernc.org/sqlite/vec" // registers vec0/vec_distance_*/vec_f32

	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// EnsureModelTable creates the vec virtual table for (provider, model, dim)
// if it does not exist and returns its name. Subsequent calls with the same
// triple are no-ops. Calling with a different dimension for the same
// (provider, model) returns an actionable error: sqlite-vec virtual tables
// are dimension-bound and mixing dimensions silently would corrupt search.
func (d *DB) EnsureModelTable(ctx context.Context, provider, model string, dimension int) (string, error) {
	if provider == "" || model == "" {
		return "", fmt.Errorf("vec: provider and model are required")
	}
	if dimension <= 0 {
		return "", fmt.Errorf("vec: dimension must be > 0, got %d", dimension)
	}
	tableName := vecTableName(provider, model)

	existingDim, exists, err := d.lookupVecTableDimension(ctx, tableName)
	if err != nil {
		return "", err
	}
	if exists {
		if existingDim != dimension {
			return "", fmt.Errorf("vec: table %s already exists with dimension %d; configured model returned dimension %d. "+
				"Re-run `codekg embed --prune-model %s` (deferred) or pick a different model", tableName, existingDim, dimension, model)
		}
		return tableName, nil
	}

	stmt := fmt.Sprintf(
		`CREATE VIRTUAL TABLE %s USING vec0(embedding float[%d])`,
		tableName, dimension,
	)
	if _, err := d.sql.ExecContext(ctx, stmt); err != nil {
		return "", fmt.Errorf("vec: create %s: %w", tableName, err)
	}
	return tableName, nil
}

// VecCheck verifies that sqlite-vec is loaded and reports its version. It
// is intended for `codekg embed` startup so users get an actionable error
// if the build was somehow stripped of the vec extension.
func (d *DB) VecCheck(ctx context.Context) (string, error) {
	var v string
	if err := d.sql.QueryRowContext(ctx, `SELECT vec_version()`).Scan(&v); err != nil {
		return "", fmt.Errorf("sqlite-vec extension not available: %w", err)
	}
	return v, nil
}

// InsertChunkVector stores one chunk's embedding atomically:
//
//  1. Insert into the per-(provider, model) vec virtual table.
//  2. Write the embeddings metadata row (idempotent on content_sha256).
//  3. Map the new rowid back to the chunk_id in vec_chunks_index.
//
// If a vector for the same (chunk_id, provider, model, content_sha256)
// already exists, this is a no-op and (hit=true, err=nil) is returned —
// callers use this to skip unchanged content.
func (d *DB) InsertChunkVector(ctx context.Context, in store.VectorInsert) (hit bool, err error) {
	if in.ChunkID == "" || in.VecTable == "" || in.Provider == "" || in.Model == "" {
		return false, fmt.Errorf("vec: ChunkID, VecTable, Provider, Model are required")
	}
	if in.Dimension <= 0 || len(in.Vector) != in.Dimension {
		return false, fmt.Errorf("vec: vector length %d != dimension %d", len(in.Vector), in.Dimension)
	}
	if in.ContentSHA256 == "" {
		return false, fmt.Errorf("vec: ContentSHA256 is required for idempotent inserts")
	}

	// Idempotency: if we already have an embeddings row with the same
	// content hash for this chunk + provider + model, skip the network
	// and storage cost entirely.
	var existing string
	err = d.sql.QueryRowContext(ctx, `
        SELECT content_sha256 FROM embeddings
        WHERE owner_kind = 'chunk' AND owner_id = ? AND provider = ? AND model = ?`,
		in.ChunkID, in.Provider, in.Model,
	).Scan(&existing)
	switch {
	case err == nil && existing == in.ContentSHA256:
		return true, nil
	case err == nil && existing != in.ContentSHA256:
		// Content changed; remove the stale vector row before inserting.
		if err := d.deleteStaleVector(ctx, in.VecTable, in.ChunkID, in.Provider, in.Model); err != nil {
			return false, err
		}
	case errors.Is(err, sql.ErrNoRows):
		// Fall through to insert.
	default:
		return false, fmt.Errorf("vec: lookup existing: %w", err)
	}

	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}

	// Build vec_f32('[v1,v2,...]') literal. sqlite-vec accepts JSON arrays
	// through vec_f32; this avoids depending on the binary blob format.
	vecLiteral := floatsToJSON(in.Vector)
	res, err := tx.ExecContext(ctx,
		fmt.Sprintf(`INSERT INTO %s(embedding) VALUES (vec_f32(?))`, in.VecTable),
		vecLiteral,
	)
	if err != nil {
		tx.Rollback()
		return false, fmt.Errorf("vec: insert into %s: %w", in.VecTable, err)
	}
	rowid, err := res.LastInsertId()
	if err != nil {
		tx.Rollback()
		return false, fmt.Errorf("vec: rowid: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
        INSERT INTO vec_chunks_index(vec_table, rowid, chunk_id) VALUES (?, ?, ?)`,
		in.VecTable, rowid, in.ChunkID,
	); err != nil {
		tx.Rollback()
		return false, fmt.Errorf("vec: index map: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
        INSERT INTO embeddings(owner_kind, owner_id, provider, model, dimension, content_sha256, created_at)
        VALUES('chunk', ?, ?, ?, ?, ?, ?)
        ON CONFLICT(owner_kind, owner_id, provider, model) DO UPDATE SET
            dimension = excluded.dimension,
            content_sha256 = excluded.content_sha256,
            created_at = excluded.created_at`,
		in.ChunkID, in.Provider, in.Model, in.Dimension, in.ContentSHA256, time.Now().UTC(),
	); err != nil {
		tx.Rollback()
		return false, fmt.Errorf("vec: embeddings metadata: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}
	return false, nil
}

// SearchVector runs KNN against the per-(provider, model) vec table and
// joins back to chunks/entities so callers get scored entities directly.
// repoID may be empty to search across all repos.
func (d *DB) SearchVector(ctx context.Context, repoID string, in store.VectorQuery) ([]store.ScoredEntity, error) {
	if in.VecTable == "" {
		return nil, fmt.Errorf("vec: VecTable is required")
	}
	if len(in.QueryVector) == 0 {
		return nil, fmt.Errorf("vec: empty query vector")
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 10
	}

	// We rank by cosine distance (lower = closer). Convert to a similarity
	// score = -distance so higher = better, matching the FTS sign-flip
	// convention. Callers downstream can normalize if they want.
	args := []any{floatsToJSON(in.QueryVector)}
	q := fmt.Sprintf(`
        SELECT e.id, e.repo_id, e.rel_path, e.kind, e.name, e.qualified_name, e.language,
               e.start_line, e.end_line, e.signature, e.doc_string, e.summary, e.metadata_json,
               vec_distance_cosine(v.embedding, vec_f32(?)) AS dist
        FROM %s v
        JOIN vec_chunks_index vci ON vci.vec_table = ? AND vci.rowid = v.rowid
        JOIN chunks c ON c.id = vci.chunk_id
        JOIN entities e ON e.id = c.entity_id`, in.VecTable)
	args = append(args, in.VecTable)

	if repoID != "" {
		q += ` WHERE e.repo_id = ?`
		args = append(args, repoID)
	}
	q += ` ORDER BY dist ASC LIMIT ?`
	args = append(args, limit)

	rows, err := d.sql.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("vec: knn query: %w", err)
	}
	defer rows.Close()

	var out []store.ScoredEntity
	for rows.Next() {
		var (
			e       = store.ScoredEntity{Source: "vector"}
			qname   string
			metaRaw string
			dist    float64
		)
		if err := rows.Scan(&e.Entity.ID, &e.Entity.RepoID, &e.Entity.FilePath, &e.Entity.Type,
			&e.Entity.Name, &qname, &e.Entity.Language,
			&e.Entity.StartLine, &e.Entity.EndLine, &e.Entity.Signature, &e.Entity.DocString,
			&e.Entity.Summary, &metaRaw, &dist); err != nil {
			return nil, err
		}
		if e.Entity.Metadata == nil {
			e.Entity.Metadata = map[string]string{}
		}
		if metaRaw != "" {
			_ = unmarshalMetadata(metaRaw, &e.Entity.Metadata)
		}
		e.Entity.Metadata["qualified_name"] = qname
		e.Score = -dist // similarity, not distance.
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListChunksWithoutEmbedding returns chunks that do not yet have an
// embedding for the given (provider, model). Callers pass these to the
// embedding provider; the dedupe via content_sha256 happens on insert so
// even if a caller re-runs embed against the same chunks, no duplicate
// network calls are issued for unchanged content (when this method returns
// the row, InsertChunkVector will short-circuit to hit=true).
//
// repoID may be empty to span all repos. limit <= 0 means "no limit".
func (d *DB) ListChunksWithoutEmbedding(ctx context.Context, repoID, provider, model string, limit int) ([]store.ChunkRef, error) {
	q := `
        SELECT c.id, c.entity_id, e.repo_id, c.content
        FROM chunks c
        JOIN entities e ON e.id = c.entity_id
        LEFT JOIN embeddings emb
            ON emb.owner_kind = 'chunk'
            AND emb.owner_id = c.id
            AND emb.provider = ?
            AND emb.model = ?
        WHERE emb.owner_id IS NULL`
	args := []any{provider, model}
	if repoID != "" {
		q += ` AND e.repo_id = ?`
		args = append(args, repoID)
	}
	q += ` ORDER BY c.id`
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}

	rows, err := d.sql.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("vec: list pending chunks: %w", err)
	}
	defer rows.Close()

	var out []store.ChunkRef
	for rows.Next() {
		var r store.ChunkRef
		if err := rows.Scan(&r.ChunkID, &r.EntityID, &r.RepoID, &r.Content); err != nil {
			return nil, err
		}
		r.ContentSHA256 = sha256Hex(r.Content)
		out = append(out, r)
	}
	return out, rows.Err()
}

// LookupVecTable resolves the table name for a (provider, model) pair and
// confirms that embeddings exist. Returns the actionable error specified
// in design.md when nothing has been embedded yet for that pair.
func (d *DB) LookupVecTable(ctx context.Context, provider, model string) (string, int, error) {
	tableName := vecTableName(provider, model)
	dim, exists, err := d.lookupVecTableDimension(ctx, tableName)
	if err != nil {
		return "", 0, err
	}
	if !exists {
		return "", 0, fmt.Errorf(
			"no embeddings exist for provider %q model %q. "+
				"Run `codekg embed --provider %s --model %s` first",
			provider, model, provider, model,
		)
	}
	return tableName, dim, nil
}

// --- helpers ---

func (d *DB) lookupVecTableDimension(ctx context.Context, tableName string) (int, bool, error) {
	var sqlText string
	err := d.sql.QueryRowContext(ctx,
		`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`,
		tableName,
	).Scan(&sqlText)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("vec: lookup table %s: %w", tableName, err)
	}
	dim, ok := parseVecDimension(sqlText)
	if !ok {
		return 0, true, fmt.Errorf("vec: cannot parse dimension from existing table %s definition", tableName)
	}
	return dim, true, nil
}

func (d *DB) deleteStaleVector(ctx context.Context, vecTable, chunkID, provider, model string) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx,
		`SELECT rowid FROM vec_chunks_index WHERE vec_table = ? AND chunk_id = ?`,
		vecTable, chunkID,
	)
	if err != nil {
		tx.Rollback()
		return err
	}
	var rowids []int64
	for rows.Next() {
		var r int64
		if err := rows.Scan(&r); err != nil {
			rows.Close()
			tx.Rollback()
			return err
		}
		rowids = append(rowids, r)
	}
	rows.Close()

	for _, r := range rowids {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE rowid = ?`, vecTable), r); err != nil {
			tx.Rollback()
			return fmt.Errorf("vec: delete stale rowid %d: %w", r, err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM vec_chunks_index WHERE vec_table = ? AND chunk_id = ?`,
		vecTable, chunkID,
	); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM embeddings WHERE owner_kind = 'chunk' AND owner_id = ? AND provider = ? AND model = ?`,
		chunkID, provider, model,
	); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// vecTableName produces a deterministic, SQL-safe identifier from the
// (provider, model) pair.
func vecTableName(provider, model string) string {
	return "vec_chunks_" + slug(provider) + "_" + slug(model)
}

var nonAlnum = regexp.MustCompile(`[^a-zA-Z0-9]+`)

func slug(s string) string {
	s = strings.ToLower(s)
	s = nonAlnum.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	if s == "" {
		s = "x"
	}
	return s
}

var dimRe = regexp.MustCompile(`float\[(\d+)\]`)

// parseVecDimension extracts N from a CREATE VIRTUAL TABLE ... USING vec0(embedding float[N]) statement.
func parseVecDimension(sqlText string) (int, bool) {
	m := dimRe.FindStringSubmatch(sqlText)
	if len(m) != 2 {
		return 0, false
	}
	var n int
	_, err := fmt.Sscanf(m[1], "%d", &n)
	if err != nil {
		return 0, false
	}
	return n, true
}

// floatsToJSON formats a float32 slice as a compact JSON array string,
// which sqlite-vec's vec_f32() accepts. We avoid encoding/json to skip
// the reflection cost on hot paths.
func floatsToJSON(v []float32) string {
	var b strings.Builder
	b.Grow(len(v) * 8)
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%g", f)
	}
	b.WriteByte(']')
	return b.String()
}

// unmarshalMetadata parses a metadata_json string into m.
func unmarshalMetadata(raw string, m *map[string]string) error {
	if *m == nil {
		*m = map[string]string{}
	}
	return json.Unmarshal([]byte(raw), m)
}
