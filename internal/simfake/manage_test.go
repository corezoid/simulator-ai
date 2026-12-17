package simfake

import (
	"encoding/json"
	"fmt"
	"reflect"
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

// The fake keeps sim-api's manage contract (service_graph/layers_manage.go and layers_anchors.go,
// pg_graph AddLayerEdges): deletes apply before creates, then both ends of every edge create are
// settled on the layer as the request leaves it — a sent laId must be on it, a missing one is the
// single placement of the end's actor — or the whole request is refused and nothing is written. The
// same anchors answer the placement there is.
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
	const a, b, c = "actor-000001", "actor-000002", "actor-000003"
	for _, title := range []string{"A", "B", "C"} {
		ok("actor/create", fmt.Sprintf(`{"formId":1,"title":%q,"data":{}}`, title))
	}
	edge := func(source, target string) string {
		var e struct{ ID string }
		_ = json.Unmarshal([]byte(ok("edge/create", fmt.Sprintf(`{"source":%q,"target":%q,"edgeTypeId":3}`, source, target))), &e)
		return e.ID
	}
	ab, ac := edge(a, b), edge(a, c)
	item := func(action, kind, id, rest string) string {
		return fmt.Sprintf(`{"action":%q,"data":{"id":%q,"type":%q%s}}`, action, id, kind, rest)
	}
	node := func(id string) string { return item("create", "node", id, `,"position":{"x":0,"y":0}`) }
	draw := func(id, rest string) string { return item("create", "edge", id, rest) }
	request := func(items ...string) string { return `{"actorId":"L","items":[` + strings.Join(items, ",") + `]}` }
	const manage = "graph/layer/actors/manage"

	// a node this request places counts: both anchors are filled in and answered
	ok(manage, request(node(a)))
	first := ok(manage, request(draw(ab, ""), node(b)))
	_, nodes, edges := s.Snapshot("L")
	if len(nodes) != 2 || len(edges) != 1 || edges[0].Src != nodes[0].LaID || edges[0].Dst != nodes[1].LaID || !strings.Contains(first, fmt.Sprintf(`"laIdSource":%d,"laIdTarget":%d`, nodes[0].LaID, nodes[1].LaID)) {
		t.Fatalf("%s: %+v %+v", first, nodes, edges)
	}
	// placed again, with one anchor sent or none, it is the placement it has
	for _, rest := range []string{"", fmt.Sprintf(`,"laIdSource":%d`, nodes[0].LaID), fmt.Sprintf(`,"laIdTarget":%d`, nodes[1].LaID)} {
		ok(manage, request(draw(ab, rest)))
	}
	if stats := ok("graph/layer/stats/get", `{"actorId":"L"}`); stats != `{"edges":1,"nodes":2}` {
		t.Fatal(stats)
	}

	refused := func(want string, items ...string) {
		t.Helper()
		_, nodes, edges := s.Snapshot("L")
		_, err := s.ask(t, manage, request(items...))
		if err == nil || err.Data.Reason != "invalidParams" || err.Message != want {
			t.Fatalf("%s: %+v, want %q", items, err, want)
		}
		if _, n, e := s.Snapshot("L"); !reflect.DeepEqual(n, nodes) || !reflect.DeepEqual(e, edges) {
			t.Fatalf("a refusal writes nothing: %+v %+v", n, e)
		}
	}
	refused("Edge not found: nope", draw("nope", `,"laIdSource":7,"laIdTarget":8`))
	refused("Wrong edge "+ac+": its target actor "+c+" is not on the layer, place it first.", draw(ac, ""), draw(ac, ""))
	refused("Wrong edge "+ab+": laIdSource 99 is not on the layer.", draw(ab, `,"laIdSource":99`))
	refused(fmt.Sprintf("Wrong edge %s: laIdTarget %d is not on the layer.", ab, nodes[1].LaID),
		item("delete", "node", b, fmt.Sprintf(`,"laId":%d`, nodes[1].LaID)), draw(ab, fmt.Sprintf(`,"laIdTarget":%d`, nodes[1].LaID)))
	refused("Wrong edge "+ab+": its target actor "+b+" is placed on the layer 2 times, counting the node this request adds: "+
		"place that node in an earlier call, then send laIdTarget (the laId of one placement).", node(b), draw(ab, ""))
	ok(manage, request(node(b)))
	refused("Wrong edge "+ab+": its target actor "+b+" is placed on the layer 2 times, send laIdTarget (the laId of one placement).", draw(ab, ""))

	// one call takes a copy off the layer, with the edge placement anchored to it, and draws the edge
	// to the copy that stays
	ok(manage, request(draw(ab, ""), item("delete", "node", b, fmt.Sprintf(`,"laId":%d`, nodes[1].LaID))))
	_, nodes, edges = s.Snapshot("L")
	if len(nodes) != 2 || len(edges) != 1 || edges[0].Src != nodes[0].LaID || edges[0].Dst != nodes[1].LaID {
		t.Fatalf("%+v %+v", nodes, edges)
	}
}
