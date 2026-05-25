CREATE TABLE enrichments (
    owner_kind TEXT NOT NULL,
    owner_id TEXT NOT NULL,
    provider TEXT NOT NULL,
    model TEXT NOT NULL,
    prompt_hash TEXT NOT NULL,
    content_sha256 TEXT NOT NULL,
    summary TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    PRIMARY KEY (owner_kind, owner_id, provider, model, prompt_hash)
);

CREATE INDEX idx_enrichments_owner_created
    ON enrichments(owner_kind, owner_id, created_at);

CREATE INDEX idx_enrichments_provider_model
    ON enrichments(provider, model);
