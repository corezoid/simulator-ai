package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

// modelBytes is what of a listed tool rides in the model context: its name, description and params.
func modelBytes(t *testing.T, tool mcp.Tool) int {
	t.Helper()
	b, err := json.Marshal(map[string]any{"name": tool.Name, "description": tool.Description, "input_schema": tool.RawInputSchema})
	if err != nil {
		t.Fatal(err)
	}
	return len(b)
}

// The budgets of the largest groups, in KiB of model context: raise one only for a capability worth
// its tokens in every model call of the group (about 0.42 token a byte).
func TestListViewBudgets(t *testing.T) {
	tools := consoleTools(t, "console-full").ListTools()
	for group, budget := range map[string]float64{"core": 29, "graph": 40, "finance_setup": 35, "finance": 26} {
		full, view := 0, 0
		for _, name := range consoleGroups[group] {
			full += modelBytes(t, tools[name].Tool)
			view += modelBytes(t, listed(tools[name].Tool))
		}
		t.Logf("%s %.1f -> %.1f KiB", group, float64(full)/1024, float64(view)/1024)
		if got := float64(view) / 1024; got > budget {
			t.Errorf("group %s is %.1f KiB of model context, budget %.0f", group, got, budget)
		}
	}
}

// Every text of listTerse and every path of listHidden still meets a pinned schema, and a required
// param is never hidden.
func TestListViewTextsAreUsed(t *testing.T) {
	tools := consoleTools(t, "console-full").ListTools()
	var all strings.Builder
	for _, tool := range tools {
		var schema any
		if json.Unmarshal(tool.Tool.RawInputSchema, &schema) == nil {
			collectDescriptions(schema, &all)
		}
	}
	for text := range listTerse {
		if !strings.Contains(all.String(), "\n"+text+"\n") {
			t.Errorf("no param is described as %q any more", text)
		}
	}
	for name, paths := range listHidden {
		for _, path := range paths {
			if !hasParam(t, tools[name].Tool, path) {
				t.Errorf("%s has no param %s to hide", name, path)
			}
			if hasParam(t, listed(tools[name].Tool), path) {
				t.Errorf("%s still lists %s", name, path)
			}
		}
	}
}

func collectDescriptions(v any, out *strings.Builder) {
	switch v := v.(type) {
	case map[string]any:
		if d, ok := v["description"].(string); ok {
			out.WriteString("\n" + d + "\n")
		}
		for _, inner := range v {
			collectDescriptions(inner, out)
		}
	case []any:
		for _, inner := range v {
			collectDescriptions(inner, out)
		}
	}
}

func hasParam(t *testing.T, tool mcp.Tool, path string) bool {
	t.Helper()
	var schema map[string]any
	if err := json.Unmarshal(tool.RawInputSchema, &schema); err != nil {
		t.Fatal(tool.Name, err)
	}
	for _, key := range strings.Split(path, ".") {
		if items, ok := schema["items"].(map[string]any); ok {
			schema = items
		}
		props, _ := schema["properties"].(map[string]any)
		next, ok := props[key].(map[string]any)
		if !ok {
			return false
		}
		schema = next
	}
	return true
}

// The list is a view: params, types, enums and required stay, a param named description too, and the
// registered tool keeps its full schema for validation.
func TestListViewKeepsTheContract(t *testing.T) {
	for name, tool := range consoleTools(t, "console-full").ListTools() {
		if tool.Tool.RawInputSchema == nil {
			continue
		}
		before := string(tool.Tool.RawInputSchema)
		view := listed(tool.Tool)
		if string(tool.Tool.RawInputSchema) != before {
			t.Fatalf("%s: the registered schema changed", name)
		}
		var full, short map[string]any
		if json.Unmarshal([]byte(before), &full) != nil || json.Unmarshal(view.RawInputSchema, &short) != nil {
			t.Fatalf("%s: schema is not an object", name)
		}
		sameContract(t, name, "", full, short)
		if view.Description == "" || strings.Contains(view.Description, " Public ") && methodSuffix.MatchString(view.Description) {
			t.Errorf("%s: description %q", name, view.Description)
		}
	}
}

