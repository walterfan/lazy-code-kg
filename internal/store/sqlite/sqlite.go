// Package sqlite is the SQLite-backed implementation of the codekg
// store interfaces. It uses modernc.org/sqlite (CGO-free) and applies
// embedded schema migrations on Open.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

// DB wraps *sql.DB with the codekg store interface implementations.
type DB struct {
	sql *sql.DB
}

// Open opens (creating if needed) a SQLite database at path and applies
// pending migrations. Foreign keys are enabled per connection.
func Open(ctx context.Context, path string) (*DB, error) {
	if path == "" {
		return nil, fmt.Errorf("sqlite: empty path")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("sqlite: mkdir %s: %w", dir, err)
		}
	}
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open %s: %w", path, err)
	}
	db.SetMaxOpenConns(1) // serialize writes; modernc.org/sqlite is goroutine-safe but WAL+single-writer is simplest.
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("sqlite: ping: %w", err)
	}
	if err := applyMigrations(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &DB{sql: db}, nil
}

// OpenReadOnly opens an existing database without running migrations and
// returns an error if no migration has been applied. Used by query/graph.
func OpenReadOnly(ctx context.Context, path string) (*DB, error) {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("database does not exist at %s; run `codekg index <path>` first", path)
		}
		return nil, fmt.Errorf("sqlite: stat %s: %w", path, err)
	}
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&mode=ro"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open %s: %w", path, err)
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	migrated, err := IsMigrated(ctx, db)
	if err != nil {
		db.Close()
		return nil, err
	}
	if !migrated {
		db.Close()
		return nil, fmt.Errorf("database at %s has no schema; run `codekg index <path>` first", path)
	}
	return &DB{sql: db}, nil
}

// Close releases the underlying connection.
func (d *DB) Close() error { return d.sql.Close() }

// Raw exposes the underlying *sql.DB for tests.
func (d *DB) Raw() *sql.DB { return d.sql }

// --- RepoStore ---

func (d *DB) Upsert(ctx context.Context, r model.Repository) error {
	cfg, _ := json.Marshal(r.Config)
	_, err := d.sql.ExecContext(ctx, `
        INSERT INTO repositories(id, name, abs_path, branch, last_commit, last_sync, config_json)
        VALUES(?,?,?,?,?,?,?)
        ON CONFLICT(id) DO UPDATE SET
            name=excluded.name,
            abs_path=excluded.abs_path,
            branch=excluded.branch,
            last_commit=excluded.last_commit,
            last_sync=excluded.last_sync,
            config_json=excluded.config_json
    `, r.ID, r.Name, r.URL, r.Branch, r.LastCommit, nullableTime(r.LastSync), string(cfg))
	if err != nil {
		return fmt.Errorf("upsert repo: %w", err)
	}
	return nil
}

func (d *DB) Get(ctx context.Context, id string) (model.Repository, error) {
	var r model.Repository
	var cfgJSON sql.NullString
	var lastSync sql.NullTime
	err := d.sql.QueryRowContext(ctx, `SELECT id, name, abs_path, branch, last_commit, last_sync, config_json FROM repositories WHERE id = ?`, id).
		Scan(&r.ID, &r.Name, &r.URL, &r.Branch, &r.LastCommit, &lastSync, &cfgJSON)
	if err != nil {
		return model.Repository{}, fmt.Errorf("get repo %s: %w", id, err)
	}
	if lastSync.Valid {
		r.LastSync = lastSync.Time
	}
	if cfgJSON.Valid && cfgJSON.String != "" {
		_ = json.Unmarshal([]byte(cfgJSON.String), &r.Config)
	}
	return r, nil
}

