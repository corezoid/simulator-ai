package publicapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
)

// shareSnapshot is one read of a share's root and everything the cascade would reach.
type shareSnapshot struct {
	Kind   string // graph or layer
	Layers []ShareLayer
	// Objects are the root, then the layers, then the placed actors, each once.
	Objects []shareObject
	// Parents are the Graphs actors above a layer root; DeniedAbove counts hierarchy neighbours of
	// a layer root the caller may not view, any of which may be its graph.
	Parents     []shareObject
	DeniedAbove int
	NotCovered  []ShareRef
	Incomplete  []ShareRef
}

type shareForms struct{ Graphs, Layers, Hierarchy int64 }

func (c *Client) shareForms(ctx context.Context) (shareForms, error) {
	var f shareForms
	var err error
	if f.Graphs, err = c.systemFormID(ctx, "Graphs"); err != nil {
		return f, err
	}
	if f.Layers, err = c.systemFormID(ctx, "Layers"); err != nil {
		return f, err
	}
	t, err := call[edgeTypeRequest, edgeTypeWire](ctx, c, "edge_type/get", edgeTypeRequest{AccID: c.workspace(), Name: "hierarchy"})
	if err == nil && (t.ID < 1 || f.Graphs == f.Layers) {
		err = errors.New("the Graphs and Layers templates or the hierarchy edge type could not be told apart")
	}
	f.Hierarchy = t.ID
	return f, err
}

func (c *Client) shareRead(actorID string) shareReadRequest {
	return shareReadRequest{AccID: c.workspace(), ActorID: actorID, Fields: shareFields, With: shareWith}
}

// shareNeighbours reads the actors a hierarchy edge links to the root, either way, as the cascade
// finds a graph's layers. graph/get pages the edges and returns a neighbour the caller may not
// view as a stub, so a layer cannot go missing silently.
func (c *Client) shareNeighbours(ctx context.Context, rootID string, hierarchy int64) ([]shareActorWire, error) {
	q := c.shareRead(rootID)
	q.EdgeTypeIDs, q.Limit = []int64{hierarchy}, shareEdgePage
	seen := map[string]bool{rootID: true}
	var out []shareActorWire
	for ; q.Offset < maxShareEdges; q.Offset += shareEdgePage {
		page, err := call[shareReadRequest, shareGraphWire](ctx, c, "graph/get", q)
		if err != nil {
			return nil, err
		}
		for _, n := range page.Nodes {
			if n.ID != "" && !seen[n.ID] {
				seen[n.ID] = true
				out = append(out, n)
			}
		}
		if len(page.Edges) < shareEdgePage {
			return out, nil
		}
	}
	return nil, fmt.Errorf("the root has more than %d hierarchy links: too many to plan in one call", maxShareEdges)
}

var errShareTooLarge = fmt.Errorf("more than %d objects: too many to forecast in one call; share it layer by layer (rootId a layer), or have a person share it in the Simulator UI", maxShareObjects)

// shareSkeleton reads the layer's placement rows, the ones the cascade walks: graph/layer/skeleton/get
// of a whole layer returns every layer_to_actors row unpaged, also of an actor deleted since, and
// refuses a layer over the server's ceiling. It returns the placed actor ids, each once, and how
// many rows there are.
func (c *Client) shareSkeleton(ctx context.Context, layerID string) ([]string, int, error) {
	sk, err := call[map[string]any, struct {
		Nodes []struct {
			ID string `json:"id"`
		} `json:"nodes"`
	}](ctx, c, "graph/layer/skeleton/get", map[string]any{"accId": c.workspace(), "actorId": layerID})
	if err != nil {
		return nil, 0, err
	}
	seen, ids := map[string]bool{}, []string{}
	for _, n := range sk.Nodes {
		if n.ID != "" && !seen[n.ID] {
			seen[n.ID] = true
			ids = append(ids, n.ID)
		}
	}
	return ids, len(sk.Nodes), nil
}

// sharePlacements reads every placed actor of a layer, each once. graph/layer/actors/list cuts its
// page on placement rows and only then drops the rows of deleted actors, so a short or empty page
// proves nothing: the pages are read until every actor of the skeleton came back, at most up to
// its row count plus one page for rows placed meanwhile. A row the pages did not return (a deleted actor, or one placed or removed
// during the read) stays in the result unread, which the forecast counts as somebody else's
// change. budget is the rows the whole plan may still read.
func (c *Client) sharePlacements(ctx context.Context, layerID string, budget *shareBudget) ([]shareObject, error) {
	ids, rows, err := c.shareSkeleton(ctx, layerID)
	if err != nil {
		return nil, err
	}
	if !budget.take(rows) {
		return nil, errShareTooLarge
	}
	q := c.shareRead(layerID)
	q.Limit = sharePage
	read := map[string]shareObject{}
	var extra []string
	missing := len(ids)
	for ; missing > 0 && q.Offset < rows+sharePage; q.Offset += sharePage {
		page, err := call[shareReadRequest, listWire[sharePlacementWire]](ctx, c, "graph/layer/actors/list", q)
		if err != nil {
			return nil, err
		}
		for _, p := range page.List {
			if _, done := read[p.ID]; p.ID == "" || done {
				continue
			}
			a := shareActorWire{ID: p.ID, AccessDenied: true}
			if p.Actor != nil && !p.AccessDenied && p.Actor.ID == p.ID {
				a = *p.Actor
			}
			read[p.ID] = shareObjectOf(a, "node", layerID)
			if slices.Contains(ids, p.ID) {
				missing--
			} else {
				extra = append(extra, p.ID)
			}
		}
	}
	out := make([]shareObject, 0, len(ids)+len(extra))
	for _, id := range append(ids, extra...) {
		o, ok := read[id]
		if !ok {
			o = shareObject{ShareRef: ShareRef{ID: id, Kind: "node", LayerID: layerID}, Denied: true, Unread: true}
		}
		out = append(out, o)
	}
	return out, nil
}

