// Package store defines the persistence interfaces for the codekg
// knowledge base. Implementations live in subpackages (currently
// internal/store/sqlite).
package store

import (
	"context"
	"time"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
)

// FileSync is the per-file row that drives incremental indexing.
type FileSync struct {
	RepoID        string
	RelPath       string
	Language      string
	ContentSHA256 string
	SizeBytes     int64
	Mtime         time.Time
	LastIndexedAt time.Time
}

// FileBatch holds everything a single file change contributes during indexing.
// It is written transactionally so relations never reference missing entities.
type FileBatch struct {
	File                FileSync
	Entities            []model.CodeEntity
	Relations           []model.CodeRelation
	UnresolvedRelations []model.UnresolvedRelation
	Chunks              []model.CodeChunk
}

// ScoredEntity is what retrievers return.
type ScoredEntity struct {
	Entity model.CodeEntity
	Score  float64
	Source string
}

// EntityListOptions filters read-only entity inventory listings.
type EntityListOptions struct {
	RepoID string
	Kinds  []model.EntityType
	Limit  int
}

// EntityLister reads persisted entities for inventory-style CLI output.
type EntityLister interface {
	ListEntities(ctx context.Context, opts EntityListOptions) ([]model.CodeEntity, error)
}

// RepoStore manages Repository rows.
type RepoStore interface {
	Upsert(ctx context.Context, r model.Repository) error
	Get(ctx context.Context, id string) (model.Repository, error)
	List(ctx context.Context) ([]model.Repository, error)
	UpdateLastSync(ctx context.Context, id string, last time.Time) error
}

// FileSyncStore manages the files table.
type FileSyncStore interface {
	List(ctx context.Context, repoID string) ([]FileSync, error)
	Delete(ctx context.Context, repoID string, relPaths []string) error
}

// IndexWriter applies a FileBatch atomically.
type IndexWriter interface {
	WriteFileBatch(ctx context.Context, batch FileBatch) error
}

// KeywordSearcher backs the FTS5 query path.
type KeywordSearcher interface {
	SearchEntities(ctx context.Context, repoID, query string, limit int) ([]ScoredEntity, error)
}

// VectorInsert is the payload for storing one chunk's embedding.
type VectorInsert struct {
	ChunkID       string
	VecTable      string
	Provider      string
	Model         string
	Dimension     int
	Vector        []float32
	ContentSHA256 string
}

// VectorQuery is the input for KNN search.
type VectorQuery struct {
	VecTable    string
	QueryVector []float32
	Limit       int
}

// ChunkRef pairs a chunk id with its content and a stable hash of that
// content. Used by the embed pipeline to decide what to send to the
// embedding provider.
type ChunkRef struct {
	ChunkID       string
	EntityID      string
	RepoID        string
	Content       string
	ContentSHA256 string
}

// EmbeddingTarget is what the embed command iterates over.
type EmbeddingTarget struct {
	Provider string
	Model    string
}

// VectorStore is the embed/query-time vector storage interface. All
// implementations must reject dimension mismatches per design.md.
type VectorStore interface {
	VecCheck(ctx context.Context) (string, error)
	EnsureModelTable(ctx context.Context, provider, model string, dimension int) (string, error)
	LookupVecTable(ctx context.Context, provider, model string) (tableName string, dimension int, err error)
	InsertChunkVector(ctx context.Context, in VectorInsert) (hit bool, err error)
	SearchVector(ctx context.Context, repoID string, in VectorQuery) ([]ScoredEntity, error)
	ListChunksWithoutEmbedding(ctx context.Context, repoID, provider, model string, limit int) ([]ChunkRef, error)
}

// EnrichmentOwner identifies the row being summarized. Tier-3 uses
// owner_kind="entity" with owner_id=entities.id.
type EnrichmentOwner struct {
	Kind string
	ID   string
}

// EnrichmentRecord preserves one summary-generation result and provenance.
type EnrichmentRecord struct {
	OwnerKind     string
	OwnerID       string
	Provider      string
	Model         string
	PromptHash    string
	ContentSHA256 string
	Summary       string
	CreatedAt     time.Time
}

// EnrichmentStore persists summary provenance and updates the current entity
// summary atomically with each new enrichment row.
type EnrichmentStore interface {
	GetEnrichment(ctx context.Context, owner EnrichmentOwner, provider, model, promptHash string) (EnrichmentRecord, bool, error)
	InsertEnrichment(ctx context.Context, record EnrichmentRecord) error
	LatestSummary(ctx context.Context, owner EnrichmentOwner) (string, error)
	ListEntitiesForEnrichment(ctx context.Context, repoID string, kinds []model.EntityType, limit int) ([]model.CodeEntity, error)
}

// ResolveSummary reports one resolver run.
type ResolveSummary struct {
	ResolvedEdges       int
	UnresolvedRelations int
}

// GraphDirection controls relation traversal direction.
type GraphDirection string

const (
	GraphOutgoing GraphDirection = "outgoing"
	GraphIncoming GraphDirection = "incoming"
	GraphBoth     GraphDirection = "both"
)

// GraphEdge is a relation row with enough entity context to traverse and render.
type GraphEdge struct {
	SourceID string
	TargetID string
	Type     model.RelationType
	Weight   float64
	Context  string
}

// GraphStore is the persistence surface for graph retrieval and resolution.
type GraphStore interface {
	ListUnresolvedRelations(ctx context.Context, repoID string) ([]model.UnresolvedRelation, error)
	ResolveUnresolvedRelation(ctx context.Context, rel model.UnresolvedRelation, matches []model.CodeEntity, rule string) error
	CountUnresolvedRelations(ctx context.Context, repoID string) (int, error)
	FindRelationCandidates(ctx context.Context, repoID string, rel model.UnresolvedRelation) ([]model.CodeEntity, string, error)
	FindEntities(ctx context.Context, repoID, ref string) ([]model.CodeEntity, error)
	GetEntity(ctx context.Context, id string) (model.CodeEntity, error)
	NeighborEdges(ctx context.Context, entityID string, relationTypes []model.RelationType, direction GraphDirection) ([]GraphEdge, error)
}
