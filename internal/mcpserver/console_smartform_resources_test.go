package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
)

// The resources, archive and install tools are console-full parity tools on their own pinned
// methods: reads read-only, the import writes not, the upgrade destructive; install covers only the
// archive mode (fileName required, no template), and none of them takes the workspace.
func TestSmartFormResourceToolsCatalog(t *testing.T) {
	tools := consoleTools(t, "console-full").ListTools()
	want := map[string][2]bool{ // readOnly, destructive
		"smart_form_resources_check": {true, false}, "smart_form_resources_resolve": {true, false},
		"smart_form_resources_recreate": {false, false}, "smart_form_release_archive_get": {true, false},
		"smart_form_release_archive_retry": {false, false}, "smart_form_install_preview": {true, false},
		"smart_form_install": {false, false}, "smart_form_upgrade": {false, true},
	}
	for name, hints := range want {
		tool := tools[name]
		if tool == nil {
			t.Errorf("%s missing from console-full", name)
			continue
		}
		a := tool.Tool.Annotations
		if *a.ReadOnlyHint != hints[0] || *a.DestructiveHint != hints[1] {
			t.Errorf("%s: readOnly %v destructive %v", name, *a.ReadOnlyHint, *a.DestructiveHint)
		}
		schema, _ := json.Marshal(tool.Tool.RawInputSchema)
		if strings.Contains(string(schema), `"accId"`) {
			t.Errorf("%s offers the workspace", name)
		}
	}
	var install struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(tools["smart_form_install"].Tool.RawInputSchema, &install); err != nil {
		t.Fatal(err)
	}
	if install.Properties["template"] != nil || install.Properties["picture"] != nil || install.Properties["fileName"] == nil ||
		strings.Join(install.Required, ",") != "ref,title,fileName" {
		t.Fatalf("install schema: %v required %v", install.Properties, install.Required)
	}
	if tools["graph_file_upload"].Tool.Meta.AdditionalFields[groupsMeta] == nil {
		t.Fatal("graph_file_upload has no groups")
	}
	if consoleTools(t, "console").ListTools()["smart_form_install"] != nil {
		t.Fatal("the plain console catalog got the install tools")
	}
}

// Each tool sends its one method with the host's workspace and passes the backend's answer through:
// the archive's download link, the check's statuses, the install task.
func TestSmartFormResourceToolsWire(t *testing.T) {
	send, calls := consoleServer(t, map[string]string{
		"release/archive/get":         `"result":{"releaseId":7,"state":"ready","fileName":"k.graph","downloadUrl":"https://sim/api/1.0/download/k.graph?origin=1","size":10}`,
		"application/resources/check": `"result":{"hasFile":true,"members":[{"key":"deal","status":"staleId","resolvedId":1311}],"truncated":false}`,
		"application/install":         `"result":{"task":{"id":90412,"name":"import","status":"created"}}`,
	})
	for _, tc := range []struct {
		tool, args, method, wire, out string
	}{
		{"smart_form_release_archive_get", `{"actorId":"app1","releaseId":7}`, "release/archive/get", `releaseId`, `"downloadUrl":"https://sim/api/1.0/download/k.graph?origin=1"`},
		{"smart_form_resources_check", `{"actorId":"app1","env":"production"}`, "application/resources/check", `env`, `"status":"staleId"`},
		{"smart_form_install", `{"fileName":"k.graph","ref":"order-intake","title":"Order intake","authorize":["order-intake"]}`, "application/install", `authorize`, `"id":90412`},
	} {
		*calls = nil
		reply := callTool(send, tc.tool, tc.args)
		if methodsOf(*calls) != tc.method || (*calls)[0].Params[tc.wire] == nil || !strings.Contains(reply, tc.out) {
			t.Errorf("%s: %s %v -> %s", tc.tool, methodsOf(*calls), *calls, reply)
		}
	}
	// The archive mode only: a template install is refused before any call.
	*calls = nil
	if reply := callTool(send, "smart_form_install", `{"template":"basic","ref":"order-intake","title":"T"}`); len(*calls) != 0 || !strings.Contains(reply, `"isError":true`) {
		t.Fatalf("template install reached the backend: %s", reply)
	}
}
