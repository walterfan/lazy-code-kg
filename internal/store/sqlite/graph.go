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

// ListUnresolvedRelations returns staged relation candidates for one repo.
func (d *DB) ListUnresolvedRelations(ctx context.Context, repoID string) ([]model.UnresolvedRelation, error) {
	rows, err := d.sql.QueryContext(ctx, `
        SELECT ru.source_id, ru.target_name, ru.target_qualified, ru.type, ru.context, ru.created_at
        FROM relations_unresolved ru
        JOIN entities e ON e.id = ru.source_id
        WHERE e.repo_id = ?
        ORDER BY ru.source_id, ru.type, ru.target_name`, repoID)
	if err != nil {
		return nil, fmt.Errorf("list unresolved relations: %w", err)
	}
	defer rows.Close()

	var out []model.UnresolvedRelation
	for rows.Next() {
		var r model.UnresolvedRelation
		if err := rows.Scan(&r.SourceID, &r.TargetName, &r.TargetQualified, &r.Type, &r.Context, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CountUnresolvedRelations counts staged relations left unresolved for a repo.
func (d *DB) CountUnresolvedRelations(ctx context.Context, repoID string) (int, error) {
	var n int
	err := d.sql.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM relations_unresolved ru
        JOIN entities e ON e.id = ru.source_id
        WHERE e.repo_id = ?`, repoID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count unresolved relations: %w", err)
	}
	return n, nil
}

// FindRelationCandidates applies the resolver's three matching tiers.
func (d *DB) FindRelationCandidates(ctx context.Context, repoID string, rel model.UnresolvedRelation) ([]model.CodeEntity, string, error) {
	exactRefs := uniqueNonEmpty(rel.TargetQualified, rel.TargetName)
	for _, ref := range exactRefs {
		matches, err := d.findEntitiesByQualifiedName(ctx, repoID, ref)
		if err != nil {
			return nil, "", err
		}
		if len(matches) > 0 {
			return matches, "exact-qualified", nil
		}
	}

	suffixRefs := uniqueNonEmpty(rel.TargetQualified, rel.TargetName)
	for _, ref := range suffixRefs {
		matches, err := d.findEntitiesByQualifiedSuffix(ctx, repoID, ref)
		if err != nil {
			return nil, "", err
		}
		if len(matches) > 0 {
			return matches, "suffix", nil
		}
	}

	matches, err := d.findEntitiesByName(ctx, repoID, rel.TargetName)
	if err != nil {
		return nil, "", err
	}
	if len(matches) > 0 {
		return matches, "repo-name", nil
	}
	return nil, "", nil
}

// ResolveUnresolvedRelation writes resolved relation edges and removes the
// staging row. Empty matches preserve the staging row for later inspection.
func (d *DB) ResolveUnresolvedRelation(ctx context.Context, rel model.UnresolvedRelation, matches []model.CodeEntity, rule string) error {
	if len(matches) == 0 {
		return nil
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	weight := 1.0 / float64(len(matches))
	contextText := strings.TrimSpace(rel.Context)
	if rule != "" {
		if contextText != "" {
			contextText += " "
		}
		contextText += "resolved_by=" + rule
	}
	stmt, err := tx.PrepareContext(ctx, `
        INSERT INTO relations(source_id, target_id, type, weight, context)
        VALUES(?,?,?,?,?)
        ON CONFLICT(source_id, target_id, type) DO UPDATE SET
            weight=excluded.weight,
            context=excluded.context`)
	if err != nil {
		tx.Rollback()
		return err
	}
	for _, m := range matches {
		if _, err := stmt.ExecContext(ctx, rel.SourceID, m.ID, string(rel.Type), weight, contextText); err != nil {
			stmt.Close()
			tx.Rollback()
			return fmt.Errorf("insert resolved relation %s -> %s: %w", rel.SourceID, m.ID, err)
		}
	}
	stmt.Close()
	if _, err := tx.ExecContext(ctx, `
        DELETE FROM relations_unresolved
        WHERE source_id = ? AND target_name = ? AND type = ?`,
		rel.SourceID, rel.TargetName, string(rel.Type)); err != nil {
		tx.Rollback()
		return fmt.Errorf("delete resolved staging row: %w", err)
	}
	return tx.Commit()
}

// FindEntities resolves a CLI entity reference by exact id, exact qualified
// name, then bare name. It intentionally returns multiple bare-name matches so
// the CLI can ask the user to disambiguate.
func (d *DB) FindEntities(ctx context.Context, repoID, ref string) ([]model.CodeEntity, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, fmt.Errorf("empty entity reference")
	}
	if e, err := d.GetEntity(ctx, ref); err == nil {
		if repoID == "" || e.RepoID == repoID {
			return []model.CodeEntity{e}, nil
		}
	} else if err != sql.ErrNoRows {
		return nil, err
	}
	if matches, err := d.findEntitiesByQualifiedName(ctx, repoID, ref); err != nil {
		return nil, err
	} else if len(matches) > 0 {
		return matches, nil
	}
	return d.findEntitiesByName(ctx, repoID, ref)
}

// GetEntity returns one entity by ID.
func (d *DB) GetEntity(ctx context.Context, id string) (model.CodeEntity, error) {
	row := d.sql.QueryRowContext(ctx, `
        SELECT id, repo_id, rel_path, kind, name, qualified_name, language,
               start_line, end_line, signature, doc_string, body, summary, metadata_json,
               created_at, updated_at
        FROM entities
        WHERE id = ?`, id)
	return scanEntityRow(row)
}

// ListEntities returns persisted entities in stable source-location order.
func (d *DB) ListEntities(ctx context.Context, opts store.EntityListOptions) ([]model.CodeEntity, error) {
	queryArgs := []any{}
	q := `
        SELECT id, repo_id, rel_path, kind, name, qualified_name, language,
               start_line, end_line, signature, doc_string, body, summary, metadata_json,
               created_at, updated_at
        FROM entities`
	var predicates []string
	if opts.RepoID != "" {
		predicates = append(predicates, "repo_id = ?")
		queryArgs = append(queryArgs, opts.RepoID)
	}
	if len(opts.Kinds) > 0 {
		placeholders := make([]string, 0, len(opts.Kinds))
		for _, kind := range opts.Kinds {
			placeholders = append(placeholders, "?")
			queryArgs = append(queryArgs, string(kind))
		}
		predicates = append(predicates, "kind IN ("+strings.Join(placeholders, ",")+")")
	}
	if len(predicates) > 0 {
		q += " WHERE " + strings.Join(predicates, " AND ")
	}
	q += " ORDER BY repo_id, rel_path, start_line, kind, name, id"
	if opts.Limit > 0 {
		q += " LIMIT ?"
		queryArgs = append(queryArgs, opts.Limit)
	}

	rows, err := d.sql.QueryContext(ctx, q, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("list entities: %w", err)
	}
	defer rows.Close()
	var out []model.CodeEntity
	for rows.Next() {
		e, err := scanEntityScanner(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// NeighborEdges returns direct relation edges adjacent to entityID.
func (d *DB) NeighborEdges(ctx context.Context, entityID string, relationTypes []model.RelationType, direction store.GraphDirection) ([]store.GraphEdge, error) {
	if direction == "" {
		direction = store.GraphBoth
	}
	var out []store.GraphEdge
	if direction == store.GraphOutgoing || direction == store.GraphBoth {
		edges, err := d.neighborEdges(ctx, entityID, relationTypes, true)
		if err != nil {
			return nil, err
		}
		out = append(out, edges...)
	}
	if direction == store.GraphIncoming || direction == store.GraphBoth {
		edges, err := d.neighborEdges(ctx, entityID, relationTypes, false)
		if err != nil {
			return nil, err
		}
		out = append(out, edges...)
	}
	return out, nil
}

func (d *DB) neighborEdges(ctx context.Context, entityID string, relationTypes []model.RelationType, outgoing bool) ([]store.GraphEdge, error) {
	args := []any{entityID}
	where := "source_id = ?"
	if !outgoing {
		where = "target_id = ?"
	}
	q := `SELECT source_id, target_id, type, weight, context FROM relations WHERE ` + where
	if len(relationTypes) > 0 {
		q += ` AND type IN (`
		for i, t := range relationTypes {
			if i > 0 {
				q += `,`
			}
			q += `?`
			args = append(args, string(t))
		}
		q += `)`
	}
	q += ` ORDER BY type, source_id, target_id`
	rows, err := d.sql.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("neighbor edges: %w", err)
	}
	defer rows.Close()
	var out []store.GraphEdge
	for rows.Next() {
		var e store.GraphEdge
		if err := rows.Scan(&e.SourceID, &e.TargetID, &e.Type, &e.Weight, &e.Context); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (d *DB) findEntitiesByQualifiedName(ctx context.Context, repoID, qname string) ([]model.CodeEntity, error) {
	return d.findEntities(ctx, repoID, `qualified_name = ?`, qname)
}

func (d *DB) findEntitiesByQualifiedSuffix(ctx context.Context, repoID, suffix string) ([]model.CodeEntity, error) {
	suffix = strings.TrimPrefix(suffix, ".")
	return d.findEntities(ctx, repoID, `(qualified_name = ? OR qualified_name LIKE ?)`, suffix, "%."+suffix)
}

func (d *DB) findEntitiesByName(ctx context.Context, repoID, name string) ([]model.CodeEntity, error) {
	return d.findEntities(ctx, repoID, `name = ?`, name)
}

func (d *DB) findEntities(ctx context.Context, repoID, predicate string, args ...any) ([]model.CodeEntity, error) {
	queryArgs := []any{}
	q := `
        SELECT id, repo_id, rel_path, kind, name, qualified_name, language,
               start_line, end_line, signature, doc_string, body, summary, metadata_json,
               created_at, updated_at
        FROM entities
        WHERE `
	if repoID != "" {
		q += `repo_id = ? AND `
		queryArgs = append(queryArgs, repoID)
	}
	q += predicate + ` ORDER BY qualified_name, id`
	queryArgs = append(queryArgs, args...)
	rows, err := d.sql.QueryContext(ctx, q, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("find entities: %w", err)
	}
	defer rows.Close()
	var out []model.CodeEntity
	for rows.Next() {
		e, err := scanEntityScanner(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type entityScanner interface {
	Scan(dest ...any) error
}

func scanEntityRow(row *sql.Row) (model.CodeEntity, error) {
	e, err := scanEntityScanner(row)
	if err != nil {
		return model.CodeEntity{}, err
	}
	return e, nil
}

func scanEntityScanner(scanner entityScanner) (model.CodeEntity, error) {
	var e model.CodeEntity
	var qname, metaJSON string
	if err := scanner.Scan(&e.ID, &e.RepoID, &e.FilePath, &e.Type, &e.Name, &qname, &e.Language,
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

func uniqueNonEmpty(values ...string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func nowUTC(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now().UTC()
	}
	return t
}
