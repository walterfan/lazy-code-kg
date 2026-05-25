package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

// GetEnrichment looks up a prior enrichment by owner/provider/model/prompt.
func (d *DB) GetEnrichment(ctx context.Context, owner store.EnrichmentOwner, provider, modelName, promptHash string) (store.EnrichmentRecord, bool, error) {
	row := d.sql.QueryRowContext(ctx, `
        SELECT owner_kind, owner_id, provider, model, prompt_hash, content_sha256, summary, created_at
        FROM enrichments
        WHERE owner_kind = ? AND owner_id = ? AND provider = ? AND model = ? AND prompt_hash = ?`,
		owner.Kind, owner.ID, provider, modelName, promptHash)
	record, err := scanEnrichment(row)
	if err == sql.ErrNoRows {
		return store.EnrichmentRecord{}, false, nil
	}
	if err != nil {
		return store.EnrichmentRecord{}, false, fmt.Errorf("get enrichment: %w", err)
	}
	return record, true, nil
}

// InsertEnrichment writes provenance and updates the owning entity summary in
// one transaction. Existing rows for the same prompt are updated so reruns after
// source changes replace the current summary.
func (d *DB) InsertEnrichment(ctx context.Context, record store.EnrichmentRecord) error {
	if record.OwnerKind == "" || record.OwnerID == "" {
		return fmt.Errorf("insert enrichment: empty owner")
	}
	if strings.TrimSpace(record.Summary) == "" {
		return fmt.Errorf("insert enrichment: empty summary")
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = time.Now().UTC()
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
        INSERT INTO enrichments(owner_kind, owner_id, provider, model, prompt_hash, content_sha256, summary, created_at)
        VALUES(?,?,?,?,?,?,?,?)
        ON CONFLICT(owner_kind, owner_id, provider, model, prompt_hash) DO UPDATE SET
            content_sha256=excluded.content_sha256,
            summary=excluded.summary,
            created_at=excluded.created_at`,
		record.OwnerKind, record.OwnerID, record.Provider, record.Model, record.PromptHash,
		record.ContentSHA256, record.Summary, record.CreatedAt); err != nil {
		tx.Rollback()
		return fmt.Errorf("insert enrichment: %w", err)
	}
	if record.OwnerKind == "entity" {
		res, err := tx.ExecContext(ctx, `UPDATE entities SET summary = ?, updated_at = ? WHERE id = ?`,
			record.Summary, record.CreatedAt, record.OwnerID)
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("update entity summary: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			tx.Rollback()
			return fmt.Errorf("update entity summary: entity %s not found", record.OwnerID)
		}
	}
	return tx.Commit()
}

// LatestSummary returns the newest summary for owner, or "" when none exists.
func (d *DB) LatestSummary(ctx context.Context, owner store.EnrichmentOwner) (string, error) {
	var summary string
	err := d.sql.QueryRowContext(ctx, `
        SELECT summary
        FROM enrichments
        WHERE owner_kind = ? AND owner_id = ?
        ORDER BY created_at DESC
        LIMIT 1`, owner.Kind, owner.ID).Scan(&summary)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("latest summary: %w", err)
	}
	return summary, nil
}

// ListEntitiesForEnrichment returns persisted entities eligible for summary
// generation before CLI-level privacy filters are applied.
func (d *DB) ListEntitiesForEnrichment(ctx context.Context, repoID string, kinds []model.EntityType, limit int) ([]model.CodeEntity, error) {
	args := []any{}
	q := `
        SELECT id, repo_id, rel_path, kind, name, qualified_name, language,
               start_line, end_line, signature, doc_string, body, summary, metadata_json,
               created_at, updated_at
        FROM entities
        WHERE rel_path NOT LIKE '@%'`
	if repoID != "" {
		q += ` AND repo_id = ?`
		args = append(args, repoID)
	}
	if len(kinds) > 0 {
		q += ` AND kind IN (`
		for i, kind := range kinds {
			if i > 0 {
				q += `,`
			}
			q += `?`
			args = append(args, string(kind))
		}
		q += `)`
	}
	q += ` ORDER BY repo_id, rel_path, start_line, qualified_name`
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := d.sql.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list enrichment entities: %w", err)
	}
	defer rows.Close()
	var out []model.CodeEntity
	for rows.Next() {
		e, err := scanEnrichmentEntity(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func scanEnrichment(row interface{ Scan(dest ...any) error }) (store.EnrichmentRecord, error) {
	var record store.EnrichmentRecord
	err := row.Scan(&record.OwnerKind, &record.OwnerID, &record.Provider, &record.Model,
		&record.PromptHash, &record.ContentSHA256, &record.Summary, &record.CreatedAt)
	return record, err
}

func scanEnrichmentEntity(row interface{ Scan(dest ...any) error }) (model.CodeEntity, error) {
	var e model.CodeEntity
	var qname, metaJSON string
	if err := row.Scan(&e.ID, &e.RepoID, &e.FilePath, &e.Type, &e.Name, &qname, &e.Language,
		&e.StartLine, &e.EndLine, &e.Signature, &e.DocString, &e.Body, &e.Summary, &metaJSON,
		&e.CreatedAt, &e.UpdatedAt); err != nil {
		return model.CodeEntity{}, err
	}
	if metaJSON != "" {
		_ = json.Unmarshal([]byte(metaJSON), &e.Metadata)
	}
	if e.Metadata == nil {
		e.Metadata = map[string]string{}
	}
	e.Metadata["qualified_name"] = qname
	return e, nil
}
