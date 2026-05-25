CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at DATETIME NOT NULL
);

CREATE TABLE repositories (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    abs_path TEXT NOT NULL UNIQUE,
    branch TEXT,
    last_commit TEXT,
    last_sync DATETIME,
    config_json TEXT
);

CREATE TABLE files (
    repo_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
    rel_path TEXT NOT NULL,
    language TEXT NOT NULL,
    content_sha256 TEXT NOT NULL,
    size_bytes INTEGER NOT NULL,
    mtime DATETIME NOT NULL,
    last_indexed_at DATETIME NOT NULL,
    PRIMARY KEY (repo_id, rel_path)
);

CREATE TABLE entities (
    id TEXT PRIMARY KEY,
    repo_id TEXT NOT NULL,
    rel_path TEXT NOT NULL,
    kind TEXT NOT NULL,
    name TEXT NOT NULL,
    qualified_name TEXT NOT NULL,
    language TEXT NOT NULL,
    start_line INTEGER NOT NULL,
    end_line INTEGER NOT NULL,
    signature TEXT NOT NULL DEFAULT '',
    doc_string TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    metadata_json TEXT NOT NULL DEFAULT '{}',
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
    -- Note: no FK to files(repo_id, rel_path). Synthetic entities for imports
    -- carry rel_path values like "@imports/<pkg>" that have no `files` row.
    -- Per-file cleanup is performed explicitly by DeleteFiles instead.
);
CREATE INDEX idx_entities_repo_path ON entities(repo_id, rel_path);
CREATE INDEX idx_entities_kind ON entities(repo_id, kind);
CREATE INDEX idx_entities_qualified ON entities(repo_id, qualified_name);

CREATE TABLE relations (
    source_id TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
    target_id TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
    type TEXT NOT NULL,
    weight REAL NOT NULL DEFAULT 1.0,
    context TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (source_id, target_id, type)
);
CREATE INDEX idx_relations_source ON relations(source_id, type);
CREATE INDEX idx_relations_target ON relations(target_id, type);

CREATE TABLE chunks (
    id TEXT PRIMARY KEY,
    entity_id TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
    chunk_index INTEGER NOT NULL,
    content TEXT NOT NULL,
    metadata_json TEXT NOT NULL DEFAULT '{}',
    created_at DATETIME NOT NULL
);
CREATE INDEX idx_chunks_entity ON chunks(entity_id);

CREATE VIRTUAL TABLE entities_fts USING fts5(
    name,
    qualified_name,
    signature,
    doc_string,
    summary,
    content='entities',
    content_rowid='rowid',
    tokenize='unicode61'
);

CREATE TRIGGER entities_ai AFTER INSERT ON entities BEGIN
    INSERT INTO entities_fts(rowid, name, qualified_name, signature, doc_string, summary)
    VALUES (new.rowid, new.name, new.qualified_name, new.signature, new.doc_string, new.summary);
END;

CREATE TRIGGER entities_ad AFTER DELETE ON entities BEGIN
    INSERT INTO entities_fts(entities_fts, rowid, name, qualified_name, signature, doc_string, summary)
    VALUES('delete', old.rowid, old.name, old.qualified_name, old.signature, old.doc_string, old.summary);
END;

CREATE TRIGGER entities_au AFTER UPDATE ON entities BEGIN
    INSERT INTO entities_fts(entities_fts, rowid, name, qualified_name, signature, doc_string, summary)
    VALUES('delete', old.rowid, old.name, old.qualified_name, old.signature, old.doc_string, old.summary);
    INSERT INTO entities_fts(rowid, name, qualified_name, signature, doc_string, summary)
    VALUES (new.rowid, new.name, new.qualified_name, new.signature, new.doc_string, new.summary);
END;

CREATE VIRTUAL TABLE chunks_fts USING fts5(
    content,
    content='chunks',
    content_rowid='rowid',
    tokenize='unicode61'
);

CREATE TRIGGER chunks_ai AFTER INSERT ON chunks BEGIN
    INSERT INTO chunks_fts(rowid, content) VALUES (new.rowid, new.content);
END;

CREATE TRIGGER chunks_ad AFTER DELETE ON chunks BEGIN
    INSERT INTO chunks_fts(chunks_fts, rowid, content) VALUES('delete', old.rowid, old.content);
END;

CREATE TRIGGER chunks_au AFTER UPDATE ON chunks BEGIN
    INSERT INTO chunks_fts(chunks_fts, rowid, content) VALUES('delete', old.rowid, old.content);
    INSERT INTO chunks_fts(rowid, content) VALUES (new.rowid, new.content);
END;

-- Reserved for codekg-vector-embeddings (tier-2). Created empty so future
-- migrations can extend it without a destructive change.
CREATE TABLE embeddings (
    owner_kind TEXT NOT NULL,
    owner_id TEXT NOT NULL,
    provider TEXT NOT NULL,
    model TEXT NOT NULL,
    dimension INTEGER NOT NULL,
    content_sha256 TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    PRIMARY KEY (owner_kind, owner_id, provider, model)
);
