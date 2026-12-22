package mcpserver

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// account_name_backend_update is a console-full idempotent write on its pinned method: it takes the
// name and the backend, never force (sim-api lets only a person override ledgerNotReady and
// ledgerGroupIncomplete), and tells the model to ask first and what each refusal means.
func TestAccountNameBackendUpdateCatalog(t *testing.T) {
	tool := consoleTools(t, "console-full").ListTools()["account_name_backend_update"]
	if tool == nil {
		t.Fatal("account_name_backend_update missing from console-full")
	}
	a := tool.Tool.Annotations
	if *a.ReadOnlyHint || *a.DestructiveHint || !*a.IdempotentHint {
		t.Errorf("hints: readOnly %v destructive %v idempotent %v", *a.ReadOnlyHint, *a.DestructiveHint, *a.IdempotentHint)
	}
	var in struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(tool.Tool.RawInputSchema, &in); err != nil {
		t.Fatal(err)
	}
	slices.Sort(in.Required)
	if len(in.Properties) != 2 || in.Properties["force"] != nil || !strings.Contains(string(in.Properties["backend"]), `"simapi"`) ||
		strings.Join(in.Required, ",") != "backend,id" {
		t.Fatalf("schema: %s", tool.Tool.RawInputSchema)
	}
	for _, hint := range []string{"getting their yes", "accounts:management", "ledgerWorkspaceNotMixed", "ledgerSystemAccount",
		"ledgerNotReady", "ledgerGroupIncomplete", "ledgerBusy", "never for you", "Public account_name/backend/update."} {
		if !strings.Contains(tool.Tool.Description, hint) {
			t.Errorf("description does not say %q", hint)
		}
	}
	if consoleTools(t, "console").ListTools()["account_name_backend_update"] != nil {
		t.Fatal("the plain console catalog got account_name_backend_update")
	}
	if consoleTools(t, "read").ListTools()["account_name_backend_update"] != nil {
		t.Fatal("a read-only profile got account_name_backend_update")
	}
	// The reads and the posting tools say where a name's postings go and what a refusal means.
	tools := consoleTools(t, "console-full").ListTools()
	for name, hint := range map[string]string{"account_name_get": "ledgerSwitchable", "account_names_list": "ledgerBackend",
		"transaction_create": "ledgerWrongAPI", "transfer_create": "ledgerMixedBackends", "atom_transaction_create": "ledgerMixedBackends"} {
		if !strings.Contains(tools[name].Tool.Description, hint) {
			t.Errorf("%s does not say %q", name, hint)
		}
	}
}

// The switch sends the name, the backend and the host workspace; force never reaches the backend,
// and a refusal keeps its reason and reasonParams for the model.
func TestAccountNameBackendUpdateWire(t *testing.T) {
	send, calls := consoleServer(t, map[string]string{
		"account_name/backend/update": `"result":{"id":"n1","name":"Receivables","ledgerBackend":"simapi","ledgerSwitchable":true}`,
	})
	reply := callTool(send, "account_name_backend_update", `{"id":"n1","backend":"simapi"}`)
	if methodsOf(*calls) != "account_name/backend/update" || (*calls)[0].Params["backend"] != "simapi" || (*calls)[0].Params["id"] != "n1" ||
		!strings.Contains(reply, `"ledgerBackend":"simapi"`) {
		t.Fatalf("%v -> %s", *calls, reply)
	}
	*calls = nil
	if reply := callTool(send, "account_name_backend_update", `{"id":"n1","backend":"simapi","force":true}`); len(*calls) != 0 || !strings.Contains(reply, `"isError":true`) {
		t.Fatalf("force reached the backend: %v -> %s", *calls, reply)
	}
	send, _ = consoleServer(t, map[string]string{
		"account_name/backend/update": `"error":{"code":1,"message":"legacy clients posted to this account name in the last 7 days","data":{"reason":"ledgerNotReady","reasonParams":{"nameId":"n1","days":7,"writers":[{"kind":"papi","clientId":"k1","count":3}]}}}`,
	})
	if reply := callTool(send, "account_name_backend_update", `{"id":"n1","backend":"simapi"}`); !strings.Contains(reply, "ledgerNotReady") || !strings.Contains(reply, "clientId") {
		t.Fatalf("refusal: %s", reply)
	}
}
