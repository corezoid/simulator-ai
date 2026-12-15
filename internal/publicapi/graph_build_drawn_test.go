package publicapi

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/corezoid/simulator-ai/internal/simfake"
)

// anchoredOnce fails unless the layer holds exactly one placement of one edge, between the two
// node placements of the layer: what the graph editor draws.
func anchoredOnce(t *testing.T, f *simfake.Server, layer string) simfake.Placement {
	t.Helper()
	_, nodes, edges := f.Snapshot(layer)
	if len(nodes) != 2 || len(edges) != 1 {
		t.Fatalf("layer has %d nodes and %d edge placements, want 2 and 1: %+v", len(nodes), len(edges), edges)
	}
	if e := edges[0]; e.Src != nodes[0].LaID || e.Dst != nodes[1].LaID {
		t.Fatalf("edge placement %+v is not anchored to the node placements %d -> %d", e, nodes[0].LaID, nodes[1].LaID)
	}
	return edges[0]
}

// An edge counts as drawn only between its two node placements: on a clean layer it is placed with
// both anchors, a repeat places nothing more, and a placement that lacks an anchor — sim-api stores
// and counts it, the editor does not draw it — is replaced by an anchored one in the same call.
func TestGraphBuildDrawsEdgesBetweenPlacements(t *testing.T) {
	ctx := context.Background()
	target := GraphBuildTarget{LayerID: "L", OperationID: "op-1"}
	nodes := gridNodes("n", 2, GraphPoint{})
	in := GraphBuildInput{Nodes: nodes, Edges: []BuildEdge{{From: "n0", To: "n1"}}}
	for name, anchors := range map[string]map[string]any{
		"clean layer":         nil,
		"no anchors":          {},
		"source anchor alone": {"laIdSource": "src"},
		"target anchor alone": {"laIdTarget": "dst"},
	} {
		t.Run(name, func(t *testing.T) {
			c, f := fakeClient(t)
			if anchors != nil { // the nodes are there, and the edge is on the layer without an anchor
				if out := build(t, c, target, GraphBuildInput{Nodes: nodes}); !out.Done {
					t.Fatalf("%+v", out)
				}
				_, placed, _ := f.Snapshot("L")
				edge, err := call[map[string]any, buildCreated](ctx, c, "edge/create", map[string]any{"accId": "ws", "source": placed[0].Actor, "target": placed[1].Actor, "edgeTypeId": 3})
				if err != nil {
					t.Fatal(err)
				}
				data := map[string]any{"id": edge.ID, "type": "edge"}
				for key, end := range anchors {
					data[key] = map[string]int64{"src": placed[0].LaID, "dst": placed[1].LaID}[end.(string)]
				}
				if _, err = call[map[string]any, json.RawMessage](ctx, c, "graph/layer/actors/manage", map[string]any{"accId": "ws", "actorId": "L",
					"items": []any{map[string]any{"action": "create", "data": data}}}); err != nil {
					t.Fatal(err)
				}
				if _, _, loose := f.Snapshot("L"); len(loose) != 1 || loose[0].Src != 0 && loose[0].Dst != 0 {
					t.Fatalf("the backend keeps the unanchored placement: %+v", loose)
				}
			}
			before := len(f.Calls())
			out := build(t, c, target, in)
			if !out.Done || out.Edges.Done != 1 || out.Edges.Existing != 0 {
				t.Fatalf("%+v", out)
			}
			// the replacement is ONE manage request: the anchored placement and the removal together
			var manages []simfake.Call
			for _, call := range f.Calls()[before:] {
				if call.Method == "graph/layer/actors/manage" {
					manages = append(manages, call)
				}
			}
			if anchors != nil && (len(manages) != 1 || manages[0].Items != 2) || anchors == nil && len(manages) != 0 {
				t.Fatalf("manage requests %+v of %+v", manages, f.Calls()[before:])
			}
			drawn := anchoredOnce(t, f, "L")
			placed, batches := f.Count("graph/layer/actors/manage"), f.Count("batch")
			again := build(t, c, target, in)
			if !again.Done || again.Edges.Done != 0 || again.Edges.Existing != 1 || again.Nodes.Existing != 2 {
				t.Fatalf("repeat: %+v", again)
			}
			if kept := anchoredOnce(t, f, "L"); kept != drawn {
				t.Fatalf("repeat changed the placement: %+v, was %+v", kept, drawn)
			}
			// the repeat asks edge/create for the edge's id (one batch) and places nothing
			if f.Count("graph/layer/actors/manage") != placed || f.Count("batch") != batches+1 {
				t.Fatal(f.Calls())
			}
		})
	}
}

