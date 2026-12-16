package publicapi

import (
	"context"
	"testing"

	"github.com/corezoid/simulator-ai/internal/simfake"
)

// ontology_apply draws an edge between two actors already on the layer only when the layer does not
// show it between their node placements. A placement of that edge lacking an anchor — an older
// or legacy row, counted, not drawn by the editor — is replaced in one manage request, and the same
// patch again places nothing.
func TestApplyOntologyReplacesUnanchoredEdgePlacement(t *testing.T) {
	ctx := context.Background()
	for name, loose := range map[string]simfake.Placement{
		"no anchors":          {},
		"source anchor alone": {Src: 9001},
		"target anchor alone": {Dst: 9002},
	} {
		t.Run(name, func(t *testing.T) {
			c, f, project := kbClient(t)
			other := f.AddActor(14, "Project Y", nil)
			f.Set(func(s *simfake.Server) {
				s.Nodes = append(s.Nodes, simfake.Node{LaID: 9001, Layer: "L", Actor: project, X: 25, Y: 25}, simfake.Node{LaID: 9002, Layer: "L", Actor: other, X: 125, Y: 25})
			})
			patch := OntologyInput{OperationID: "kb-test-anchor", Layer: &OntologyLayer{ID: "L"},
				Actors: []OntologyActor{{Key: "p", Existing: project}, {Key: "q", Existing: other}},
				Edges:  []OntologyEdge{{From: "p", To: "q", Type: "interaction"}}}
			// the edge the patch names exists and sits on the layer without an anchor
			kind, err := call[edgeTypeRequest, edgeTypeWire](ctx, c, "edge_type/get", edgeTypeRequest{AccID: "ws", Name: "interaction"})
			if err != nil {
				t.Fatal(err)
			}
			edge, err := call[map[string]any, buildCreated](ctx, c, "edge/create", map[string]any{"accId": "ws", "source": project, "target": other, "edgeTypeId": kind.ID})
			if err != nil {
				t.Fatal(err)
			}
			loose.LaID, loose.Layer, loose.Edge = 9003, "L", edge.ID
			f.Set(func(s *simfake.Server) { s.Placements = append(s.Placements, loose) })
			for i, wantManage := range []int{1, 0} {
				before := len(f.Calls())
				out, err := c.ApplyOntology(ctx, patch, nil)
				if err != nil || !out.Done {
					t.Fatalf("call %d: %+v %v", i, out, err)
				}
				var manages []simfake.Call
				for _, sent := range f.Calls()[before:] {
					if sent.Method == "graph/layer/actors/manage" {
						manages = append(manages, sent)
					}
				}
				// one request carries the anchored placement and the removal of the unanchored one
				if len(manages) != wantManage || wantManage == 1 && manages[0].Items != 2 {
					t.Fatalf("call %d: manage requests %+v of %+v", i, manages, f.Calls()[before:])
				}
				_, _, edges := f.Snapshot("L")
				if len(edges) != 1 || edges[0].Edge != edge.ID || edges[0].Src != 9001 || edges[0].Dst != 9002 {
					t.Fatalf("call %d: want %s drawn once, 9001 -> 9002: %+v", i, edge.ID, edges)
				}
			}
		})
	}
}

// The edge is already drawn 9001 -> 9002 and also sits on the layer without anchors: the patch
// removes the unanchored copy in one manage request and keeps the drawn one; again it sends none.
func TestApplyOntologyRemovesLooseCopyOfADrawnEdge(t *testing.T) {
	ctx := context.Background()
	c, f, project := kbClient(t)
	other := f.AddActor(14, "Project Y", nil)
	f.Set(func(s *simfake.Server) {
		s.Nodes = append(s.Nodes, simfake.Node{LaID: 9001, Layer: "L", Actor: project, X: 25, Y: 25}, simfake.Node{LaID: 9002, Layer: "L", Actor: other, X: 125, Y: 25})
	})
	patch := OntologyInput{OperationID: "kb-test-loose", Layer: &OntologyLayer{ID: "L"},
		Actors: []OntologyActor{{Key: "p", Existing: project}, {Key: "q", Existing: other}},
		Edges:  []OntologyEdge{{From: "p", To: "q", Type: "interaction"}}}
	kind, err := call[edgeTypeRequest, edgeTypeWire](ctx, c, "edge_type/get", edgeTypeRequest{AccID: "ws", Name: "interaction"})
	if err != nil {
		t.Fatal(err)
	}
	edge, err := call[map[string]any, buildCreated](ctx, c, "edge/create", map[string]any{"accId": "ws", "source": project, "target": other, "edgeTypeId": kind.ID})
	if err != nil {
		t.Fatal(err)
	}
	f.Set(func(s *simfake.Server) {
		s.Placements = append(s.Placements, simfake.Placement{LaID: 9003, Layer: "L", Edge: edge.ID, Src: 9001, Dst: 9002}, simfake.Placement{LaID: 9004, Layer: "L", Edge: edge.ID})
	})
	for i, wantItems := range []int{1, 0} {
		before := len(f.Calls())
		if out, err := c.ApplyOntology(ctx, patch, nil); err != nil || !out.Done {
			t.Fatalf("call %d: %+v %v", i, out, err)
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
		if _, _, edges := f.Snapshot("L"); len(edges) != 1 || edges[0].Edge != edge.ID || edges[0].Src != 9001 || edges[0].Dst != 9002 {
			t.Fatalf("call %d: want %s drawn once, 9001 -> 9002: %+v", i, edge.ID, edges)
		}
	}
}
