CREATE TABLE relations_unresolved (
    source_id TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
    target_name TEXT NOT NULL,
    target_qualified TEXT NOT NULL DEFAULT '',
    type TEXT NOT NULL,
    context TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL,
    PRIMARY KEY (source_id, target_name, type)
);

CREATE INDEX idx_relations_unresolved_source_type
    ON relations_unresolved(source_id, type);

CREATE INDEX idx_relations_unresolved_target_type
    ON relations_unresolved(target_name, type);

CREATE INDEX idx_relations_unresolved_qualified_type
    ON relations_unresolved(target_qualified, type);