// shareBudget bounds the placements one plan reads, across the layers read at once.
type shareBudget struct {
	mu   sync.Mutex
	left int
}

func (b *shareBudget) take(n int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.left -= n
	return b.left >= 0
}

// collectShare reads the root, its layers and their placed actors. A layer whose placements cannot
// be read is listed as incomplete; any other failed read fails the plan.
func (c *Client) collectShare(ctx context.Context, rootID string) (*shareSnapshot, error) {
	forms, err := c.shareForms(ctx)
	if err != nil {
		return nil, err
	}
	rootWire, err := call[shareReadRequest, shareActorWire](ctx, c, "actor/get", c.shareRead(rootID))
	if err != nil {
		return nil, err
	}
	if rootWire.ID != rootID {
		return nil, errors.New("actor result identity mismatch")
	}
	snap := &shareSnapshot{}
	switch rootWire.FormID {
	case forms.Graphs:
		snap.Kind = "graph"
	case forms.Layers:
		snap.Kind = "layer"
	default:
		return nil, errors.New("rootId is neither a Graphs actor nor a layer: nothing cascades from it; share a plain actor with access_rules_save")
	}
	root := shareObjectOf(rootWire, snap.Kind, "")
	neighbours, err := c.shareNeighbours(ctx, rootID, forms.Hierarchy)
	if err != nil {
		return nil, err
	}
	layers := []shareObject{root}
	if snap.Kind == "graph" {
		layers = nil
		for _, n := range neighbours {
			switch {
			case n.AccessDenied:
				snap.NotCovered = append(snap.NotCovered, ShareRef{ID: n.ID, Kind: "node", Reason: "linked to the graph and not readable by you: if it is a layer, it and the actors on it are not shared"})
				snap.Objects = append(snap.Objects, shareObjectOf(n, "node", ""))
			case n.FormID == forms.Layers:
				layers = append(layers, shareObjectOf(n, "layer", ""))
			}
		}
		snap.Objects = append(append([]shareObject{root}, layers...), snap.Objects...)
	} else {
		snap.Objects = []shareObject{root}
		for _, n := range neighbours {
			switch {
			case n.AccessDenied:
				snap.DeniedAbove++
			case n.FormID == forms.Graphs:
				snap.Parents = append(snap.Parents, shareObjectOf(n, "parentGraph", ""))
			}
		}
	}
	if len(layers) > maxShareLayers {
		return nil, fmt.Errorf("the graph has more than %d layers: too many to forecast in one call; share it layer by layer (rootId a layer)", maxShareLayers)
	}
	placed, err := c.shareLayers(ctx, layers, snap)
	if err != nil {
		return nil, err
	}
	listed := map[string]bool{}
	for _, o := range snap.Objects {
		listed[o.ID] = true
	}
	for i, layer := range layers {
		for _, o := range placed[i] {
			switch {
			case o.Unread:
				snap.NotCovered = append(snap.NotCovered, ShareRef{ID: o.ID, Kind: "node", LayerID: layer.ID, Reason: "placed on the layer and not returned by its read (a deleted actor, or the layer changed during the read): not established whether it is shared"})
			case o.Denied:
				snap.NotCovered = append(snap.NotCovered, ShareRef{ID: o.ID, Kind: "node", LayerID: layer.ID, Reason: "you may not view it: the cascade passes over an actor the sharer holds no access rule on"})
			case o.FormID == forms.Layers || o.FormID == forms.Graphs:
				snap.NotCovered = append(snap.NotCovered, ShareRef{ID: o.ID, Title: o.Title, Kind: "node", LayerID: layer.ID, Reason: "a layer or graph placed as a node: the actor itself is shared, what is inside it is not; plan it as a root of its own"})
			}
			if !listed[o.ID] {
				listed[o.ID] = true
				snap.Objects = append(snap.Objects, o)
			}
		}
	}
	if len(snap.Objects) > maxShareObjects {
		return nil, errShareTooLarge
	}
	return snap, nil
}

// shareLayers reads the layers' placements, shareWorkers layers at a time, and fills snap.Layers
// and snap.Incomplete in the layers' order.
func (c *Client) shareLayers(ctx context.Context, layers []shareObject, snap *shareSnapshot) ([][]shareObject, error) {
	placed, errs := make([][]shareObject, len(layers)), make([]error, len(layers))
	budget := &shareBudget{left: maxShareObjects}
	slots := make(chan struct{}, shareWorkers)
	var wg sync.WaitGroup
	for i := range layers {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			placed[i], errs[i] = c.sharePlacements(ctx, layers[i].ID, budget)
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for i, layer := range layers {
		if errors.Is(errs[i], errShareTooLarge) {
			return nil, errShareTooLarge
		}
		if errs[i] != nil {
			snap.Incomplete = append(snap.Incomplete, ShareRef{ID: layer.ID, Title: layer.Title, Kind: "layer", Reason: "its placed actors could not be read: " + errs[i].Error()})
			continue
		}
		snap.Layers = append(snap.Layers, ShareLayer{ID: layer.ID, Title: layer.Title, Nodes: len(placed[i])})
	}
	return placed, nil
}
