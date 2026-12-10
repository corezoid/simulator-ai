package publicapi

import "context"

// edgeAnchor is an edge drawn between two node placements: what the graph editor shows.
type edgeAnchor struct {
	edge     string
	src, dst int64
}

// layerEdges is a layer's edge placements as one call read them. sim-api also stores a placement
// without laIdSource/laIdTarget, which the editor does not draw: such a row is not a drawn edge.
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

// draw answers whether the edge is already drawn between these two node placements; if not it is
// counted drawn from now on and the edge's unanchored placements are handed over for removal.
func (l *layerEdges) draw(edge string, src, dst int64) (already bool, stale []int64) {
	key := edgeAnchor{edge, src, dst}
	if l.drawn[key] {
		return true, nil
	}
	l.drawn[key] = true
	stale = l.loose[edge]
	delete(l.loose, edge)
	return false, stale
}

// drawRequest is one graph/layer/actors/manage call that draws the edges and, in the same
// transaction (sim-api applies deletes first), removes the unanchored placements they replace. The
// removals give way when the call is full: an unanchored placement left behind is not drawn anyway.
func drawRequest(c *Client, layerID string, creates []GraphPlacementItem, stale map[string][]int64) layerManageAnyRequest {
	out := layerManageAnyRequest{AccID: c.workspace(), ActorID: layerID, Items: make([]any, 0, len(creates))}
	for _, item := range creates {
		out.Items = append(out.Items, item)
	}
	for _, item := range creates {
		for _, laID := range stale[item.Data.ID] {
			if len(out.Items) >= maxLayerItems {
				return out
			}
			gone := placementDelete{Action: "delete"}
			gone.Data.ID, gone.Data.Type, gone.Data.LaID = item.Data.ID, "edge", laID
			out.Items = append(out.Items, gone)
		}
		delete(stale, item.Data.ID)
	}
	return out
}
