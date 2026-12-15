package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
)

// The layer lists page by cursor: cursor goes to sim-api as sent, offset stays (deprecated, without a
// description) for the release policy's four cycles, and hasMore reaches the model.
func TestLayerListsPageByCursor(t *testing.T) {
	send, calls := parityServer(t, "console-full")
	var list struct {
		Result struct {
			Tools []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				InputSchema struct {
					Properties map[string]json.RawMessage `json:"properties"`
				} `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(send(`"method":"tools/list"`)), &list); err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, tool := range list.Result.Tools {
		if tool.Name != "layer_placements_list" && tool.Name != "layer_edges_list" {
			continue
		}
		found++
		in := tool.InputSchema.Properties
		if in["cursor"] == nil || in["offset"] == nil || strings.Contains(string(in["offset"]), "description") ||
			!strings.Contains(tool.Description, "nextCursor as cursor until hasMore is false") {
			t.Errorf("%s: %s %v", tool.Name, tool.Description, in)
		}
	}
	if found != 2 {
		t.Fatalf("%d layer list tools", found)
	}
	for _, tool := range []string{"layer_placements_list", "layer_edges_list"} {
		*calls = nil
		reply := callTool(send, tool, `{"actorId":"L","cursor":"c2"}`)
		if len(*calls) != 1 || string((*calls)[0].Params["cursor"]) != `"c2"` || !strings.Contains(reply, `"hasMore":false`) {
			t.Errorf("%s: %v %s", tool, *calls, reply)
		}
		*calls = nil
		if reply = callTool(send, tool, `{"actorId":"L","offset":200}`); len(*calls) != 1 || string((*calls)[0].Params["offset"]) != "200" {
			t.Errorf("%s dropped the deprecated offset: %s", tool, reply)
		}
	}
}

// The compact rows keep the page's cursor keys: the model pages on by them.
func TestCompactLayerRowsKeepTheCursor(t *testing.T) {
	page := `{"list":[{"laId":1,"id":"a","createdAt":5,"edge":{"source":"a","target":"b","id":"e"}}],"hasMore":true,"nextCursor":"c2"}`
	for name, compact := range map[string]compactor{"placements": placementRows, "edges": edgeRows} {
		if got := string(compact(json.RawMessage(page))); !strings.Contains(got, `"hasMore":true`) || !strings.Contains(got, `"nextCursor":"c2"`) {
			t.Errorf("%s: %s", name, got)
		}
	}
}
