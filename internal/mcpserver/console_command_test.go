package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

func TestAIConsoleCommand(t *testing.T) {
	var sent []map[string]any
	reply := `"result":{"commandId":"cmd-1","command":"open","userId":2417,"dialogId":"dlg-1","openTabs":1,"pending":false}`
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID     string         `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil || q.Method != "ai/console/command" {
			t.Errorf("unexpected request %s %v", q.Method, err)
		}
		sent = append(sent, q.Params)
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,%s}`, q.ID, reply)
	}))
	defer backend.Close()
	client, err := publicapi.New(publicapi.Config{Origin: backend.URL, Workspace: "workspace", Authorization: "Bearer person", Profile: "console-full"})
	if err != nil {
		t.Fatal(err)
	}
	s := New(client)
	tool, ok := s.ListTools()["ai_console_command"]
	if !ok {
		t.Fatal("ai_console_command missing from console-full")
	}
	if a := tool.Tool.Annotations; a.ReadOnlyHint == nil || *a.ReadOnlyHint || a.DestructiveHint == nil || *a.DestructiveHint || a.IdempotentHint == nil || !*a.IdempotentHint {
		t.Fatal("ai_console_command is not annotated as an idempotent, non-destructive write")
	}
	call := func(args string) string {
		t.Helper()
		out, err := json.Marshal(s.HandleMessage(context.Background(), json.RawMessage(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ai_console_command","arguments":%s}}`, args))))
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	out := call(`{"parentActorId":"layer-1","command":"open","userId":2417}`)
	if strings.Contains(out, `"isError":true`) || !strings.Contains(out, `"dialogId":"dlg-1"`) {
		t.Fatal(out)
	}
	var envelope struct {
		Result struct {
			Structured any `json:"structuredContent"`
		} `json:"result"`
	}
	var schema any
	if err = json.Unmarshal([]byte(out), &envelope); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(tool.Tool.RawOutputSchema, &schema); err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	if err = compiler.AddResource("https://test.example/console-command", schema); err != nil {
		t.Fatal(err)
	}
	validator, err := compiler.Compile("https://test.example/console-command")
	if err != nil {
		t.Fatal(err)
	}
	if err = validator.Validate(envelope.Result.Structured); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0]["accId"] != "workspace" || sent[0]["parentActorId"] != "layer-1" || sent[0]["command"] != "open" || sent[0]["userId"] != float64(2417) {
		t.Fatalf("sent %v", sent)
	}
	for _, args := range []string{`{}`, `{"parentActorId":"layer-1"}`, `{"parentActorId":"layer-1","command":"focus"}`,
		`{"parentActorId":"layer-1","command":"open","accId":"other"}`, `{"parentActorId":"layer-1","command":"open","userId":0}`,
		`{"actorId":"layer-1","command":"open"}`, `null`} {
		if out := call(args); !strings.Contains(out, `"isError":true`) && !strings.Contains(out, `"error":`) {
			t.Fatal("invalid arguments accepted", args, out)
		}
	}
	if len(sent) != 1 {
		t.Fatal("refused arguments reached the backend")
	}
	for _, reason := range []string{"invalidParams", "accessDenied", "notAvailable"} {
		reply = fmt.Sprintf(`"error":{"code":-32602,"message":"refused","data":{"reason":%q}}`, reason)
		if out := call(`{"parentActorId":"sf-1","command":"close"}`); !strings.Contains(out, `"isError":true`) || !strings.Contains(out, "refused") {
			t.Fatal(reason, out)
		}
	}
}

// The plain console (an AI Console run's own catalog) and the non-console profiles have no remote control.
func TestAIConsoleCommandOnlyInConsoleFull(t *testing.T) {
	if _, ok := consoleTools(t, "console").ListTools()["ai_console_command"]; ok {
		t.Error("ai_console_command in the plain console catalog")
	}
	for _, profile := range []string{"read", "graph-read", "graph-create", "smart-forms", "reactions-read"} {
		c, err := publicapi.New(publicapi.Config{Origin: "http://127.0.0.1:1", Workspace: "ws", Profile: profile, APIKey: "k"})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := New(c).ListTools()["ai_console_command"]; ok {
			t.Errorf("ai_console_command in %s", profile)
		}
	}
}
