package mcpserver

import (
	"strings"
	"testing"
)

// A whole render never hands the model an Onfido SDK token: the value an onfido IntegrationWidget
// binds is left out of the view model, a token in the page itself is replaced, and a binding the
// plugin cannot follow withholds the view model with a warning. Other values stay as they came.
func TestFullRenderWithholdsOnfidoTokens(t *testing.T) {
	onfido := func(token string) string {
		return `{"id":"kyc","type":"IntegrationWidget","props":{"provider":"onfido","config":{"provider":"onfido","initOptions":{"token":"` + token + `","workflowRunId":"{{ vm.kyc.workflowRunId }}"}}}}`
	}
	vm := `"viewModel":{"kyc":{"token":"sdk_secret","workflowRunId":"wf_1"},"lead":{"phone":"+380"}}`
	for _, tc := range []struct {
		name, render string
		want, never  []string
	}{
		{"bound in the tree", `"tree":{"id":"root","type":"Stack","children":[` + onfido("{{ vm.kyc.token }}") + `]},` + vm,
			[]string{`"workflowRunId":"wf_1"`, `"phone":"+380"`, `{{ vm.kyc.token }}`}, []string{"sdk_secret"}},
		{"bound in a definition", `"tree":{"id":"root","type":"Stack","children":[{"id":"r","$ref":"#/definitions/kyc"}]},"definitions":{"kyc":` + onfido("{{vm.kyc.token}}") + `},` + vm,
			[]string{`"workflowRunId":"wf_1"`}, []string{"sdk_secret"}},
		{"resolved into the page", `"tree":{"id":"root","type":"Stack","children":[` + onfido("sdk_secret") + `]},"viewModel":{}`,
			[]string{`"token":"[redacted]"`}, []string{"sdk_secret"}},
		{"an expression it cannot follow", `"tree":{"id":"root","type":"Stack","children":[` + onfido("{{ vm.kyc[0].token }}") + `]},` + vm,
			[]string{`"viewModel":{}`, "viewModel withheld"}, []string{"sdk_secret", "wf_1"}},
		{"no onfido", `"tree":{"id":"root","type":"Stack","children":[{"id":"s","type":"IntegrationWidget","props":{"provider":"amazonConnect","config":{"provider":"amazonConnect","initOptions":{"token":"keep"}}}}]},` + vm,
			[]string{"sdk_secret", `"token":"keep"`}, nil},
	} {
		send, _ := consoleServer(t, map[string]string{"page/render": `"result":{"pageId":"index",` + tc.render + `,"locale":{}}`})
		reply := callTool(send, "smart_form_page_render", `{"ref":"kyc_form","full":true}`)
		for _, want := range tc.want {
			if !strings.Contains(reply, want) {
				t.Fatalf("%s: want %s in %s", tc.name, want, reply)
			}
		}
		for _, never := range tc.never {
			if strings.Contains(reply, never) {
				t.Fatalf("%s: %s leaked in %s", tc.name, never, reply)
			}
		}
	}
}
