package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
)

// The layer lists page by cursor only: cursor goes to sim-api as sent, offset is not offered, and
// hasMore reaches the model with the compact rows.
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
		if in["cursor"] == nil || in["offset"] != nil || !strings.Contains(tool.Description, "nextCursor as cursor until hasMore is false") {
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
		if reply = callTool(send, tool, `{"actorId":"L","offset":200}`); !strings.Contains(reply, `"isError":true`) {
			t.Errorf("%s took offset: %s", tool, reply)
		}
	}
}
