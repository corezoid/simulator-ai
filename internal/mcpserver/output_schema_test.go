package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/corezoid/simulator-ai/internal/publicapi"
)

// MCP clients that validate output schemas (the Python SDK in Hermes) refuse a result that is not
// isError and has no structuredContent, for any tool with an outputSchema ("has an output schema but
// did not return structured content"). Every tool of every console catalog, called with the
// smallest arguments its input schema allows and with arguments it must refuse, against a backend
// that answers each method with an empty result or a refusal, answers isError or structured
// content: never bare text.
func TestEveryOutputSchemaToolAnswersStructuredOrError(t *testing.T) {
	for _, answer := range []string{`"result":{}`, `"result":{"list":[]}`,
		`"error":{"code":-32602,"message":"refused","data":{"reason":"invalidParams"}}`} {
		backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var q struct {
				ID json.RawMessage `json:"id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&q)
			if len(q.ID) == 0 {
				q.ID = json.RawMessage(`"0"`)
			}
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,%s}`, q.ID, answer)
		}))
		client, err := publicapi.New(publicapi.Config{Origin: backend.URL, Workspace: "ws", Authorization: "Simulator run", Profile: "console-full"})
		if err != nil {
			t.Fatal(err)
		}
		s := New(client)
		tools := s.ListTools()
		names := make([]string, 0, len(tools))
		for name := range tools {
			names = append(names, name)
		}
		sort.Strings(names)
		checked := map[string]bool{}
		for _, name := range names {
			tool := tools[name].Tool
			raw := tool.RawOutputSchema
			if raw == nil && tool.OutputSchema.Type == "" {
				continue
			}
			var input map[string]any
			schema := tool.RawInputSchema
			if schema == nil {
				schema, _ = json.Marshal(tool.InputSchema)
			}
			if err = json.Unmarshal(schema, &input); err != nil {
				t.Fatal(name, err)
			}
			minimal, _ := json.Marshal(smallest(input))
			for _, args := range []string{string(minimal), `{}`, `{"unexpected":true}`} {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				out, _ := json.Marshal(s.HandleMessage(ctx, json.RawMessage(fmt.Sprintf(
					`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args))))
				cancel()
				var envelope struct {
					Error  json.RawMessage `json:"error"`
					Result struct {
						IsError    bool            `json:"isError"`
						Structured json.RawMessage `json:"structuredContent"`
					} `json:"result"`
				}
				if err = json.Unmarshal(out, &envelope); err != nil {
					t.Fatal(name, err)
				}
				if envelope.Error == nil && !envelope.Result.IsError && (len(envelope.Result.Structured) == 0 || string(envelope.Result.Structured) == "null") {
					t.Errorf("%s %s (backend %s): a result without isError and without structuredContent: %.300s", name, args, answer[:12], out)
				}
			}
			checked[name] = true
		}
		backend.Close()
		if len(checked) < 60 || !checked["hole_close"] || !checked["edge_hole_close"] || !checked["long_task_prepare"] {
			t.Fatalf("only %d tools with an output schema checked", len(checked))
		}
	}
}

// smallest is the smallest value a JSON schema accepts, for the shapes the catalog uses: required
// properties only, the first enum value or oneOf branch, the lowest bounds.
func smallest(schema map[string]any) any {
	if enum, ok := schema["enum"].([]any); ok && len(enum) > 0 {
		return enum[0]
	}
	if one, ok := schema["oneOf"].([]any); ok && len(one) > 0 {
		first, _ := one[0].(map[string]any)
		return smallest(first)
	}
	typ, _ := schema["type"].(string)
	if types, ok := schema["type"].([]any); ok && len(types) > 0 {
		typ, _ = types[0].(string)
	}
	switch typ {
	case "object":
		out := map[string]any{}
		props, _ := schema["properties"].(map[string]any)
		required, _ := schema["required"].([]any)
		for _, r := range required {
			name, _ := r.(string)
			sub, _ := props[name].(map[string]any)
			out[name] = smallest(sub)
		}
		return out
	case "array":
		n, _ := schema["minItems"].(float64)
		item, _ := schema["items"].(map[string]any)
		out := make([]any, int(n))
		for i := range out {
			out[i] = smallest(item)
		}
		return out
	case "integer", "number":
		if min, ok := schema["minimum"].(float64); ok {
			return min
		}
		return 1
	case "boolean":
		return false
	case "string":
		n, _ := schema["minLength"].(float64)
		return strings.Repeat("x", max(int(n), 1))
	}
	return map[string]any{}
}
