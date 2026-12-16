package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
)

// A render answers a summary unless full is sent; what the server left unresolved is a warning, and
// the integrations it hands the runtime are named by provider, whichever they are, without a key, a
// Measurement ID, a host or the viewer, in the summary and in the whole render alike.
func TestRenderSummary(t *testing.T) {
	render := `{"schemaVersion":"2.0","pageId":"index","title":"Leave","tree":{"id":"root","type":"Stack","children":{"header":[{"id":"h","type":"Label"}],"body":[{"id":"r","$ref":"#/definitions/row"}]}},"bindings":[{"on":"x","do":[]}],"viewModel":{"b":1,"a":2},"locale":{"en":{},"uk":{}}}`
	send, calls := consoleServer(t, map[string]string{"page/render": `"result":` + render})
	reply := callTool(send, "smart_form_page_render", `{"ref":"leave_form","envTitle":"develop"}`)
	want := `{"ok":true,"pageId":"index","title":"Leave","nodes":3,"bindings":1,"vmKeys":["a","b"],"locales":["en","uk"],"bytes":274,"warnings":["1 $ref nodes were not replaced by their definitions"]}`
	if !strings.Contains(reply, want) || (*calls)[0].Params["full"] != nil {
		t.Fatal(reply, (*calls)[0].Params)
	}
	if reply = callTool(send, "smart_form_page_render", `{"ref":"leave_form","envTitle":"develop","full":true}`); !strings.Contains(reply, `"tree":{"id":"root"`) {
		t.Fatal(reply)
	}
	integrations := `"integrations":{"env":"develop","viewer":"3f9c0a7d21b84e6c95d1a0b2c7e4f816","viewerEmail":"viewer@example.com","groups":{"workspace":"w","app":"leave_form"},"providers":{"posthog":{"projectKey":"phc_test","apiHost":"https://eu.i.posthog.com"},"googleAnalytics":{"measurementId":"G-TEST","debugMode":true,"serverContainerUrl":"https://sgtm.example.com"},"acme":{"writeKey":"acme_test","apiHost":"https://ingest.acme.example"}}}`
	// leaks is true when a reply carries a provider's key, Measurement ID or host.
	leaks := func(reply string) bool {
		for _, secret := range []string{"phc_test", "acme_test", "G-TEST", "apiHost", "serverContainerUrl", "sgtm.example.com"} {
			if strings.Contains(reply, secret) {
				return true
			}
		}
		return false
	}
	send, _ = consoleServer(t, map[string]string{"page/render": `"result":{"pageId":"index","tree":{"id":"root","type":"Stack"},"viewModel":{},"locale":{},` + integrations + `}`})
	if reply = callTool(send, "smart_form_page_render", `{"ref":"leave_form","envTitle":"develop"}`); !strings.Contains(reply, `"integrations":["acme","googleAnalytics","posthog"]`) || leaks(reply) || strings.Contains(reply, "viewer") {
		t.Fatal(reply)
	}
	// The whole render names them the same way; the rest of it is as it came.
	if reply = callTool(send, "smart_form_page_render", `{"ref":"leave_form","envTitle":"develop","full":true}`); !strings.Contains(reply, `"integrations":["acme","googleAnalytics","posthog"]`) || !strings.Contains(reply, `"tree":{"id":"root"`) || !strings.Contains(reply, `"pageId":"index"`) || !strings.Contains(reply, `"viewModel":{}`) || !strings.Contains(reply, `"locale":{}`) || leaks(reply) || strings.Contains(reply, "viewer") || strings.Contains(reply, "groups") {
		t.Fatal(reply)
	}
	// The integration widgets a page may open are named beside the analytics providers, without
	// the instances the workspace allows; a widgets-only render names them alone.
	widgets := `"widgets":{"amazonConnect":{"origins":["https://acme.my.connect.aws"]},"other":null}`
	for _, tc := range []struct{ integrations, want string }{
		{`"integrations":{"env":"develop","groups":{"workspace":"w","app":"leave_form"},"providers":{},` + widgets + `}`, `"integrations":["amazonConnect"]`},
		{`"integrations":{"env":"develop","providers":{"posthog":{"projectKey":"phc_test","apiHost":"https://eu.i.posthog.com"}},` + widgets + `}`, `"integrations":["amazonConnect","posthog"]`},
		{`"integrations":{"env":"develop","providers":{"posthog":{"projectKey":"phc_test"}},"widgets":"amazonConnect"}`, `"integrations":["posthog"]`},
		{`"integrations":{"env":"develop","providers":{"posthog":{"projectKey":"phc_test"}},"widgets":{}}`, `"integrations":["posthog"]`},
	} {
		send, _ = consoleServer(t, map[string]string{"page/render": `"result":{"pageId":"index","tree":{"id":"root","type":"Stack"},"viewModel":{},"locale":{},` + tc.integrations + `}`})
		for _, args := range []string{`{"ref":"leave_form"}`, `{"ref":"leave_form","full":true}`} {
			if reply = callTool(send, "smart_form_page_render", args); !strings.Contains(reply, tc.want) || strings.Contains(reply, "connect.aws") || strings.Contains(reply, "origins") || strings.Contains(reply, "phc_test") || strings.Contains(reply, "other") {
				t.Fatal(args, reply)
			}
		}
	}
	// A render the summary cannot read is answered as it came, its integrations named all the same.
	send, _ = consoleServer(t, map[string]string{"page/render": `"result":{"pageId":"index","tree":{"id":"root","type":"Stack"},"bindings":{},"viewModel":{},"locale":{},` + integrations + `}`})
	if reply = callTool(send, "smart_form_page_render", `{"ref":"leave_form","envTitle":"develop"}`); !strings.Contains(reply, `"integrations":["acme","googleAnalytics","posthog"]`) || !strings.Contains(reply, `"bindings":{}`) || leaks(reply) || strings.Contains(reply, "viewer") {
		t.Fatal(reply)
	}
	// Nothing handed (no provider, and no widget list: the workspace allows no instance), or an
	// empty or malformed shape: no integrations at all.
	for _, other := range []string{`"integrations":{"env":"develop","providers":{}}`, `"integrations":{"providers":{"posthog":null}}`, `"integrations":"posthog"`, `"integrations":{"env":"develop","providers":{},"widgets":{}}`} {
		send, _ = consoleServer(t, map[string]string{"page/render": `"result":{"pageId":"index","tree":{"id":"root","type":"Stack"},"viewModel":{},"locale":{},` + other + `}`})
		if reply = callTool(send, "smart_form_page_render", `{"ref":"leave_form"}`); !strings.Contains(reply, `"ok":true`) || strings.Contains(reply, "analytics") || strings.Contains(reply, "integrations") {
			t.Fatal(reply)
		}
		if reply = callTool(send, "smart_form_page_render", `{"ref":"leave_form","full":true}`); !strings.Contains(reply, `"pageId":"index"`) || strings.Contains(reply, "integrations") {
			t.Fatal(reply)
		}
	}
	send, _ = consoleServer(t, map[string]string{"page/render": `"result":{"pageId":"index","tree":null,"viewModel":{},"locale":{}}`})
	if reply = callTool(send, "smart_form_page_render", `{"ref":"leave_form"}`); !strings.Contains(reply, `"warnings":["the tree has no nodes"]`) {
		t.Fatal(reply)
	}
	send, _ = consoleServer(t, map[string]string{"page/render": `"error":{"code":1,"message":"invalid CDU source in page 'index': missing definition","data":{"reason":"invalidParams"}}`})
	if reply = callTool(send, "smart_form_page_render", `{"ref":"leave_form"}`); !strings.Contains(reply, `"isError":true`) || !strings.Contains(reply, "missing definition") {
		t.Fatal(reply)
	}
	keys := map[string]json.RawMessage{}
	for i := range maxRenderKeys + 5 {
		keys[strings.Repeat("k", i+1)] = json.RawMessage("1")
	}
	vm, _ := json.Marshal(keys)
	out, err := renderSummary(nil, json.RawMessage(`{"pageId":"p","tree":{"type":"Stack"},"viewModel":`+string(vm)+`}`))
	if err != nil || !strings.Contains(string(out), `"… 5 more"]`) {
		t.Fatal(string(out), err)
	}
	if out, _ = renderSummary(nil, json.RawMessage(`[1]`)); string(out) != `[1]` {
		t.Fatal(string(out))
	}
}