func (d *DB) List(ctx context.Context) ([]model.Repository, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT id, name, abs_path, branch, last_commit, last_sync, config_json FROM repositories ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list repos: %w", err)
	}
	defer rows.Close()
	var out []model.Repository
	for rows.Next() {
		var r model.Repository
		var cfgJSON sql.NullString
		var lastSync sql.NullTime
		if err := rows.Scan(&r.ID, &r.Name, &r.URL, &r.Branch, &r.LastCommit, &lastSync, &cfgJSON); err != nil {
			return nil, err
		}
		if lastSync.Valid {
			r.LastSync = lastSync.Time
		}
		if cfgJSON.Valid && cfgJSON.String != "" {
			_ = json.Unmarshal([]byte(cfgJSON.String), &r.Config)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (d *DB) UpdateLastSync(ctx context.Context, id string, last time.Time) error {
	_, err := d.sql.ExecContext(ctx, `UPDATE repositories SET last_sync = ? WHERE id = ?`, last, id)
	if err != nil {
		return fmt.Errorf("update last_sync: %w", err)
	}
	return nil
}

// --- FileSyncStore ---

func (d *DB) ListFiles(ctx context.Context, repoID string) ([]store.FileSync, error) {
	rows, err := d.sql.QueryContext(ctx, `
        SELECT repo_id, rel_path, language, content_sha256, size_bytes, mtime, last_indexed_at
        FROM files WHERE repo_id = ?`, repoID)
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}
	defer rows.Close()
	var out []store.FileSync
	for rows.Next() {
		var f store.FileSync
		if err := rows.Scan(&f.RepoID, &f.RelPath, &f.Language, &f.ContentSHA256, &f.SizeBytes, &f.Mtime, &f.LastIndexedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// DeleteFiles removes per-file rows AND their entities (and via the entity
// FK cascade, any relations and chunks that reference those entities). The
// entities table does not have a FK to files because synthetic entities for
// imports use rel_path values like "@imports/<pkg>" that have no files row;
// per-file cleanup is therefore explicit here.
func (d *DB) DeleteFiles(ctx context.Context, repoID string, relPaths []string) error {
	if len(relPaths) == 0 {
		return nil
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	delEnt, err := tx.PrepareContext(ctx, `DELETE FROM entities WHERE repo_id = ? AND rel_path = ?`)
	if err != nil {
		tx.Rollback()
		return err
	}
	defer delEnt.Close()
	delFile, err := tx.PrepareContext(ctx, `DELETE FROM files WHERE repo_id = ? AND rel_path = ?`)
	if err != nil {
		tx.Rollback()
		return err
	}
	defer delFile.Close()
	for _, p := range relPaths {
		if _, err := delEnt.ExecContext(ctx, repoID, p); err != nil {
			tx.Rollback()
			return fmt.Errorf("delete entities for %s: %w", p, err)
		}
		if _, err := delFile.ExecContext(ctx, repoID, p); err != nil {
			tx.Rollback()
			return fmt.Errorf("delete file row %s: %w", p, err)
		}
	}
	return tx.Commit()
}

// --- IndexWriter ---

// WriteFileBatch persists a single file's contribution: the file row,
// its entities, relations, and chunks, all in one transaction.
//
// Callers SHOULD have already deleted the prior `files` row (if any)
// so the entity FK cascade clears stale entities/relations/chunks.
func (d *DB) WriteFileBatch(ctx context.Context, batch store.FileBatch) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
        INSERT INTO files(repo_id, rel_path, language, content_sha256, size_bytes, mtime, last_indexed_at)
        VALUES(?,?,?,?,?,?,?)
        ON CONFLICT(repo_id, rel_path) DO UPDATE SET
            language=excluded.language,
            content_sha256=excluded.content_sha256,
            size_bytes=excluded.size_bytes,
            mtime=excluded.mtime,
            last_indexed_at=excluded.last_indexed_at
    `, batch.File.RepoID, batch.File.RelPath, batch.File.Language,
		batch.File.ContentSHA256, batch.File.SizeBytes, batch.File.Mtime, batch.File.LastIndexedAt); err != nil {
		tx.Rollback()
		return fmt.Errorf("upsert file row: %w", err)
	}

	if len(batch.Entities) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
            INSERT INTO entities(id, repo_id, rel_path, kind, name, qualified_name, language,
                start_line, end_line, signature, doc_string, body, summary, metadata_json,
                created_at, updated_at)
            VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
            ON CONFLICT(id) DO UPDATE SET
                kind=excluded.kind,
                name=excluded.name,
                qualified_name=excluded.qualified_name,
                language=excluded.language,
                start_line=excluded.start_line,
                end_line=excluded.end_line,
                signature=excluded.signature,
                doc_string=excluded.doc_string,
                body=excluded.body,
                summary=excluded.summary,
                metadata_json=excluded.metadata_json,
                updated_at=excluded.updated_at
        `)
		if err != nil {
			tx.Rollback()
			return err
		}
		now := time.Now().UTC()
		for _, e := range batch.Entities {
			meta, _ := json.Marshal(e.Metadata)
			if e.CreatedAt.IsZero() {
				e.CreatedAt = now
			}
			if e.UpdatedAt.IsZero() {
				e.UpdatedAt = now
			}
			if _, err := stmt.ExecContext(ctx, e.ID, e.RepoID, e.FilePath, string(e.Type), e.Name, qualifiedNameOf(e), e.Language,
				e.StartLine, e.EndLine, e.Signature, e.DocString, e.Body, e.Summary, string(meta),
				e.CreatedAt, e.UpdatedAt); err != nil {
				stmt.Close()
				tx.Rollback()
				return fmt.Errorf("insert entity %s: %w", e.ID, err)
			}
		}
		stmt.Close()
	}

	if len(batch.Relations) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
            INSERT INTO relations(source_id, target_id, type, weight, context)
            VALUES(?,?,?,?,?)
            ON CONFLICT(source_id, target_id, type) DO UPDATE SET
                weight=excluded.weight,
                context=excluded.context
        `)
		if err != nil {
			tx.Rollback()
			return err
		}
		for _, r := range batch.Relations {
			if _, err := stmt.ExecContext(ctx, r.SourceID, r.TargetID, string(r.Type), r.Weight, r.Context); err != nil {
				stmt.Close()
				tx.Rollback()
				return fmt.Errorf("insert relation %s->%s: %w", r.SourceID, r.TargetID, err)
			}
		}
		stmt.Close()
	}

	if len(batch.UnresolvedRelations) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
            INSERT INTO relations_unresolved(source_id, target_name, target_qualified, type, context, created_at)
            VALUES(?,?,?,?,?,?)
            ON CONFLICT(source_id, target_name, type) DO UPDATE SET
                target_qualified=excluded.target_qualified,
                context=excluded.context,
                created_at=excluded.created_at
        `)
		if err != nil {
			tx.Rollback()
			return err
		}
		now := time.Now().UTC()
		for _, r := range batch.UnresolvedRelations {
			if r.CreatedAt.IsZero() {
				r.CreatedAt = now
			}
			if _, err := stmt.ExecContext(ctx, r.SourceID, r.TargetName, r.TargetQualified, string(r.Type), r.Context, r.CreatedAt); err != nil {
				stmt.Close()
				tx.Rollback()
				return fmt.Errorf("insert unresolved relation %s -> %s: %w", r.SourceID, r.TargetName, err)
			}
		}
		stmt.Close()
	}

	if len(batch.Chunks) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
            INSERT INTO chunks(id, entity_id, chunk_index, content, metadata_json, created_at)
            VALUES(?,?,?,?,?,?)
            ON CONFLICT(id) DO UPDATE SET
                content=excluded.content,
                metadata_json=excluded.metadata_json
        `)
		if err != nil {
			tx.Rollback()
			return err
		}
		now := time.Now().UTC()
		for _, c := range batch.Chunks {
			meta, _ := json.Marshal(c.Metadata)
			if c.CreatedAt.IsZero() {
				c.CreatedAt = now
			}
			if _, err := stmt.ExecContext(ctx, c.ID, c.EntityID, c.ChunkIndex, c.Content, string(meta), c.CreatedAt); err != nil {
				stmt.Close()
				tx.Rollback()
				return err
			}
		}
		stmt.Close()
	}

	return tx.Commit()
}

// --- KeywordSearcher ---

// SearchEntities runs an FTS5 MATCH and returns scored entities,
// each tagged with source="fulltext".
func (d *DB) SearchEntities(ctx context.Context, repoID, query string, limit int) ([]store.ScoredEntity, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("empty query")
	}
	matchQuery := fts5FreeTextQuery(query)
	if matchQuery == "" {
		return nil, fmt.Errorf("empty query")
	}
	if limit <= 0 {
		limit = 10
	}
	args := []any{}
	sqlStr := `
        SELECT e.id, e.repo_id, e.rel_path, e.kind, e.name, e.qualified_name, e.language,
               e.start_line, e.end_line, e.signature, e.doc_string, e.summary, e.metadata_json,
               bm25(entities_fts) AS score
        FROM entities_fts
        JOIN entities e ON e.rowid = entities_fts.rowid
        WHERE entities_fts MATCH ?`
	args = append(args, matchQuery)
	if repoID != "" {
		sqlStr += ` AND e.repo_id = ?`
		args = append(args, repoID)
	}
	sqlStr += ` ORDER BY score LIMIT ?`
	args = append(args, limit)

	rows, err := d.sql.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, fmt.Errorf("fts query: %w", err)
	}
	defer rows.Close()

	var out []store.ScoredEntity
	for rows.Next() {
		var e model.CodeEntity
		var qname, metaJSON string
		var bm25 float64
		if err := rows.Scan(&e.ID, &e.RepoID, &e.FilePath, &e.Type, &e.Name, &qname, &e.Language,
			&e.StartLine, &e.EndLine, &e.Signature, &e.DocString, &e.Summary, &metaJSON, &bm25); err != nil {
			return nil, err
		}
		if metaJSON != "" {
			_ = json.Unmarshal([]byte(metaJSON), &e.Metadata)
		}
		if e.Metadata == nil {
			e.Metadata = map[string]string{}
		}
		e.Metadata["qualified_name"] = qname
		// FTS5 BM25 returns a smaller (more negative) value for better matches.
		// Flip sign so higher score = better, easier for downstream merging.
		out = append(out, store.ScoredEntity{Entity: e, Score: -bm25, Source: "fulltext"})
	}
	return out, rows.Err()
}

// fts5FreeTextQuery formats user input as a safe FTS5 MATCH expression.
// FTS5's query language treats characters like apostrophes, quotes, and
// punctuation as syntax. The CLI accepts natural-language text, not an FTS
// expression, so each whitespace-delimited field is wrapped as an FTS5 phrase.
// This preserves the existing "all terms" behavior for multi-word searches
// while preventing inputs like "what's the entry" from becoming syntax errors.
func fts5FreeTextQuery(query string) string {
	fields := strings.Fields(query)
	if len(fields) == 0 {
		return ""
	}
	quoted := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.ReplaceAll(field, `"`, `""`)
		quoted = append(quoted, `"`+field+`"`)
	}
	return strings.Join(quoted, " ")
}

func nullableTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

// qualifiedNameOf prefers Metadata["qualified_name"] then falls back to
// "<package>.<Name>" for callers that haven't computed an FQN.
func qualifiedNameOf(e model.CodeEntity) string {
	if q, ok := e.Metadata["qualified_name"]; ok && q != "" {
		return q
	}
	if pkg, ok := e.Metadata["package"]; ok && pkg != "" && e.Name != "" {
		return pkg + "." + e.Name
	}
	return e.Name
}
