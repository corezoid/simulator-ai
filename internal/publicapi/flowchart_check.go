package publicapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/corezoid/simulator-ai/internal/flowcheck"
)

// flowchart_check reads a whole layer and hands it to the rules of internal/flowcheck. It writes
// nothing and calls no model: the same layer gives the same answer.

const (
	maxCheckActors      = 50
	maxCheckSuggestions = 20
	// An approved item is one of a list the tool itself keeps under flowcheck.MaxResultBytes.
	maxCheckApproved = 200
)

// FlowchartCheckInput names the layer, or only the flowcharts of ActorIDs' blocks on it. Suggestions
// join the list of broken rules; Approved asks instead whether these items can all be carried out.
type FlowchartCheckInput struct {
	LayerID     string               `json:"layerId"`
	ActorIDs    []string             `json:"actorIds,omitempty"`
	Suggestions []json.RawMessage    `json:"suggestions,omitempty"`
	Approved    []flowcheck.Approved `json:"approved,omitempty"`
}

// FlowchartCheck is the list and the suggestions that did not make it, or, for Approved, the verdict.
type FlowchartCheck struct {
	KindResult *flowcheck.Result   `json:"kindResult,omitempty"`
	Dropped    []flowcheck.Dropped `json:"dropped,omitempty"`
	*flowcheck.Verdict
}

// CheckFlowchart answers flowchart_check.
func (c *Client) CheckFlowchart(ctx context.Context, in FlowchartCheckInput) (FlowchartCheck, error) {
	var out FlowchartCheck
	if err := consoleOnly(c); err != nil {
		return out, err
	}
	switch {
	case !validID(in.LayerID):
		return out, errors.New("layerId required")
	case len(in.Approved) > 0 && len(in.Suggestions) > 0:
		return out, errors.New("suggestions and approved do not go in one call")
	case len(in.ActorIDs) > maxCheckActors || len(in.Suggestions) > maxCheckSuggestions || len(in.Approved) > maxCheckApproved:
		return out, fmt.Errorf("at most %d actorIds, %d suggestions and %d approved items", maxCheckActors, maxCheckSuggestions, maxCheckApproved)
	}
	layer, err := c.flowchartLayer(ctx, in.LayerID)
	if tooLarge := (layerTooLargeError{}); errors.As(err, &tooLarge) {
		// On a part of the layer the rules would tell of errors that are not there.
		if len(in.Approved) > 0 {
			verdict := flowcheck.UnreadVerdict()
			return FlowchartCheck{Verdict: &verdict}, nil
		}
		unread := flowcheck.Unread()
		return FlowchartCheck{KindResult: &unread}, nil
	}
	if err != nil {
		return out, err
	}
	if len(in.Approved) > 0 {
		if layer, err = layer.Scope(nil); err != nil {
			return out, err
		}
		verdict, err := flowcheck.Verify(layer, in.ActorIDs, in.Approved)
		if err != nil {
			return out, err
		}
		return FlowchartCheck{Verdict: &verdict}, nil
	}
	if layer, err = layer.Scope(in.ActorIDs); err != nil {
		return out, err
	}
	list, dropped := flowcheck.Check(layer, in.Suggestions)
	return FlowchartCheck{KindResult: &list, Dropped: dropped}, nil
}

// flowchartLayer reads every placement of a layer as the rules see it.
func (c *Client) flowchartLayer(ctx context.Context, layerID string) (flowcheck.Layer, error) {
	var layer flowcheck.Layer
	nodes, err := allLayerPages[layerNodeFull](ctx, c, "graph/layer/actors/list", "node",
		layerPageRequest{AccID: c.workspace(), ActorID: layerID, Fields: append([]string{"title"}, roomFields...)})
	if err != nil {
		return layer, err
	}
	edges, err := allLayerPages[layerEdgeWire](ctx, c, "graph/layer/edges/list", "edge", layerPageRequest{AccID: c.workspace(), ActorID: layerID})
	if err != nil {
		return layer, err
	}
	var blockIDs []string
	for _, n := range nodes {
		if n.LaID < 1 || strings.TrimSpace(n.ID) == "" {
			return layer, errors.New("invalid node placement identity")
		}
		b := flowcheck.Block{ID: n.LaID, ActorID: n.ID, BlockID: n.settings().BlockID, Closed: n.AccessDenied}
		switch kind := n.kind(); {
		case n.AccessDenied:
			b.Aside = flowcheck.Unseen
		case kind != "flowchart" && kind != "actor":
			b.Aside = flowcheck.Foreign
		}
		if n.Actor != nil && n.Actor.Title != nil && !n.AccessDenied {
			b.Title = *n.Actor.Title
		}
		// The platform's own blocks need no catalog, nor the person its scope forms.readonly for them.
		if flowcheck.NeedsKind(b.BlockID) && !slices.Contains(blockIDs, b.BlockID) {
			blockIDs = append(blockIDs, b.BlockID)
		}
		layer.Blocks = append(layer.Blocks, b)
	}
	for _, k := range edges {
		if k.LaID < 1 || k.LaIDSource == nil || k.LaIDTarget == nil {
			continue // an edge that joins no two placements
		}
		link := flowcheck.Link{ID: k.LaID, Source: *k.LaIDSource, Target: *k.LaIDTarget}
		// The label on this layer, else the edge's own name.
		if k.LayerSettings != nil && k.LayerSettings.Name != nil {
			link.Label = *k.LayerSettings.Name
		}
		if k.Edge != nil && k.Edge.Name != nil {
			link.Label = cmp.Or(link.Label, *k.Edge.Name)
		}
		layer.Links = append(layer.Links, link)
	}
	kinds, err := c.blockTitles(ctx, blockIDs)
	for i, b := range layer.Blocks {
		layer.Blocks[i].Kind = kinds[b.BlockID]
	}
	return layer, err
}

// blockTitles is the title of each block id in the workspace's catalog; none asked, no call.
func (c *Client) blockTitles(ctx context.Context, blockIDs []string) (map[string]string, error) {
	titles := map[string]string{}
	for ids := range slices.Chunk(blockIDs, 100) {
		page, err := c.ListFlowchartBlocks(ctx, FlowchartBlocksInput{BlockIDs: ids})
		if err != nil {
			return nil, fmt.Errorf("form/flowchart-block/search: %w", err)
		}
		for _, b := range page.List {
			titles[b.BlockID] = b.Title
		}
	}
	return titles, nil
}
