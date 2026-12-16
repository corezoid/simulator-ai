package publicapi

import "context"

// edgeAnchor is an edge drawn between two node placements: what the graph editor shows.
type edgeAnchor struct {
	edge     string
	src, dst int64
}

// layerEdges is a layer's edge placements as one call read them. graph/layer/actors/manage
// anchors every placement it writes, but older rows, rows of the legacy API and hole swaps of such rows
// may lack laIdSource/laIdTarget, and the editor does not draw them: such a row is not a drawn edge.
type layerEdges struct {
	drawn map[edgeAnchor]bool
	// loose: per edge, the placements that lack an anchor; they are removed when the edge is drawn.
	loose map[string][]int64
}

// placementDelete removes one edge placement by its laId.
type placementDelete struct {
	Action string `json:"action"`
	Data   struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		LaID int64  `json:"laId"`
	} `json:"data"`
}

// drawnEdges reads the layer's edge placements; a layer that was empty has none.
func (r *buildRun) drawnEdges(ctx context.Context) (*layerEdges, error) {
	out := &layerEdges{drawn: map[edgeAnchor]bool{}, loose: map[string][]int64{}}
	if r.b.fresh {
		return out, nil
	}
	rows, err := allLayerPages[layerEdgeWire](ctx, r.b.c, "graph/layer/edges/list", "edge", layerPageRequest{AccID: r.b.c.workspace(), ActorID: r.b.LayerID})
	for _, e := range rows {
		if e.LaIDSource != nil && e.LaIDTarget != nil && *e.LaIDSource > 0 && *e.LaIDTarget > 0 {
			out.drawn[edgeAnchor{e.ID, *e.LaIDSource, *e.LaIDTarget}] = true
		} else if e.LaID > 0 {
			out.loose[e.ID] = append(out.loose[e.ID], e.LaID)
		}
	}
	return out, err
}

// empty says the layer holds no edge placement, so nothing can be there twice.
func (l *layerEdges) empty() bool { return len(l.drawn) == 0 && len(l.loose) == 0 }

// draw answers whether the edge is already drawn between these two node placements (from now on it
// is) and hands over, once per edge, its unanchored placements for removal: drawn or not, a repeat
// heals the layer that counts a placement the editor does not show.
func (l *layerEdges) draw(edge string, src, dst int64) (already bool, stale []placementDelete) {
	for _, laID := range l.loose[edge] {
		gone := placementDelete{Action: "delete"}
		gone.Data.ID, gone.Data.Type, gone.Data.LaID = edge, "edge", laID
		stale = append(stale, gone)
	}
	delete(l.loose, edge)
	key := edgeAnchor{edge, src, dst}
	already, l.drawn[key] = l.drawn[key], true
	return already, stale
}

// drawRequest is one graph/layer/actors/manage call that draws the edges and, in the same
// transaction (sim-api applies deletes first), removes the unanchored placements of those edges. The
// removals give way when the call is full: an unanchored placement left behind is not drawn anyway.
func drawRequest(c *Client, layerID string, creates []GraphPlacementItem, stale []placementDelete) layerManageAnyRequest {
	out := layerManageAnyRequest{AccID: c.workspace(), ActorID: layerID, Items: make([]any, 0, len(creates)+len(stale))}
	for _, item := range creates {
		out.Items = append(out.Items, item)
	}
	for _, gone := range stale {
		if len(out.Items) >= maxLayerItems {
			break
		}
		out.Items = append(out.Items, gone)
	}
	return out
}
