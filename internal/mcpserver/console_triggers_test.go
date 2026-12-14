package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
)

// sim-api stores an endDate in ms or past 2038 without an error and the trigger never ends: the
// tools send an end in ms as seconds and refuse a later one before any call, on create and update.
func TestTriggerEndDateOverMCP(t *testing.T) {
	const config = `"title":"Low stock","valueType":"amount","lowerValue":100,"upperValue":1000000`
	for _, tc := range []struct{ tool, args, refusal string }{
		{"trigger_create", `{` + config + `,"endDate":2147483648000}`, "up to 2038-01-19"},
		{"trigger_update", `{"triggerId":"t1",` + config + `,"endDate":2147483648000}`, "up to 2038-01-19"},
		{"trigger_update", `{"triggerId":"t1",` + config + `,"endDate":-1}`, "up to 2038-01-19"},
		{"trigger_update", `{"triggerId":"t1",` + config + `,"endDate":4102444800}`, "up to 2038-01-19"},
	} {
		send, calls := consoleServer(t, nil)
		reply := callTool(send, tc.tool, tc.args)
		if !strings.Contains(reply, `"isError":true`) || !strings.Contains(reply, tc.refusal) || len(*calls) != 0 {
			t.Errorf("%s %s called %s: %s", tc.tool, tc.args, methodsOf(*calls), reply)
		}
	}
	send, calls := consoleServer(t, map[string]string{
		"actor/get":       `"result":{"id":"t1","formId":42,"data":{"valueType":[{"title":"amount","value":"amount"}]}}`,
		"form/system/get": `"result":{"id":42,"title":"AccountTriggers"}`,
		"actor/update":    `"result":{"id":"t1","title":"Low stock"}`,
	})
	// The last end the platform stores, in ms.
	reply := callTool(send, "trigger_update", `{"triggerId":"t1",`+config+`,"endDate":2147483647000}`)
	if strings.Contains(reply, `"isError":true`) || methodsOf(*calls) != "actor/get,form/system/get,actor/update" {
		t.Fatalf("called %s: %s", methodsOf(*calls), reply)
	}
	if data, _ := json.Marshal((*calls)[2].Params["data"]); !strings.Contains(string(data), `"endDate":{"endDate":2147483647,"startDate":2147483647}`) {
		t.Fatalf("an end in ms is not sent in seconds: %s", data)
	}
}