// An end placed twice: the edge already drawn from the other copy is a drawn edge of its own and
// stays; the build draws its edge between the placements it works with, once.
func TestGraphBuildKeepsAPlacementBetweenOtherCopies(t *testing.T) {
	ctx := context.Background()
	c, f := fakeClient(t)
	target := GraphBuildTarget{LayerID: "L", OperationID: "op-2"}
	nodes := gridNodes("n", 2, GraphPoint{})
	if out := build(t, c, target, GraphBuildInput{Nodes: nodes}); !out.Done {
		t.Fatalf("%+v", out)
	}
	_, placed, _ := f.Snapshot("L")
	manage := func(data map[string]any) GraphCreatedPlacements {
		t.Helper()
		out, err := call[map[string]any, GraphCreatedPlacements](ctx, c, "graph/layer/actors/manage", map[string]any{"accId": "ws", "actorId": "L",
			"items": []any{map[string]any{"action": "create", "data": data}}})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	copyOf := manage(map[string]any{"id": placed[0].Actor, "type": "node", "position": GraphPoint{X: 25, Y: 1025}}).Nodes[0].LaID
	edge, err := call[map[string]any, buildCreated](ctx, c, "edge/create", map[string]any{"accId": "ws", "source": placed[0].Actor, "target": placed[1].Actor, "edgeTypeId": 3})
	if err != nil {
		t.Fatal(err)
	}
	manage(map[string]any{"id": edge.ID, "type": "edge", "laIdSource": copyOf, "laIdTarget": placed[1].LaID})
	in := GraphBuildInput{Nodes: nodes, Edges: []BuildEdge{{From: "n0", To: "n1"}}}
	for i, want := range []BuildCount{{Total: 1, Done: 1}, {Total: 1, Existing: 1}} {
		if out := build(t, c, target, in); !out.Done || out.Edges != want {
			t.Fatalf("call %d: %+v", i, out)
		}
		_, _, drawn := f.Snapshot("L")
		from := map[int64]bool{}
		for _, e := range drawn {
			if e.Edge != edge.ID || e.Dst != placed[1].LaID {
				t.Fatalf("%+v", drawn)
			}
			from[e.Src] = true
		}
		if len(drawn) != 2 || !from[copyOf] || !from[placed[0].LaID] {
			t.Fatalf("call %d: want the edge drawn from both copies %d and %d: %+v", i, placed[0].LaID, copyOf, drawn)
		}
	}
}

// An edge already drawn between its node placements and also kept on the layer without anchors
// (the editor counts 3 links and draws 2 lines): a repeat removes the unanchored copy, places
// nothing new, and the next repeat sends no manage at all.
func TestGraphBuildRemovesLooseCopyOfADrawnEdge(t *testing.T) {
	ctx := context.Background()
	c, f := fakeClient(t)
	target := GraphBuildTarget{LayerID: "L", OperationID: "op-3"}
	in := GraphBuildInput{Nodes: gridNodes("n", 2, GraphPoint{}), Edges: []BuildEdge{{From: "n0", To: "n1"}}}
	if out := build(t, c, target, in); !out.Done || out.Edges.Done != 1 {
		t.Fatalf("%+v", out)
	}
	drawn := anchoredOnce(t, f, "L")
	if _, err := call[map[string]any, json.RawMessage](ctx, c, "graph/layer/actors/manage", map[string]any{"accId": "ws", "actorId": "L",
		"items": []any{map[string]any{"action": "create", "data": map[string]any{"id": drawn.Edge, "type": "edge"}}}}); err != nil {
		t.Fatal(err)
	}
	for i, wantItems := range []int{1, 0} {
		before := len(f.Calls())
		if out := build(t, c, target, in); !out.Done || out.Edges.Existing != 1 || out.Edges.Done != 0 {
			t.Fatalf("call %d: %+v", i, out)
		}
		var manages []simfake.Call
		for _, sent := range f.Calls()[before:] {
			if sent.Method == "graph/layer/actors/manage" {
				manages = append(manages, sent)
			}
		}
		if wantItems == 0 && len(manages) != 0 || wantItems > 0 && (len(manages) != 1 || manages[0].Items != wantItems) {
			t.Fatalf("call %d: manage requests %+v", i, manages)
		}
		if kept := anchoredOnce(t, f, "L"); kept != drawn {
			t.Fatalf("call %d: the drawn placement changed: %+v, was %+v", i, kept, drawn)
		}
	}
}

// One manage call holds at most maxLayerItems: the creates always go, the removals of unanchored
// placements fill what is left and are cut first (one left behind is not drawn anyway).
func TestDrawRequestCutsRemovalsFirst(t *testing.T) {
	c, _ := fakeClient(t)
	for _, tc := range []struct{ creates, stale, want int }{
		{1, 1, 2}, {0, 3, 3}, {2, maxLayerItems - 2, maxLayerItems}, {2, maxLayerItems, maxLayerItems},
		{0, maxLayerItems + 100, maxLayerItems}, {maxLayerItems, 3, maxLayerItems},
	} {
		creates := make([]GraphPlacementItem, tc.creates)
		for i := range creates {
			creates[i] = GraphPlacementItem{Action: "create", Data: GraphPlacementData{ID: "e", Type: "edge"}}
		}
		stale := make([]placementDelete, tc.stale)
		for i := range stale {
			stale[i].Action = "delete"
		}
		out := drawRequest(c, "L", creates, stale)
		if len(out.Items) != tc.want || out.ActorID != "L" {
			t.Fatalf("%+v: %d items, want %d", tc, len(out.Items), tc.want)
		}
		for i, item := range out.Items {
			if _, create := item.(GraphPlacementItem); create != (i < tc.creates) {
				t.Fatalf("%+v: item %d is %T; the creates come first and all go", tc, i, item)
			}
		}
	}
}
