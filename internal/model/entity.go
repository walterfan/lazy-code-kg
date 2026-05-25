package model

import "time"

// EntityType represents the type of a code entity
type EntityType string

const (
	EntityTypePackage   EntityType = "package"
	EntityTypeFile      EntityType = "file"
	EntityTypeFunction  EntityType = "function"
	EntityTypeStruct    EntityType = "struct"
	EntityTypeInterface EntityType = "interface"
	EntityTypeClass     EntityType = "class"
	EntityTypeVariable  EntityType = "variable"
	EntityTypeConstant  EntityType = "constant"
)

// RelationType represents the type of relationship between entities
type RelationType string

const (
	RelationCalls      RelationType = "CALLS"
	RelationImplements RelationType = "IMPLEMENTS"
	RelationExtends    RelationType = "EXTENDS"
	RelationImports    RelationType = "IMPORTS"
	RelationContains   RelationType = "CONTAINS"
	RelationEmbeds     RelationType = "EMBEDS"
	RelationDependsOn  RelationType = "DEPENDS_ON"
	RelationReturns    RelationType = "RETURNS"
	RelationAccepts    RelationType = "ACCEPTS"
)

// CodeEntity represents a code element (function, struct, interface, etc.)
type CodeEntity struct {
	ID        string            `json:"id"`
	RepoID    string            `json:"repo_id"`
	Type      EntityType        `json:"type"`
	Name      string            `json:"name"`
	FilePath  string            `json:"file_path"`
	Language  string            `json:"language"`
	StartLine int               `json:"start_line"`
	EndLine   int               `json:"end_line"`
	Signature string            `json:"signature"`
	DocString string            `json:"doc_string"`
	Body      string            `json:"body"`
	Summary   string            `json:"summary"`
	Embedding []float64         `json:"embedding,omitempty"`
	Metadata  map[string]string `json:"metadata"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// CodeRelation represents a relationship between two code entities
type CodeRelation struct {
	SourceID string       `json:"source_id"`
	TargetID string       `json:"target_id"`
	Type     RelationType `json:"type"`
	Weight   float64      `json:"weight"`
	Context  string       `json:"context"`
}

// UnresolvedRelation is a staged cross-file relation whose target is still
// textual. A later resolver pass binds it to one or more CodeRelation rows
// once all entities in the repository have been indexed.
type UnresolvedRelation struct {
	SourceID        string       `json:"source_id"`
	TargetName      string       `json:"target_name"`
	TargetQualified string       `json:"target_qualified"`
	Type            RelationType `json:"type"`
	Context         string       `json:"context"`
	CreatedAt       time.Time    `json:"created_at"`
}

// CodeChunk represents a fine-grained code segment for retrieval
type CodeChunk struct {
	ID         string            `json:"id"`
	EntityID   string            `json:"entity_id"`
	ChunkIndex int               `json:"chunk_index"`
	Content    string            `json:"content"`
	Embedding  []float64         `json:"embedding,omitempty"`
	Metadata   map[string]string `json:"metadata"`
	CreatedAt  time.Time         `json:"created_at"`
}

// Repository represents a code repository configuration
type Repository struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	URL        string            `json:"url"`
	Branch     string            `json:"branch"`
	LastCommit string            `json:"last_commit"`
	LastSync   time.Time         `json:"last_sync"`
	Config     map[string]string `json:"config"`
}

// ParseResult holds the result of parsing a directory or file
type ParseResult struct {
	Entities  []CodeEntity   `json:"entities"`
	Relations []CodeRelation `json:"relations"`
	Files     int            `json:"files"`
	Errors    []string       `json:"errors"`
}

// SearchOptions configures hybrid search behavior
type SearchOptions struct {
	TopK               int     `json:"top_k"`
	MaxHops            int     `json:"max_hops"`
	RelevanceThreshold float64 `json:"relevance_threshold"`
	EnableVector       bool    `json:"enable_vector"`
	EnableGraph        bool    `json:"enable_graph"`
	EnableFullText     bool    `json:"enable_fulltext"`
}

// RetrievalResult holds the combined search results
type RetrievalResult struct {
	Entities    []CodeEntity `json:"entities"`
	SubGraph    *SubGraph    `json:"sub_graph"`
	Chunks      []CodeChunk  `json:"chunks"`
	Score       float64      `json:"score"`
	Explanation string       `json:"explanation"`
}

// SubGraph represents a subgraph extracted from the knowledge graph
type SubGraph struct {
	Nodes []CodeEntity   `json:"nodes"`
	Edges []CodeRelation `json:"edges"`
}

// ScoredEntity pairs an entity with a relevance score
type ScoredEntity struct {
	Entity CodeEntity `json:"entity"`
	Score  float64    `json:"score"`
	Source string     `json:"source"` // "vector", "graph", "fulltext"
}

// QueryIntent represents the parsed intent from a natural language query
type QueryIntent struct {
	OriginalQuery string   `json:"original_query"`
	Entities      []string `json:"entities"`
	Relations     []string `json:"relations"`
	Keywords      []string `json:"keywords"`
	IntentType    string   `json:"intent_type"` // "search", "explain", "impact", "trace"
}