// The limits only the validator's rules carry are listed as keywords, and the param that picks the
// date column of a count stays.
func TestListViewKeepsArrayRules(t *testing.T) {
	tools := consoleTools(t, "console-full").ListTools()
	prop := func(tool, param string) map[string]any {
		var schema struct {
			Properties map[string]map[string]any `json:"properties"`
		}
		if err := json.Unmarshal(listed(tools[tool].Tool).RawInputSchema, &schema); err != nil {
			t.Fatal(err)
		}
		return schema.Properties[param]
	}
	if got := prop("transfers_filter_count", "actorIds")["maxItems"]; got != float64(100) {
		t.Errorf("transfers_filter_count.actorIds maxItems %v, want 100", got)
	}
	if prop("transactions_filter_count", "orderBy") == nil {
		t.Error("transactions_filter_count hides orderBy, which picks the column from and to bound")
	}
	items, _ := prop("trigger_calls_count", "eventType")["items"].(map[string]any)
	if values, _ := items["enum"].([]any); len(values) == 0 {
		t.Errorf("trigger_calls_count.eventType lists no values: %v", items)
	}
}

func sameContract(t *testing.T, tool, at string, full, short map[string]any) {
	t.Helper()
	for _, key := range []string{"type", "enum", "required", "const", "pattern", "additionalProperties", "maxItems", "maximum"} {
		if full[key] == nil && (key == "maxItems" || key == "enum") {
			continue // the list may add what only the validator's rules said (TestListViewKeepsArrayRules)
		}
		if _, nested := full[key].(map[string]any); nested {
			continue
		}
		a, _ := json.Marshal(full[key])
		b, _ := json.Marshal(short[key])
		if string(a) != string(b) {
			t.Errorf("%s%s: %s %s became %s", tool, at, key, a, b)
		}
	}
	hidden := map[string]bool{}
	for _, p := range listHidden[tool] {
		hidden["."+p] = true
	}
	fullProps, _ := full["properties"].(map[string]any)
	shortProps, _ := short["properties"].(map[string]any)
	for key, v := range fullProps {
		path := at + "." + key
		inner, ok := shortProps[key].(map[string]any)
		if !ok {
			if !hidden[path] {
				t.Errorf("%s: %s is not listed", tool, path)
			}
			continue
		}
		if f, ok := v.(map[string]any); ok {
			sameContract(t, tool, path, f, inner)
		}
	}
	if f, ok := full["items"].(map[string]any); ok {
		s, _ := short["items"].(map[string]any)
		sameContract(t, tool, at, f, s)
	}
}

// tools/list answers the view, while a call with a param the list does not show still passes
// validation.
func TestListViewOverTheProtocol(t *testing.T) {
	s := consoleTools(t, "console-full")
	send := func(body string) string {
		out, err := json.Marshal(s.HandleMessage(t.Context(), json.RawMessage(`{"jsonrpc":"2.0","id":1,`+body+`}`)))
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	list := send(`"method":"tools/list"`)
	if strings.Contains(list, "x-validation-rules") {
		t.Error("tools/list shows x-validation-rules")
	}
	answer := send(`"method":"tools/call","params":{"name":"transfers_filter_count","arguments":{"limit":5}}`)
	if strings.Contains(answer, "additional propert") || strings.Contains(answer, "input schema") {
		t.Errorf("a param that is not listed was refused: %.300s", answer)
	}
	refused := send(`"method":"tools/call","params":{"name":"transfers_filter_count","arguments":{"limit":0}}`)
	if refused == answer || !strings.Contains(refused, "limit") {
		t.Errorf("the full schema no longer validates a call: %.300s", refused)
	}
}
