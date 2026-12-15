package publicapi

import (
	"context"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/internal/simfake"
)

// A whole-layer read pages by cursor: placements added and removed while it reads neither repeat
// nor drop the rest (offset pages did both: mw D01 DNS read 1211 of 1563 edges).
func TestAllNodePlacementsSurviveWritesBetweenPages(t *testing.T) {
	c, f := fakeClient(t)
	build(t, c, GraphBuildTarget{LayerID: "L", OperationID: "cursor"}, GraphBuildInput{Nodes: gridNodes("n", 450, GraphPoint{X: -25, Y: -25})})
	want := map[int64]bool{}
	f.Set(func(s *simfake.Server) {
		for _, n := range s.Nodes {
			want[n.LaID] = true
		}
		reads := 0
		s.Hook = func(_ int, method string) simfake.Fault {
			if method != "graph/layer/actors/list" {
				return simfake.Answer
			}
			if reads++; reads == 2 { // the hook runs under the fake's lock, before the page is cut
				// 30 placements land on top and the 20 newest, already read, are removed: an offset of
				// 200 would now repeat 10 rows of the first page.
				for range 30 {
					s.Seq++
					s.Nodes = append(s.Nodes, simfake.Node{LaID: s.Seq, Layer: "L", Actor: "late"})
				}
				s.Nodes = append(s.Nodes[:len(s.Nodes)-50], s.Nodes[len(s.Nodes)-30:]...)
			}
			return simfake.Answer
		}
	})
	before := f.Count("graph/layer/actors/list")
	got, err := c.AllNodePlacements(context.Background(), "L")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	for _, p := range got {
		if seen[p.LaID] || !want[p.LaID] {
			t.Fatalf("placement %d read twice or not in the first snapshot", p.LaID)
		}
		seen[p.LaID] = true
	}
	if pages := f.Count("graph/layer/actors/list") - before; len(seen) != len(want) || pages != 3 {
		t.Fatalf("read %d of %d placements in %d pages", len(seen), len(want), pages)
	}
}

// A page that cannot be paged on is an error, never a silent end of the layer.
func TestLayerPageNext(t *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		page layerPageWire[layerNodeWire]
		next string
		more bool
		err  string
	}{
		{layerPageWire[layerNodeWire]{HasMore: &no}, "", false, ""},
		{layerPageWire[layerNodeWire]{HasMore: &yes, NextCursor: "c2"}, "c2", true, ""},
		{layerPageWire[layerNodeWire]{}, "", false, "no hasMore"},
		{layerPageWire[layerNodeWire]{HasMore: &yes}, "", false, "without nextCursor"},
		{layerPageWire[layerNodeWire]{HasMore: &yes, NextCursor: "c1"}, "", false, "the cursor it was read by"},
	} {
		next, more, err := tc.page.next("graph/layer/edges/list", "c1")
		if next != tc.next || more != tc.more || (err == nil) != (tc.err == "") || err != nil && !strings.Contains(err.Error(), tc.err) {
			t.Errorf("%+v: %q %v %v", tc.page, next, more, err)
		}
	}
}

// Every cursor page asks for the next one only by cursor: offset never rides along (sim-api refuses
// the pair), and the edge list pages the same way.
func TestAllEdgePlacementsPageByCursorOnly(t *testing.T) {
	var calls *[]rpcCall
	c, calls := rpcBackend(t, func(method string) string {
		if method != "graph/layer/edges/list" {
			return `{}`
		}
		if (*calls)[len(*calls)-1].Params["cursor"] == nil {
			return `{"list":[],"hasMore":true,"nextCursor":"e2"}` // every row of the first page was dropped
		}
		return `{"list":[{"laId":5,"id":"e","laIdSource":1,"laIdTarget":2}],"hasMore":false}`
	})
	edges, err := c.AllEdgePlacements(context.Background(), "L")
	if err != nil || len(edges) != 1 || edges[0].LaID != 5 {
		t.Fatal(edges, err)
	}
	for i, call := range *calls {
		if _, offset := call.Params["offset"]; offset || call.Params["limit"] != float64(layerPage) || i == 1 && call.Params["cursor"] != "e2" {
			t.Errorf("page %d: %v", i, call.Params)
		}
	}
}
