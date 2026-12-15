package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
)

// layer_placements_manage refuses a create-edge item without both anchors before any request (sim-api
// would store and count a placement the editor does not draw); every other call goes as it came.
func TestLayerPlacementsManageRefusesUnanchoredEdges(t *testing.T) {
	const anchored = `{"action":"create","data":{"id":"e1","type":"edge","laIdSource":11,"laIdTarget":12}}`
	for _, tc := range []struct{ name, items, refusal string }{
		{"no anchors", `[{"action":"create","data":{"id":"e1","type":"edge"}}]`, "items[0]: edge e1 needs laIdSource and laIdTarget, the laId of each end's node placement on this layer (the answer that placed the node, or layer_placements_list)"},
		{"source alone", `[{"action":"create","data":{"id":"e1","type":"edge","laIdSource":11}}]`, "items[0]: edge e1"},
		{"target alone", `[{"action":"create","data":{"id":"e1","type":"edge","laIdTarget":12}}]`, "items[0]: edge e1"},
		{"zero anchor", `[{"action":"create","data":{"id":"e1","type":"edge","laIdSource":11,"laIdTarget":0}}]`, "items[0]: edge e1"},
		{"null anchor: the input schema refuses it first", `[{"action":"create","data":{"id":"e1","type":"edge","laIdSource":null,"laIdTarget":12}}]`, "laIdSource: got null"},
		{"a later item", `[` + anchored + `,{"action":"create","data":{"id":"e2","type":"edge"}}]`, "items[1]: edge e2"},
		{"pass", `[{"action":"delete","data":{"id":"e9","type":"edge"}},{"action":"delete","data":{"id":"a","type":"node","laId":5}},` +
			`{"action":"create","data":{"id":"n","type":"node","position":{"x":50,"y":0}}},` + anchored + `]`, ""},
		{"keys in any case, as sim-api reads them; other fields kept", `[{"action":"create","data":{"id":"e1","type":"edge","LAIDSOURCE":11,"laidtarget":12,"layerSettings":{"x":1}}}]`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			send, calls := kbServer(t, func(string, map[string]json.RawMessage) string { return `{"nodes":[],"edges":[]}` })
			r := send("layer_placements_manage", `{"actorId":"L","items":`+tc.items+`}`)
			if tc.refusal != "" {
				if len(*calls) != 0 || !strings.Contains(r, `"isError":true`) || !strings.Contains(r, tc.refusal) {
					t.Fatalf("want the refusal %q before any request, got %d requests: %s", tc.refusal, len(*calls), r)
				}
				return
			}
			if len(*calls) != 1 || (*calls)[0].Method != "graph/layer/actors/manage" || string((*calls)[0].Params["items"]) != tc.items || strings.Contains(r, `"isError":true`) {
				t.Fatalf("want the items sent unchanged: %+v\n%s", *calls, r)
			}
		})
	}
}
