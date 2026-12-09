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
	"github.com/mark3labs/mcp-go/server"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// The layer analysis reads are where the collapse reads are: console-full and graph-read, read-only
// and in graph_extra; neither the plain console nor graph-create grows them.
func TestLayerFilterCatalog(t *testing.T) {
	for _, profile := range []string{"console-full", "graph-read"} {
		tools := consoleTools(t, profile).ListTools()
		for _, name := range []string{"layer_histogram_get", "layer_filter_match"} {
			tool := tools[name]
			if tool == nil {
				t.Fatalf("%s lacks %s", profile, name)
			}
			if a := tool.Tool.Annotations; !*a.ReadOnlyHint || *a.DestructiveHint || !*a.IdempotentHint {
				t.Errorf("%s annotations %+v", name, a)
			}
			if profile == "console-full" && !strings.Contains(strings.Join(toolGroups[name], ","), "graph_extra") {
				t.Errorf("%s not in graph_extra", name)
			}
		}
	}
	for _, profile := range []string{"console", "graph-create"} {
		if consoleTools(t, profile).ListTools()["layer_histogram_get"] != nil {
			t.Errorf("%s grew the layer analysis tools", profile)
		}
	}
}

// layerFilterBackend answers every call with reply and records what was sent.
func layerFilterBackend(t *testing.T, reply string) (*server.MCPServer, *[]map[string]any, *[]string) {
	t.Helper()
	var sent []map[string]any
	var methods []string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID     string         `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
		}
		sent, methods = append(sent, q.Params), append(methods, q.Method)
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,%s}`, q.ID, reply)
	}))
	t.Cleanup(backend.Close)
	client, err := publicapi.New(publicapi.Config{Origin: backend.URL, Workspace: "workspace", APIKey: "fixture", Profile: "graph-read"})
	if err != nil {
		t.Fatal(err)
	}
	return New(client), &sent, &methods
}

// callTool calls name and returns its structured content (or fails on a tool error), validated
// against the tool's output schema.
func callLayerTool(t *testing.T, s *server.MCPServer, name, args string) map[string]any {
	t.Helper()
	raw, err := json.Marshal(s.HandleMessage(context.Background(), json.RawMessage(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args))))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Result struct {
			IsError    bool           `json:"isError"`
			Structured map[string]any `json:"structuredContent"`
		} `json:"result"`
	}
	if err = json.Unmarshal(raw, &envelope); err != nil || envelope.Result.IsError || envelope.Result.Structured == nil {
		t.Fatalf("%s: %s", name, raw)
	}
	var schema any
	if err = json.Unmarshal(s.ListTools()[name].Tool.RawOutputSchema, &schema); err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err = c.AddResource("https://test.example/"+name, schema); err != nil {
		t.Fatal(err)
	}
	v, err := c.Compile("https://test.example/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err = v.Validate(any(envelope.Result.Structured)); err != nil {
		t.Fatal(err)
	}
	return envelope.Result.Structured
}

func TestLayerHistogramGet(t *testing.T) {
	values := make([]string, 60)
	for i := range values {
		values[i] = fmt.Sprintf(`{"key":"opt%d","count":%d,"matched":0}`, i, 60-i)
	}
	reply := `"result":{"total":9,"matched":4,"facets":[` +
		`{"facet":"form","count":9,"values":[{"key":"7","title":"Task","color":"#2a7de1","count":9,"matched":4}]},` +
		`{"facet":"field","formId":7,"fieldId":"kind","class":"values","count":60,"values":[` + strings.Join(values, ",") + `]}]}`
	s, sent, methods := layerFilterBackend(t, reply)
	out := callLayerTool(t, s, "layer_histogram_get", `{"layerId":"L","facets":[{"facet":"form"},{"facet":"field","formId":7,"fieldId":"kind"}],`+
		`"filter":{"statuses":["none"],"fields":[{"formId":7,"fieldId":"score","kind":"range","min":10}]},"timeZoneOffset":-180}`)
	if (*methods)[0] != "graph/layer/histogram/get" {
		t.Fatal(*methods)
	}
	params := (*sent)[0]
	if params["accId"] != "workspace" || params["actorId"] != "L" || params["layerId"] != nil || params["timeZoneOffset"] != float64(-180) {
		t.Fatalf("params %v", params)
	}
	if f := params["filter"].(map[string]any)["fields"].([]any)[0].(map[string]any); f["min"] != float64(10) || f["max"] != nil {
		t.Fatalf("condition %v", f)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "color") || out["layerId"] != "L" || out["matched"] != float64(4) {
		t.Fatalf("projection %s", raw)
	}
	field := out["facets"].([]any)[1].(map[string]any)
	if len(field["values"].([]any)) != 50 || field["moreValues"] != float64(10) {
		t.Fatalf("values bound: %d, moreValues %v", len(field["values"].([]any)), field["moreValues"])
	}
}

func TestLayerFilterMatch(t *testing.T) {
	ids := make([]string, 600)
	for i := range ids {
		ids[i] = fmt.Sprint(i + 1)
	}
	s, sent, methods := layerFilterBackend(t, `"result":{"mode":"fail","laIds":[`+strings.Join(ids, ",")+`],"maxLaId":900}`)
	out := callLayerTool(t, s, "layer_filter_match", `{"layerId":"L","fields":[{"formId":7,"fieldId":"done","kind":"values","values":["true"]}]}`)
	if (*methods)[0] != "graph/layer/filter/match" || (*sent)[0]["accId"] != "workspace" || (*sent)[0]["actorId"] != "L" {
		t.Fatal(*methods, *sent)
	}
	if out["mode"] != "fail" || out["count"] != float64(600) || len(out["laIds"].([]any)) != 500 || out["truncated"] != true || out["maxLaId"] != nil {
		t.Fatalf("projection %v", out)
	}
}

// Bad arguments are refused before any request: a backend name, an unknown condition kind.
func TestLayerFilterRefusesBadArguments(t *testing.T) {
	s, _, methods := layerFilterBackend(t, `"result":{}`)
	for name, args := range map[string]string{
		"layer_histogram_get": `{"layerId":"L","facets":[{"facet":"form"}],"accId":"other"}`,
		"layer_filter_match":  `{"layerId":"L","fields":[{"formId":7,"fieldId":"x","kind":"like"}]}`,
	} {
		raw, _ := json.Marshal(s.HandleMessage(context.Background(), json.RawMessage(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args))))
		if !strings.Contains(string(raw), `"isError":true`) && !strings.Contains(string(raw), `"error"`) {
			t.Errorf("%s accepted %s: %s", name, args, raw)
		}
	}
	if len(*methods) != 0 {
		t.Fatalf("requests sent: %v", *methods)
	}
}
