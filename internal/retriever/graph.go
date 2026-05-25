package retriever

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

// GraphOptions configures bounded graph expansion.
type GraphOptions struct {
	MaxHops       int
	RelationTypes []model.RelationType
	Direction     store.GraphDirection
}

// GraphResult contains both ranked graph-derived entities and the traversed
// subgraph for rendering.
type GraphResult struct {
	Results  []store.ScoredEntity
	SubGraph model.SubGraph
}

// GraphRetriever expands seed entities through relation edges.
type GraphRetriever struct {
	Store store.GraphStore
}

// Expand performs BFS from seeds up to MaxHops. Seeds are included in the
// subgraph and result set with distance 0.
func (r *GraphRetriever) Expand(ctx context.Context, seeds []model.CodeEntity, opts GraphOptions) (GraphResult, error) {
	var out GraphResult
	if r.Store == nil {
		return out, fmt.Errorf("graph retriever: nil store")
	}
	if opts.MaxHops <= 0 {
		opts.MaxHops = 2
	}
	if opts.Direction == "" {
		opts.Direction = store.GraphBoth
	}

	type queued struct {
		id       string
		distance int
		seedID   string
		path     []string
	}
	nodes := map[string]model.CodeEntity{}
	distance := map[string]int{}
	explain := map[string]string{}
	visitOrder := map[string]int{}
	edgeSeen := map[string]bool{}
	queue := make([]queued, 0, len(seeds))
	for _, seed := range seeds {
		if seed.ID == "" {
			continue
		}
		nodes[seed.ID] = seed
		distance[seed.ID] = 0
		visitOrder[seed.ID] = len(visitOrder)
		explain[seed.ID] = fmt.Sprintf("seed=%s distance=0", displayEntity(seed))
		queue = append(queue, queued{id: seed.ID, seedID: seed.ID})
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.distance >= opts.MaxHops {
			continue
		}
		edges, err := r.Store.NeighborEdges(ctx, cur.id, opts.RelationTypes, opts.Direction)
		if err != nil {
			return out, err
		}
		for _, edge := range edges {
			neighborID := edge.TargetID
			if edge.TargetID == cur.id {
				neighborID = edge.SourceID
			}
			if neighborID == "" || neighborID == cur.id {
				continue
			}
			edgeKey := edge.SourceID + "\x00" + edge.TargetID + "\x00" + string(edge.Type)
			if !edgeSeen[edgeKey] {
				edgeSeen[edgeKey] = true
				out.SubGraph.Edges = append(out.SubGraph.Edges, model.CodeRelation{
					SourceID: edge.SourceID,
					TargetID: edge.TargetID,
					Type:     edge.Type,
					Weight:   edge.Weight,
					Context:  edge.Context,
				})
			}
			nextDistance := cur.distance + 1
			if old, seen := distance[neighborID]; seen && old <= nextDistance {
				continue
			}
			entity, err := r.Store.GetEntity(ctx, neighborID)
			if err != nil {
				return out, err
			}
			nodes[neighborID] = entity
			distance[neighborID] = nextDistance
			visitOrder[neighborID] = len(visitOrder)
			path := append(append([]string{}, cur.path...), string(edge.Type))
			explain[neighborID] = fmt.Sprintf("seed=%s distance=%d path=%s", cur.seedID, nextDistance, strings.Join(path, "->"))
			queue = append(queue, queued{id: neighborID, distance: nextDistance, seedID: cur.seedID, path: path})
		}
	}

	for _, node := range nodes {
		out.SubGraph.Nodes = append(out.SubGraph.Nodes, node)
		d := distance[node.ID]
		node.Metadata = cloneMetadata(node.Metadata)
		if node.Metadata == nil {
			node.Metadata = map[string]string{}
		}
		node.Metadata["graph_explain"] = explain[node.ID]
		out.Results = append(out.Results, store.ScoredEntity{
			Entity: node,
			Score:  1.0 / float64(1+d),
			Source: "graph",
		})
	}
	sortGraphScoredEntities(out.Results, visitOrder)
	sortSubGraph(&out.SubGraph)
	return out, nil
}

func displayEntity(e model.CodeEntity) string {
	if q := e.Metadata["qualified_name"]; q != "" {
		return q
	}
	if e.Name != "" {
		return e.Name
	}
	return e.ID
}

func sortScoredEntities(xs []store.ScoredEntity) {
	sort.Slice(xs, func(i, j int) bool {
		if xs[i].Score == xs[j].Score {
			return xs[i].Entity.ID < xs[j].Entity.ID
		}
		return xs[i].Score > xs[j].Score
	})
}

func sortGraphScoredEntities(xs []store.ScoredEntity, order map[string]int) {
	sort.Slice(xs, func(i, j int) bool {
		if xs[i].Score == xs[j].Score {
			oi, okI := order[xs[i].Entity.ID]
			oj, okJ := order[xs[j].Entity.ID]
			if okI && okJ && oi != oj {
				return oi < oj
			}
			return xs[i].Entity.ID < xs[j].Entity.ID
		}
		return xs[i].Score > xs[j].Score
	})
}

func sortSubGraph(g *model.SubGraph) {
	sort.Slice(g.Nodes, func(i, j int) bool { return g.Nodes[i].ID < g.Nodes[j].ID })
	sort.Slice(g.Edges, func(i, j int) bool {
		a := g.Edges[i].SourceID + "\x00" + g.Edges[i].TargetID + "\x00" + string(g.Edges[i].Type)
		b := g.Edges[j].SourceID + "\x00" + g.Edges[j].TargetID + "\x00" + string(g.Edges[j].Type)
		return a < b
	})
}
