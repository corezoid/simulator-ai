package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
)

// The Market tools are console-full parity tools on their own pinned methods: reads read-only, the
// install a write, the upgrade destructive, the rate an idempotent write; none takes the workspace,
// and the install offers neither the picture nor the colour of the new root.
func TestMarketToolsCatalog(t *testing.T) {
	tools := consoleTools(t, "console-full").ListTools()
	want := map[string][3]bool{ // readOnly, destructive, idempotent
		"market_access_get": {true, false, true}, "market_categories_list": {true, false, true},
		"market_templates_list": {true, false, true}, "market_templates_count": {true, false, true},
		"market_template_get": {true, false, true}, "market_installed_list": {true, false, true},
		"market_install_preview": {true, false, true}, "market_install": {false, false, false},
		"market_upgrade": {false, true, false}, "market_rate": {false, false, true},
	}
	for name, hints := range want {
		tool := tools[name]
		if tool == nil {
			t.Errorf("%s missing from console-full", name)
			continue
		}
		a := tool.Tool.Annotations
		if *a.ReadOnlyHint != hints[0] || *a.DestructiveHint != hints[1] || *a.IdempotentHint != hints[2] {
			t.Errorf("%s: readOnly %v destructive %v idempotent %v", name, *a.ReadOnlyHint, *a.DestructiveHint, *a.IdempotentHint)
		}
		schema, _ := json.Marshal(tool.Tool.RawInputSchema)
		if strings.Contains(string(schema), `"accId"`) {
			t.Errorf("%s offers the workspace", name)
		}
		if !strings.Contains(tool.Tool.Description, "Public market/") {
			t.Errorf("%s does not name its method", name)
		}
	}
	var install struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(tools["market_install"].Tool.RawInputSchema, &install); err != nil {
		t.Fatal(err)
	}
	if install.Properties["picture"] != nil || install.Properties["color"] != nil || install.Properties["members"] == nil ||
		strings.Join(install.Required, ",") != "ref,appRef,title" {
		t.Fatalf("install schema: %v required %v", install.Properties, install.Required)
	}
	// What the model needs to fill the install right and to read an empty answer right.
	for name, hints := range map[string][]string{
		"market_access_get":      {"API key", "marketPersonsOnly", "never report that as an empty catalog"},
		"market_install_preview": {"kind form|graph|smartForm|actor", "type form for kind form", "ref is its ref in the archive"},
		"market_install":         {"archive ref is in authorize", "root.ref", "never appRef"},
	} {
		for _, hint := range hints {
			if !strings.Contains(tools[name].Tool.Description, hint) {
				t.Errorf("%s does not say %q", name, hint)
			}
		}
	}
	for name := range want {
		if consoleTools(t, "console").ListTools()[name] != nil {
			t.Fatalf("the plain console catalog got %s", name)
		}
	}
	if consoleTools(t, "graph-read").ListTools()["market_templates_list"] != nil {
		t.Fatal("a read-only desktop profile got the Market")
	}
}

// Each tool sends its one method with the host's workspace and passes the backend's answer through;
// a bad argument (stars out of range, an unknown dataPolicy) is refused before any call.
func TestMarketToolsWire(t *testing.T) {
	send, calls := consoleServer(t, map[string]string{
		"market/access/get":       `"result":{"state":"ready","canInstall":true,"sources":[{"id":"local","title":"This environment"}]}`,
		"market/template/list":    `"result":{"items":[{"ref":"smart-form-basic","title":"Basic form","kind":"smartForm"}],"hasMore":false}`,
		"market/template/install": `"result":{"task":{"id":90512,"name":"import","status":"created"}}`,
		"market/template/rate":    `"result":{"stars":5,"rating":4.7,"ratings":10}`,
	})
	for _, tc := range []struct {
		tool, args, method, wire, out string
	}{
		{"market_access_get", `{}`, "market/access/get", `accId`, `"canInstall":true`},
		{"market_templates_list", `{"kind":"smartForm","sort":"new"}`, "market/template/list", `kind`, `"ref":"smart-form-basic"`},
		{"market_install", `{"ref":"smart-form-basic","appRef":"intake-form","title":"Intake form","members":[{"type":"form","id":"7","ref":"basic_form_data","strategy":"reuse"}]}`,
			"market/template/install", `members`, `"id":90512`},
		{"market_rate", `{"actorId":"0d6f","stars":5}`, "market/template/rate", `stars`, `"rating":4.7`},
	} {
		*calls = nil
		reply := callTool(send, tc.tool, tc.args)
		if methodsOf(*calls) != tc.method || (*calls)[0].Params[tc.wire] == nil || (*calls)[0].Params["accId"] == nil || !strings.Contains(reply, tc.out) {
			t.Errorf("%s: %s %v -> %s", tc.tool, methodsOf(*calls), *calls, reply)
		}
	}
	for _, tc := range []struct{ tool, args string }{
		{"market_rate", `{"actorId":"0d6f","stars":6}`},
		{"market_upgrade", `{"actorId":"0d6f","dataPolicy":"merge"}`},
		{"market_install", `{"ref":"smart-form-basic","appRef":"intake-form","title":"T","picture":"x.png"}`},
		{"market_template_get", `{}`},
	} {
		*calls = nil
		if reply := callTool(send, tc.tool, tc.args); len(*calls) != 0 || !strings.Contains(reply, `"isError":true`) {
			t.Errorf("%s %s reached the backend: %s", tc.tool, tc.args, reply)
		}
	}
}
