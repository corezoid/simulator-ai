package simfake

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func (s *Server) ask(t *testing.T, method, params string) (string, *rpcError) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	out, err := s.run(method, json.RawMessage(params))
	raw, _ := json.Marshal(out)
	return string(raw), err
}

// The fake keeps sim-api's manage contract (rpc_graph/layer_actors_manage.go, service_graph/
// layers_validate.go and layers_manage.go, pg_graph AddLayerEdges): an edge placement without
// anchors is accepted when both its actors are on the layer, stored without them, listed without
// laIds and counted; a sent laId must be on the layer; the same anchors answer the placement there
// is; deletes apply before creates in one call.
func TestManageMirrorsBackendEdgePlacements(t *testing.T) {
	s := New()
	defer s.Close()
	ok := func(method, params string) string {
		t.Helper()
		out, err := s.ask(t, method, params)
		if err != nil {
			t.Fatalf("%s %s: %s", method, params, err.Message)
		}
		return out
	}
	for _, title := range []string{"A", "B", "C"} {
		ok("actor/create", fmt.Sprintf(`{"formId":1,"title":%q,"data":{}}`, title))
	}
	edge := func(source, target string) string {
		var e struct{ ID string }
		_ = json.Unmarshal([]byte(ok("edge/create", fmt.Sprintf(`{"source":%q,"target":%q,"edgeTypeId":3}`, source, target))), &e)
		return e.ID
	}
	ab, ac := edge("actor-000001", "actor-000002"), edge("actor-000001", "actor-000003")
	ok("graph/layer/actors/manage", `{"actorId":"L","items":[{"action":"create","data":{"id":"actor-000001","type":"node","position":{"x":0,"y":0}}},{"action":"create","data":{"id":"actor-000002","type":"node","position":{"x":100,"y":0}}}]}`)
	loose := fmt.Sprintf(`{"actorId":"L","items":[{"action":"create","data":{"id":%q,"type":"edge"}}]}`, ab)
	first := ok("graph/layer/actors/manage", loose)
	if strings.Contains(first, "laIdSource") || strings.Contains(first, "laIdTarget") || ok("graph/layer/actors/manage", loose) != first {
		t.Fatalf("an unanchored placement is stored once, without anchors: %s", first)
	}
	if list := ok("graph/layer/edges/list", `{"actorId":"L","limit":10}`); strings.Contains(list, "laIdSource") || !strings.Contains(list, ab) {
		t.Fatal(list)
	}
	if stats := ok("graph/layer/stats/get", `{"actorId":"L"}`); stats != `{"edges":1,"nodes":2}` {
		t.Fatal(stats)
	}
	for params, want := range map[string]string{
		fmt.Sprintf(`{"actorId":"L","items":[{"action":"create","data":{"id":%q,"type":"edge"}}]}`, ac):                  "Wrong edge. Actor actor-000003 not on layer",
		fmt.Sprintf(`{"actorId":"L","items":[{"action":"create","data":{"id":%q,"type":"edge","laIdSource":99}}]}`, ab):  "placement 99 is not on the layer",
		`{"actorId":"L","items":[{"action":"create","data":{"id":"nope","type":"edge","laIdSource":7,"laIdTarget":8}}]}`: "Edge not found: nope",
	} {
		if _, err := s.ask(t, "graph/layer/actors/manage", params); err == nil || !strings.Contains(err.Message, want) {
			t.Fatalf("%s: %+v, want %q", params, err, want)
		}
	}
	// one call removes the unanchored placement and draws the edge between the node placements
	_, nodes, edges := s.Snapshot("L")
	ok("graph/layer/actors/manage", fmt.Sprintf(`{"actorId":"L","items":[{"action":"create","data":{"id":%q,"type":"edge","laIdSource":%d,"laIdTarget":%d}},{"action":"delete","data":{"id":%q,"type":"edge","laId":%d}}]}`,
		ab, nodes[0].LaID, nodes[1].LaID, ab, edges[0].LaID))
	if _, _, edges = s.Snapshot("L"); len(edges) != 1 || edges[0].Src != nodes[0].LaID || edges[0].Dst != nodes[1].LaID {
		t.Fatalf("%+v", edges)
	}
	// a node placement taken off the layer takes the edge placements anchored to it
	ok("graph/layer/actors/manage", fmt.Sprintf(`{"actorId":"L","items":[{"action":"delete","data":{"id":"actor-000002","type":"node","laId":%d}}]}`, nodes[1].LaID))
	if _, nodes, edges = s.Snapshot("L"); len(nodes) != 1 || len(edges) != 0 {
		t.Fatalf("%+v %+v", nodes, edges)
	}
}
