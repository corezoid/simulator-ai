package publicapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/corezoid/simulator-ai/contracts"
)

// The layer timeline read (sim-api CE-16488, public graph/layer/timeline/get): the actor and edge
// placements that left a layer, each as an interval. sim-api answers in columns, oldest removal
// first, up to 20000 of each kind; the tool turns them into rows, newest removal first, bounded by
// the agent's limit, and leaves out what only the Graph Editor replays with: the last positions (xs,
// ys) and the actors' current colors.

const defaultTimelineRows = 100

// LayerTimelineInput is the layer_timeline_get tool input: from/to keep the intervals overlapping
// [from, to) in unix seconds; limit bounds the rows of each kind.
type LayerTimelineInput struct {
	LayerID string `json:"layerId"`
	From    *int64 `json:"from,omitempty"`
	To      *int64 `json:"to,omitempty"`
	Limit   int    `json:"limit,omitempty"`
}

type layerTimelineRequest struct {
	AccID   string `json:"accId"`
	ActorID string `json:"actorId"`
	From    *int64 `json:"from,omitempty"`
	To      *int64 `json:"to,omitempty"`
}

type layerTimelineEdgesWire struct {
	EdgeIDs   []string `json:"edgeIds"`
	SourceIDs []string `json:"sourceIds"`
	TargetIDs []string `json:"targetIds"`
	LaIDs     []*int64 `json:"laIds"`
	AddedAt   []*int64 `json:"addedAt"`
	RemovedAt []int64  `json:"removedAt"`
}

type layerTimelineWire struct {
	ActorIDs  []string               `json:"actorIds"`
	Titles    []string               `json:"titles"`
	FormIDs   []int64                `json:"formIds"`
	LaIDs     []*int64               `json:"laIds"`
	AddedAt   []*int64               `json:"addedAt"`
	RemovedAt []int64                `json:"removedAt"`
	Edges     layerTimelineEdgesWire `json:"edges"`
	Truncated bool                   `json:"truncated"`
}

// LayerTimelineActor is one interval an actor spent on the layer. AddedAt is absent when the
// placement predates the journal, Title is empty when not recorded or withheld from the caller.
type LayerTimelineActor struct {
	ActorID   string `json:"actorId"`
	Title     string `json:"title,omitempty"`
	FormID    int64  `json:"formId,omitempty"`
	LaID      *int64 `json:"laId,omitempty"`
	AddedAt   *int64 `json:"addedAt,omitempty"`
	RemovedAt int64  `json:"removedAt"`
}

// LayerTimelineEdge is one interval an edge spent on the layer, with the ends the journal recorded.
type LayerTimelineEdge struct {
	EdgeID    string `json:"edgeId"`
	SourceID  string `json:"sourceId"`
	TargetID  string `json:"targetId"`
	LaID      *int64 `json:"laId,omitempty"`
	AddedAt   *int64 `json:"addedAt,omitempty"`
	RemovedAt int64  `json:"removedAt"`
}

// LayerTimeline is the layer_timeline_get answer. ActorCount and EdgeCount are the intervals sim-api
// returned; Actors and Edges are the newest limit of them. Truncated says rows were left out: past
// the limit, or past sim-api's own 20000 cap (an unreplayed journal included).
type LayerTimeline struct {
	LayerID    string               `json:"layerId"`
	ActorCount int                  `json:"actorCount"`
	EdgeCount  int                  `json:"edgeCount"`
	Actors     []LayerTimelineActor `json:"actors"`
	Edges      []LayerTimelineEdge  `json:"edges"`
	Truncated  bool                 `json:"truncated"`
}

// GetLayerTimeline lists the actors and edges that left the layer, the most recently removed first.
func (c *Client) GetLayerTimeline(ctx context.Context, in LayerTimelineInput) (LayerTimeline, error) {
	if !c.LayerFilterReadsEnabled() {
		return LayerTimeline{}, errors.New("layer analysis is not available in this profile")
	}
	if !validID(in.LayerID) {
		return LayerTimeline{}, errors.New("layerId required: the current layer of the request's context")
	}
	if in.From != nil && in.To != nil && *in.From >= *in.To {
		return LayerTimeline{}, errors.New("from must be before to")
	}
	limit := in.Limit
	if limit <= 0 {
		limit = defaultTimelineRows
	}
	limit = min(limit, contracts.MaxTimelineRows)
	w, err := call[layerTimelineRequest, layerTimelineWire](ctx, c, "graph/layer/timeline/get",
		layerTimelineRequest{AccID: c.workspace(), ActorID: in.LayerID, From: in.From, To: in.To})
	if err != nil {
		return LayerTimeline{}, fmt.Errorf("graph/layer/timeline/get: %w", err)
	}
	n, e := len(w.RemovedAt), len(w.Edges.RemovedAt)
	if !sameLen(n, len(w.ActorIDs), len(w.Titles), len(w.FormIDs), len(w.LaIDs), len(w.AddedAt)) ||
		!sameLen(e, len(w.Edges.EdgeIDs), len(w.Edges.SourceIDs), len(w.Edges.TargetIDs), len(w.Edges.LaIDs), len(w.Edges.AddedAt)) {
		return LayerTimeline{}, errors.New("graph/layer/timeline/get: answer columns differ in length")
	}
	out := LayerTimeline{LayerID: in.LayerID, ActorCount: n, EdgeCount: e, Truncated: w.Truncated || n > limit || e > limit,
		Actors: make([]LayerTimelineActor, 0, min(n, limit)), Edges: make([]LayerTimelineEdge, 0, min(e, limit))}
	for i := n - 1; i >= 0 && len(out.Actors) < limit; i-- {
		out.Actors = append(out.Actors, LayerTimelineActor{ActorID: w.ActorIDs[i], Title: w.Titles[i], FormID: w.FormIDs[i],
			LaID: w.LaIDs[i], AddedAt: w.AddedAt[i], RemovedAt: w.RemovedAt[i]})
	}
	for i := e - 1; i >= 0 && len(out.Edges) < limit; i-- {
		out.Edges = append(out.Edges, LayerTimelineEdge{EdgeID: w.Edges.EdgeIDs[i], SourceID: w.Edges.SourceIDs[i],
			TargetID: w.Edges.TargetIDs[i], LaID: w.Edges.LaIDs[i], AddedAt: w.Edges.AddedAt[i], RemovedAt: w.Edges.RemovedAt[i]})
	}
	return out, nil
}

func sameLen(n int, others ...int) bool {
	for _, o := range others {
		if o != n {
			return false
		}
	}
	return true
}
