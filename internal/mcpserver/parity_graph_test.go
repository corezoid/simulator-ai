package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
)

// layer_placements_manage sends its items as they came: sim-api fills in a missing laIdSource or
// laIdTarget, or refuses the call.
func TestLayerPlacementsManageSendsItemsUnchanged(t *testing.T) {
	const anchored = `{"action":"create","data":{"id":"e1","type":"edge","laIdSource":11,"laIdTarget":12}}`
	for name, items := range map[string]string{
		"no anchors":                   `[{"action":"create","data":{"id":"e1","type":"edge"}}]`,
		"source alone":                 `[{"action":"create","data":{"id":"e1","type":"edge","laIdSource":11}}]`,
		"target alone":                 `[{"action":"create","data":{"id":"e1","type":"edge","laIdTarget":12}}]`,
		"zero anchor, left to sim-api": `[{"action":"create","data":{"id":"e1","type":"edge","laIdSource":11,"laIdTarget":0}}]`,
		"mixed": `[{"action":"delete","data":{"id":"e9","type":"edge"}},{"action":"delete","data":{"id":"a","type":"node","laId":5}},` +
			`{"action":"create","data":{"id":"n","type":"node","position":{"x":50,"y":0}}},` + anchored + `,{"action":"create","data":{"id":"e2","type":"edge"}}]`,
	} {
		t.Run(name, func(t *testing.T) {
			send, calls := kbServer(t, func(string, map[string]json.RawMessage) string {
				return `{"nodes":[],"edges":[{"laId":21,"edgeId":"e1","laIdSource":11,"laIdTarget":12}]}`
			})
			r := send("layer_placements_manage", `{"actorId":"L","items":`+items+`}`)
			if len(*calls) != 1 || (*calls)[0].Method != "graph/layer/actors/manage" || string((*calls)[0].Params["items"]) != items || strings.Contains(r, `"isError":true`) {
				t.Fatalf("want the items sent unchanged: %+v\n%s", *calls, r)
			}
			if !strings.Contains(r, `laIdSource\":11`) || !strings.Contains(r, `laIdTarget\":12`) { // the anchors sim-api filled in reach the model
				t.Fatal(r)
			}
		})
	}
	send, calls := kbServer(t, func(string, map[string]json.RawMessage) string { return `{}` })
	if r := send("layer_placements_manage", `{"actorId":"L","items":[{"action":"create","data":{"id":"e1","type":"edge","laIdSource":null}}]}`); len(*calls) != 0 || !strings.Contains(r, "laIdSource: got null") {
		t.Fatalf("a null anchor is not in the contract: %s", r)
	}
}

// sim-api's refusal of an edge end reaches the model whole: it says what to place or send.
func TestLayerPlacementsManageRelaysAnchorRefusal(t *testing.T) {
	const refusal = "invalid params: Wrong edge e1: its target actor a2 is placed on the layer 2 times, send laIdTarget (the laId of one placement)."
	send, _ := consoleServer(t, map[string]string{"graph/layer/actors/manage": `"error":{"code":-32602,"message":"` + refusal + `","data":{"reason":"invalidParams"}}`})
	if r := send(`"method":"tools/call","params":{"name":"layer_placements_manage","arguments":{"actorId":"L","items":[{"action":"create","data":{"id":"e1","type":"edge"}}]}}`); !strings.Contains(r, `"isError":true`) || !strings.Contains(r, refusal) {
		t.Fatal(r)
	}
}
