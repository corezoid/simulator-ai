package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/corezoid/simulator-ai/internal/simfake"
	"github.com/mark3labs/mcp-go/mcp"
)

// shareClient is an MCP client session: with elicit set it declares elicitation and answers each
// request through it, keeping what it was asked.
type shareClient struct {
	elicit func(mcp.ElicitationRequest) (*mcp.ElicitationResult, error)
	asked  []mcp.ElicitationRequest
}

func (c *shareClient) Initialize()                                         {}
func (c *shareClient) Initialized() bool                                   { return true }
func (c *shareClient) NotificationChannel() chan<- mcp.JSONRPCNotification { return nil }
func (c *shareClient) SessionID() string                                   { return "share-test" }
func (c *shareClient) GetClientInfo() mcp.Implementation                   { return mcp.Implementation{} }
func (c *shareClient) SetClientInfo(mcp.Implementation)                    {}
func (c *shareClient) SetClientCapabilities(mcp.ClientCapabilities)        {}
func (c *shareClient) GetClientCapabilities() mcp.ClientCapabilities {
	if c.elicit == nil {
		return mcp.ClientCapabilities{}
	}
	return mcp.ClientCapabilities{Elicitation: &mcp.ElicitationCapability{}}
}

func (c *shareClient) RequestElicitation(_ context.Context, r mcp.ElicitationRequest) (*mcp.ElicitationResult, error) {
	c.asked = append(c.asked, r)
	return c.elicit(r)
}

func answerWith(action mcp.ElicitationResponseAction, content any) func(mcp.ElicitationRequest) (*mcp.ElicitationResult, error) {
	return func(mcp.ElicitationRequest) (*mcp.ElicitationResult, error) {
		return &mcp.ElicitationResult{ElicitationResponse: mcp.ElicitationResponse{Action: action, Content: content}}, nil
	}
}

// shareSession is the console-full server of a host that allows confirmed shares
// (SIMULATOR_AI_SHARE_EMAILS=ask) over a seeded backend, called as client.
func shareSession(t *testing.T, client *shareClient) (func(tool, args string) (string, bool), *simfake.Server) {
	t.Helper()
	return shareHost(t, client, "ask")
}