// Every schema byte of a Smart Form run rides in the model context on every step: the tools this
// work changed, the smart_forms group and the plain console catalog keep to these sizes.
func TestSmartFormSchemaBudgets(t *testing.T) {
	size := func(profile string, names ...string) int {
		tools := consoleTools(t, profile).ListTools()
		if len(names) == 0 {
			for name := range tools {
				names = append(names, name)
			}
		}
		n := 0
		for _, name := range names {
			b, _ := json.Marshal(tools[name].Tool)
			n += len(b)
		}
		return n
	}
	for _, tc := range []struct {
		what   string
		got    int
		budget int
	}{
		{"smart_form_files_get", size("console-full", "smart_form_files_get"), 2100},
		{"smart_form_files_update", size("console-full", "smart_form_files_update"), 2600},
		{"smart_form_page_render", size("console-full", "smart_form_page_render"), 1200},
		// +768 B: smart_form_release takes title and description, both release tools answer the
		// archive, corezoid_project_get says embeddable (Smart Form resources). Its new tools are in jobs.
		{"group smart_forms", size("console-full", consoleGroups["smart_forms"]...), 31<<10 + 768},
		// +256 B: layer_get and attachment_upload carry the long_tasks group tag (CE-16314, +26 B).
		// +256 B: account_create files the pair under tags, the folders of accounts (CE-16501, +169 B).
		// +256 B: accounts_list and access_rules_get/save carry the triggers group tag (CE-16397, +33 B).
		// +768 B: smart_form_release title/description and the release archive, corezoid_project_get
		// embeddable (Smart Form resources, +544 B).
		// +512 B: actor_update takes picture and clearPictureObject, and actor_create/actor_update say
		// which picture key is the avatar (console avatars, +494 B).
		{"console catalog", size("console"), 108<<10 + 2048},
	} {
		t.Logf("%s: %d bytes", tc.what, tc.got)
		if tc.got > tc.budget {
			t.Errorf("%s is %d bytes of tools/list, budget %d", tc.what, tc.got, tc.budget)
		}
	}
}
