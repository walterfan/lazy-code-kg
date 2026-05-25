package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
	"github.com/walterfan/lazy-rabbit-coder/internal/retriever"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
)

type hybridQueryOptions struct {
	Query          string
	Limit          int
	RepoID         string
	UseFulltext    bool
	UseVector      bool
	ExplicitVector bool
	GraphHops      int
	RelationFilter string
	Direction      string
	Provider       string
	Model          string
}

type hybridQueryResult struct {
	Hits        []store.ScoredEntity
	KeywordHits []store.ScoredEntity
	VectorHits  []store.ScoredEntity
	GraphHits   []store.ScoredEntity
	Warnings    []string
}

func runHybridQuery(ctx context.Context, db *sqlite.DB, cfg *config.Config, opts hybridQueryOptions) (hybridQueryResult, error) {
	var result hybridQueryResult
	if !opts.UseFulltext && !opts.UseVector {
		return result, fmt.Errorf("query needs at least one source: drop --no-fulltext or pass --vector")
	}

	if opts.UseFulltext {
		r := &retriever.FTSRetriever{Store: db}
		hits, err := r.Search(ctx, opts.RepoID, opts.Query, opts.Limit)
		if err != nil {
			return result, err
		}
		result.KeywordHits = hits
	}

	if opts.UseVector {
		prov, err := newEmbeddingProvider(cfg, opts.Provider, opts.Model)
		if err != nil && opts.ExplicitVector && !opts.UseFulltext {
			return result, err
		}
		if err != nil {
			result.Warnings = append(result.Warnings, "vector skipped: "+err.Error())
		} else {
			r := &retriever.VectorRetriever{Index: db, Provider: prov}
			hits, err := r.Search(ctx, opts.RepoID, opts.Query, opts.Limit)
			if err != nil && opts.ExplicitVector && !opts.UseFulltext {
				return result, err
			}
			if err != nil {
				result.Warnings = append(result.Warnings, "vector skipped: "+err.Error())
			} else {
				result.VectorHits = hits
			}
		}
	}

	if !opts.UseFulltext && len(result.VectorHits) == 0 {
		if len(result.Warnings) > 0 {
			return result, fmt.Errorf("query needs at least one source available; %s", strings.Join(result.Warnings, "; "))
		}
		return result, fmt.Errorf("query needs at least one source: drop --no-fulltext or enable vector retrieval")
	}

	if opts.GraphHops > 0 {
		relTypes, err := parseRelationTypes(opts.RelationFilter)
		if err != nil {
			return result, err
		}
		dir, err := parseGraphDirection(opts.Direction)
		if err != nil {
			return result, err
		}
		seeds := seedEntities(opts.Limit, result.KeywordHits, result.VectorHits)
		if len(seeds) > 0 {
			graphRes, err := (&retriever.GraphRetriever{Store: db}).Expand(ctx, seeds, retriever.GraphOptions{
				MaxHops:       opts.GraphHops,
				RelationTypes: relTypes,
				Direction:     dir,
			})
			if err != nil {
				result.Warnings = append(result.Warnings, "graph skipped: "+err.Error())
			} else {
				result.GraphHits = graphRes.Results
			}
		}
	}

	sourceLists := make([][]store.ScoredEntity, 0, 3)
	if len(result.KeywordHits) > 0 {
		sourceLists = append(sourceLists, result.KeywordHits)
	}
	if len(result.VectorHits) > 0 {
		sourceLists = append(sourceLists, result.VectorHits)
	}
	if len(result.GraphHits) > 0 {
		sourceLists = append(sourceLists, result.GraphHits)
	}
	result.Hits = retriever.MergeRRF(opts.Limit, sourceLists...)
	if len(sourceLists) == 1 {
		result.Hits = sourceLists[0]
	}
	return result, nil
}