// shareHost is shareSession under the host's SIMULATOR_AI_SHARE_EMAILS setting.
func shareHost(t *testing.T, client *shareClient, emails string) (func(tool, args string) (string, bool), *simfake.Server) {
	t.Helper()
	f := simfake.New()
	t.Cleanup(f.Close)
	seedShare(f)
	c, err := publicapi.New(publicapi.Config{Origin: f.URL, Workspace: "ws", Profile: "console-full", Authorization: "Simulator user-jwt", ShareEmails: emails})
	if err != nil {
		t.Fatal(err)
	}
	s := New(c)
	ctx := context.Background()
	if client != nil {
		ctx = s.WithContext(ctx, client)
	}
	return func(tool, args string) (string, bool) {
		raw, err := json.Marshal(s.HandleMessage(ctx, json.RawMessage(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, args))))
		if err != nil {
			t.Fatal(err)
		}
		var reply struct {
			Result struct {
				IsError bool `json:"isError"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
				Structured json.RawMessage `json:"structuredContent"`
			} `json:"result"`
		}
		if err = json.Unmarshal(raw, &reply); err != nil || len(reply.Result.Content) == 0 {
			t.Fatal(string(raw), err)
		}
		if reply.Result.IsError {
			return reply.Result.Content[0].Text, true
		}
		return string(reply.Result.Structured), false
	}, f
}

// planned applies the share of graph g to member 3 with a fresh plan's token; extra is spliced
// into the apply's arguments.
func planned(t *testing.T, call func(tool, args string) (string, bool), extra string) publicapi.GraphShareApplied {
	t.Helper()
	const args = `"rootId":"g","userId":3,"privs":{"view":true}`
	out, failed := call("graph_share_plan", "{"+args+"}")
	var plan publicapi.GraphSharePlan
	if err := json.Unmarshal([]byte(out), &plan); failed || err != nil || plan.ConfirmToken == "" {
		t.Fatal(out, err)
	}
	out, failed = call("graph_share_apply", fmt.Sprintf(`{%s,"confirmToken":%q%s}`, args, plan.ConfirmToken, extra))
	var applied publicapi.GraphShareApplied
	if err := json.Unmarshal([]byte(out), &applied); failed || err != nil {
		t.Fatal(out, err)
	}
	return applied
}

// The share of the seeded graph e-mails owners (the credential names nobody, so every actor
// counts): it is written only when the person at the client ticks the box and accepts.
func TestGraphShareApplyElicitation(t *testing.T) {
	ticked := map[string]any{"shareAndSendEmails": true}
	for name, tc := range map[string]struct {
		client  *shareClient
		applied bool
		refusal string
	}{
		"accepted":           {&shareClient{elicit: answerWith(mcp.ElicitationResponseActionAccept, ticked)}, true, ""},
		"accepted, unticked": {&shareClient{elicit: answerWith(mcp.ElicitationResponseActionAccept, map[string]any{"shareAndSendEmails": false})}, false, "did not accept"},
		"declined":           {&shareClient{elicit: answerWith(mcp.ElicitationResponseActionDecline, ticked)}, false, "did not accept"},
		"cancelled":          {&shareClient{elicit: answerWith(mcp.ElicitationResponseActionCancel, nil)}, false, "did not accept"},
		"malformed content":  {&shareClient{elicit: answerWith(mcp.ElicitationResponseActionAccept, "yes")}, false, "did not accept"},
		"tick as a string":   {&shareClient{elicit: answerWith(mcp.ElicitationResponseActionAccept, map[string]any{"shareAndSendEmails": "true"})}, false, "did not accept"},
		"no answer":          {&shareClient{elicit: func(mcp.ElicitationRequest) (*mcp.ElicitationResult, error) { return nil, nil }}, false, "cannot ask the user"},
		"request failed": {&shareClient{elicit: func(mcp.ElicitationRequest) (*mcp.ElicitationResult, error) {
			return nil, errors.New("client went away")
		}}, false, "cannot ask the user"},
		"no elicitation capability": {&shareClient{}, false, "cannot ask the user"},
		"no session":                {nil, false, "cannot ask the user"},
	} {
		call, f := shareSession(t, tc.client)
		out := planned(t, call, "")
		writes := f.Count("access_rule/actor/share")
		if out.Applied != tc.applied || !strings.Contains(out.Refusal, tc.refusal) || (writes == 1) != tc.applied || writes > 1 {
			t.Errorf("%s: applied %v, %d writes, refusal %q", name, out.Applied, writes, out.Refusal)
		}
		if !tc.applied && (len(f.Mailed()) != 0 || !strings.Contains(out.Next, "Nothing was changed")) {
			t.Errorf("%s: mails %v, next %q", name, f.Mailed(), out.Next)
		}
		if tc.refusal == "cannot ask the user" && !strings.Contains(out.Refusal, "4 \"Access changed\" e-mail(s): 3 to Me (user 1), 1 to Dmitry (user 2)") {
			t.Errorf("%s: the refusal names no numbers: %q", name, out.Refusal)
		}
	}
	client := &shareClient{elicit: answerWith(mcp.ElicitationResponseActionAccept, ticked)}
	call, _ := shareSession(t, client)
	planned(t, call, "")
	if len(client.asked) != 1 {
		t.Fatalf("%d prompts", len(client.asked))
	}
	prompt, schema := client.asked[0].Params.Message, fmt.Sprint(client.asked[0].Params.RequestedSchema)
	if !strings.Contains(prompt, `up to 4 "Access changed" e-mail(s)`) || !strings.Contains(prompt, "- Me (user 1): 3 e-mail(s)") || !strings.Contains(schema, "shareAndSendEmails") {
		t.Fatalf("prompt:\n%s\n%s", prompt, schema)
	}
}

// The wait for the person is bounded, and an accept that arrives after it writes nothing.
func TestGraphShareApplyElicitationTimeout(t *testing.T) {
	old := shareAskWait
	shareAskWait = 30 * time.Millisecond
	t.Cleanup(func() { shareAskWait = old })
	client := &shareClient{elicit: func(mcp.ElicitationRequest) (*mcp.ElicitationResult, error) {
		time.Sleep(150 * time.Millisecond)
		return &mcp.ElicitationResult{ElicitationResponse: mcp.ElicitationResponse{Action: mcp.ElicitationResponseActionAccept, Content: map[string]any{"shareAndSendEmails": true}}}, nil
	}}
	call, f := shareSession(t, client)
	out := planned(t, call, "")
	if out.Applied || !strings.Contains(out.Refusal, "did not answer in time") || f.Count("access_rule/actor/share") != 0 || len(f.Mailed()) != 0 {
		t.Fatalf("late accept: %+v, %d writes", out, f.Count("access_rule/actor/share"))
	}
}

// By default the host sends no owner e-mails: a share that would e-mail anyone is refused before
// any question or write, whatever the client can do; one that e-mails nobody is made.
func TestGraphShareApplyRefusesEmailsByDefault(t *testing.T) {
	const args = `"rootId":"g","userId":3,"privs":{"view":true}`
	ticked := answerWith(mcp.ElicitationResponseActionAccept, map[string]any{"shareAndSendEmails": true})
	for _, setting := range []string{"", "refuse", "yes"} {
		for name, client := range map[string]*shareClient{"can ask": {elicit: ticked}, "cannot ask": {}, "no session": nil} {
			call, f := shareHost(t, client, setting)
			out, failed := call("graph_share_plan", "{"+args+"}")
			if failed || !strings.Contains(out, "This server does not send such e-mails") || strings.Contains(out, `"confirmToken"`) {
				t.Fatalf("%q, %s: plan %s", setting, name, out)
			}
			// A token of a host that asks is of no use here.
			out, failed = call("graph_share_apply", "{"+args+`,"confirmToken":"1900000000.`+strings.Repeat("a", 64)+`"}`)
			var applied publicapi.GraphShareApplied
			if err := json.Unmarshal([]byte(out), &applied); failed || err != nil {
				t.Fatal(out, err)
			}
			want := `4 "Access changed" e-mail(s): 3 to Me (user 1), 1 to Dmitry (user 2). This server does not send such e-mails. A person can make the share in the Simulator UI, or the operator can allow shares the user confirms with SIMULATOR_AI_SHARE_EMAILS=ask`
			if applied.Applied || !strings.Contains(applied.Refusal, want) || f.Count("access_rule/actor/share") != 0 || len(f.Mailed()) != 0 || (client != nil && len(client.asked) != 0) {
				t.Errorf("%q, %s: %+v, %d writes", setting, name, applied.Refusal, f.Count("access_rule/actor/share"))
			}
		}
	}
	// Nobody to e-mail (the grantee's own graph, whole already): shared under the default too.
	for _, setting := range []string{"", "ask"} {
		call, f := shareHost(t, &shareClient{}, setting)
		f.Set(func(s *simfake.Server) {
			s.Put("free", "Ann's", 8, 3)
			s.Grant("free", 1, simfake.Privs{View: true, Modify: true})
		})
		const own = `"rootId":"free","userId":3,"privs":{"view":true}`
		out, failed := call("graph_share_plan", "{"+own+"}")
		var plan publicapi.GraphSharePlan
		if err := json.Unmarshal([]byte(out), &plan); failed || err != nil || plan.ConfirmToken == "" || plan.OwnerEmails.Total != 0 {
			t.Fatal(setting, out, err)
		}
		out, failed = call("graph_share_apply", fmt.Sprintf(`{%s,"confirmToken":%q}`, own, plan.ConfirmToken))
		if failed || !strings.Contains(out, `"applied":true`) || f.Count("access_rule/actor/share") != 1 || len(f.Mailed()) != 0 {
			t.Fatalf("%q: %s", setting, out)
		}
	}
}

// No argument stands in for the person's answer, and the tool is a write of console-full only.
func TestGraphShareApplyTool(t *testing.T) {
	call, f := shareSession(t, &shareClient{})
	const args = `"rootId":"g","userId":3,"privs":{"view":true}`
	token := planned(t, call, "").Plan.ConfirmToken
	for _, extra := range []string{`,"confirm":true`, `,"force":true`, `,"humanConfirmation":"accepted"`, `,"isNotify":false`, `,"privs":{"view":true,"execute":true}`} {
		if out, failed := call("graph_share_apply", fmt.Sprintf(`{%s,"confirmToken":%q%s}`, args, token, extra)); !failed {
			t.Errorf("%s was accepted: %s", extra, out)
		}
	}
	if out, failed := call("graph_share_apply", "{"+args+"}"); !failed {
		t.Errorf("an apply without a token was accepted: %s", out)
	}
	out, failed := call("graph_share_apply", "{"+args+`,"confirmToken":"1.x"}`)
	if failed || !strings.Contains(out, `"applied":false`) || !strings.Contains(out, "confirmToken") {
		t.Fatalf("stale token: %s", out)
	}
	if n := f.Count("access_rule/actor/share"); n != 0 {
		t.Fatalf("%d writes", n)
	}
	full := consoleTools(t, "console-full").ListTools()
	tool := full["graph_share_apply"]
	if tool == nil || consoleTools(t, "console").ListTools()["graph_share_apply"] != nil {
		t.Fatal("graph_share_apply belongs to console-full only")
	}
	if a := tool.Tool.Annotations; a.ReadOnlyHint == nil || *a.ReadOnlyHint || a.IdempotentHint == nil || *a.IdempotentHint || a.DestructiveHint == nil || !*a.DestructiveHint {
		t.Fatalf("annotations: %+v", a)
	}
	if groups := fmt.Sprint(tool.Tool.Meta.AdditionalFields[groupsMeta]); groups != "[people]" {
		t.Fatalf("groups: %s", groups)
	}
	schema, _ := json.Marshal(tool.Tool)
	for _, field := range []string{`"confirmToken"`, `"applied"`, `"refusal"`, `"humanConfirmation"`, `"coverage"`, `"timedOut"`} {
		if !strings.Contains(string(schema), field) {
			t.Errorf("schema lacks %s", field)
		}
	}
	// access_rules_save is left as it is: the same root can still be shared through it.
	if save := full["access_rules_save"]; save == nil || !strings.Contains(save.Tool.Description, "isRecursive") {
		t.Fatal("access_rules_save changed")
	}
}
