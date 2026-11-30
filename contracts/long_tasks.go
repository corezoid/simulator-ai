package contracts

import (
	_ "embed"
	"encoding/json"
	"errors"
	"maps"
	"slices"
)

// LongTaskSource is the projection of the public ai/long_task/* methods behind the long_task_*
// tools (sim-api CE-16314). long-tasks-source.json says where it comes from: until sim-api
// publishes these methods it is written from the contract in sim-api docs/briefs/ai-long-tasks.md
// (revision "pending"); cmd/gen-graph-contract -profile long-tasks replaces it with the reviewed
// OpenRPC projection; LongTaskSchemas then refuses a changed method set, scope, param or source
// kind, and the client's tests compare its Go types with every level of the params and results.
//
//go:embed long-tasks-openrpc.json
var LongTaskSource []byte

// LongTaskKinds are the long task kinds this plugin teaches (long_task_kinds): prepare refuses any
// other, so a kind sim-api adds reaches the agent only with its description here.
var LongTaskKinds = []string{"migration"}

// longTaskMethod is the reviewed shape of one method: its scope, every param (accId is the host's)
// and the required ones, sorted.
type longTaskMethod struct {
	scope            string
	params, required []string
}

// longTaskMethods are the public methods the plugin calls. confirm is not one: only the person's
// own session confirms a draft (a run token is refused), and count is the UI's.
var longTaskMethods = map[string]longTaskMethod{
	"ai/long_task/prepare":    {"actors.management", []string{"accId", "kind", "layerId", "sources", "title"}, []string{"accId", "kind", "sources", "title"}},
	"ai/long_task/get":        {"actors.readonly", []string{"accId", "taskId"}, []string{"accId", "taskId"}},
	"ai/long_task/list":       {"actors.readonly", []string{"accId", "limit", "offset", "status"}, []string{"accId"}},
	"ai/long_task/message":    {"actors.management", []string{"accId", "attachmentIds", "taskId", "text"}, []string{"accId", "taskId", "text"}},
	"ai/long_task/source/add": {"actors.management", []string{"accId", "sources", "taskId"}, []string{"accId", "sources", "taskId"}},
	"ai/long_task/cancel":     {"actors.management", []string{"accId", "taskId"}, []string{"accId", "taskId"}},
}

// LongTaskMethods are the projected method names, sorted.
func LongTaskMethods() []string { return slices.Sorted(maps.Keys(longTaskMethods)) }

// LongTaskSchema is one method's tool input schema (its params without accId) and its result
// schema, both without backend tags; the client's Go input and result types must match them field
// for field at every level (publicapi TestLongTaskTypesMatchTheContract).
type LongTaskSchema struct {
	Input  json.RawMessage
	Result json.RawMessage
}

// LongTaskSourceKinds are the raw source kinds prepare and source/add take, in the projection's order.
var LongTaskSourceKinds = []string{"text", "url", "attachment"}

// LongTaskSchemas derives the long_task_* input schemas from the projection after checking it is
// the reviewed contract: exactly these public methods, scopes, params and required params.
func LongTaskSchemas() (map[string]LongTaskSchema, error) {
	var source struct {
		Methods []struct {
			Method
			Result struct {
				Schema map[string]any `json:"schema"`
			} `json:"result"`
		} `json:"methods"`
	}
	if err := json.Unmarshal(LongTaskSource, &source); err != nil {
		return nil, err
	}
	out := map[string]LongTaskSchema{}
	for _, m := range source.Methods {
		want, ok := longTaskMethods[m.Name]
		if !ok || m.Audience != "public" || m.Scope != want.scope {
			return nil, errors.New("long task contract drift: " + m.Name)
		}
		if _, dup := out[m.Name]; dup {
			return nil, errors.New("long task contract repeats " + m.Name)
		}
		props := map[string]any{}
		var names, required []string
		for _, p := range m.Params {
			names = append(names, p.Name)
			if p.Required {
				required = append(required, p.Name)
			}
			if p.Name != "accId" {
				props[p.Name] = withoutExtensions(p.Schema)
			}
		}
		slices.Sort(names)
		slices.Sort(required)
		if !slices.Equal(names, want.params) || !slices.Equal(required, want.required) {
			return nil, errors.New("long task parameter drift: " + m.Name)
		}
		if m.Name == "ai/long_task/prepare" {
			kind, _ := props["kind"].(map[string]any)
			if kind["type"] != "string" {
				return nil, errors.New("long task kind drift")
			}
			kind["enum"] = LongTaskKinds
		}
		if sources, ok := props["sources"].(map[string]any); ok {
			item, _ := sources["items"].(map[string]any)
			itemProps, _ := item["properties"].(map[string]any)
			kind, _ := itemProps["kind"].(map[string]any)
			enum, _ := kind["enum"].([]any)
			if len(enum) != len(LongTaskSourceKinds) || !slices.EqualFunc(enum, LongTaskSourceKinds, func(a any, b string) bool { return a == b }) {
				return nil, errors.New("long task source kind drift: " + m.Name)
			}
		}
		input, err := json.Marshal(map[string]any{"type": "object", "additionalProperties": false,
			"required": slices.DeleteFunc(required, func(n string) bool { return n == "accId" }), "properties": props})
		if err != nil {
			return nil, err
		}
		if props, _ := m.Result.Schema["properties"].(map[string]any); m.Result.Schema["type"] != "object" || len(props) == 0 {
			return nil, errors.New("long task result drift: " + m.Name)
		}
		result, err := json.Marshal(withoutExtensions(m.Result.Schema))
		if err != nil {
			return nil, err
		}
		out[m.Name] = LongTaskSchema{Input: input, Result: result}
	}
	if len(out) != len(longTaskMethods) {
		return nil, errors.New("long task contract lacks a method")
	}
	return out, nil
}
