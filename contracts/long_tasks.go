package contracts

import (
	_ "embed"
	"encoding/json"
	"errors"
	"maps"
	"slices"
)

// LongTaskSource is the projection of the public ai/long_task/* methods behind the long_task_*
// tools (sim-api CE-16314), made by cmd/gen-graph-contract -profile long-tasks from the public
// OpenRPC of the sim-api revision long-tasks-source.json pins. LongTaskSchemas refuses a changed
// method set, scope, param, source kind or validation rule, and the client's tests compare its Go
// types with every level of the params and results.
//
//go:embed long-tasks-openrpc.json
var LongTaskSource []byte

// longTaskMethod is the reviewed shape of one method: its scope, every param (accId is the host's)
// and the required ones, sorted.
type longTaskMethod struct {
	scope            string
	params, required []string
}

// longTaskMethods are the public methods the plugin calls. confirm is not one: only the person's
// own session confirms a draft (a run token is refused), and count is the UI's. A kind is sim-api's
// (ai/long_task/kinds lists them, prepare refuses any other): the plugin names none.
var longTaskMethods = map[string]longTaskMethod{
	"ai/long_task/kinds":      {"actors.readonly", []string{"accId"}, []string{"accId"}},
	"ai/long_task/prepare":    {"actors.management", []string{"accId", "kind", "params", "sources", "target", "title"}, []string{"accId", "kind", "sources", "title"}},
	"ai/long_task/get":        {"actors.readonly", []string{"accId", "taskId", "with"}, []string{"accId", "taskId"}},
	"ai/long_task/list":       {"actors.readonly", []string{"accId", "limit", "offset", "status"}, []string{"accId"}},
	"ai/long_task/message":    {"actors.management", []string{"accId", "attachmentIds", "taskId", "text"}, []string{"accId", "taskId", "text"}},
	"ai/long_task/source/add": {"actors.management", []string{"accId", "sources", "taskId"}, []string{"accId", "sources", "taskId"}},
	"ai/long_task/cancel":     {"actors.management", []string{"accId", "taskId"}, []string{"accId", "taskId"}},
}

// longTaskWithheld are the param and the result field of a method the tools leave out on purpose. with
// ["kindResult"] asks ai/long_task/get for the kind's own result, up to 64 KiB: only the
// UI draws it (the flowchart audit's list), and an agent answers from the task's report, so it would
// just fill the context.
var longTaskWithheld = map[string]struct{ param, result string }{
	"ai/long_task/get": {"with", "kindResult"},
}

// LongTaskMethods are the projected method names, sorted.
func LongTaskMethods() []string { return slices.Sorted(maps.Keys(longTaskMethods)) }

// LongTaskSchema is one method's tool input schema (its params without accId) and its result
// schema, both without backend tags and what longTaskWithheld names; the client's Go input and
// result types must match them field for field at every level (publicapi
// TestLongTaskTypesMatchTheContract).
type LongTaskSchema struct {
	Input  json.RawMessage
	Result json.RawMessage
}

// LongTaskStatuses are a task's statuses (sim-api e_ai_longtask; its OpenRPC lists them only in the
// description). A list filters by them, or by "active" (queued, preparing, running, waiting_input:
// not completed) or "all", each alone.
var LongTaskStatuses = []string{"queued", "preparing", "running", "waiting_input", "completed", "failed", "canceled", "expired"}

// LongTaskSourceKinds are the raw source kinds prepare and source/add take, in the projection's order.
var LongTaskSourceKinds = []string{"text", "url", "attachment"}

// LongTaskTargetModes are what a task may write into (prepare's target.mode), in the projection's
// order: a new layer from one of the kind's templates, a new empty layer, a named layer, no layer.
// Which of them a kind takes is its targets in ai/long_task/kinds.
var LongTaskTargetModes = []string{"template", "scratch", "layer", "none"}

// LongTaskSchemas derives the long_task_* input schemas from the projection after checking it is
// the reviewed contract: exactly these public methods, scopes, params and required params, and the
// validation rules behind the bounds narrowLongTaskParam adds. prepare's params (CE-16514) are the
// answers to the kind's typed clarify questions: sim-api bounds them to 8 KiB and checks them against
// the kind's manifest, so the tool schema gives only the shape of an answer.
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
			if p.Name != "accId" && p.Name != longTaskWithheld[m.Name].param {
				schema := withoutExtensions(p.Schema).(map[string]any)
				if err := narrowLongTaskParam(p.Name, p.Schema, schema); err != nil {
					return nil, errors.New("long task " + p.Name + " drift (" + m.Name + "): " + err.Error())
				}
				props[p.Name] = schema
			}
		}
		slices.Sort(names)
		slices.Sort(required)
		if !slices.Equal(names, want.params) || !slices.Equal(required, want.required) {
			return nil, errors.New("long task parameter drift: " + m.Name)
		}
		input, err := json.Marshal(map[string]any{"type": "object", "additionalProperties": false,
			"required": slices.DeleteFunc(required, func(n string) bool { return n == "accId" }), "properties": props})
		if err != nil {
			return nil, err
		}
		if props, _ := m.Result.Schema["properties"].(map[string]any); m.Result.Schema["type"] != "object" || len(props) == 0 {
			return nil, errors.New("long task result drift: " + m.Name)
		}
		if withheld := longTaskWithheld[m.Name].result; withheld != "" {
			props, _ := m.Result.Schema["properties"].(map[string]any)
			if props[withheld] == nil {
				return nil, errors.New("long task result drift: " + m.Name + " has no " + withheld)
			}
			delete(props, withheld)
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

// narrowLongTaskParam gives a tool param the bounds sim-api enforces only in its validation rules
// (the OpenRPC schema leaves them out), after checking the rule is still there, and the plugin's
// own bounds on ids. raw is the param schema with its x-validation-rules, schema its copy without.
func narrowLongTaskParam(name string, raw, schema map[string]any) error {
	switch name {
	case "taskId":
		if schema["type"] != "string" {
			return errors.New("not a string id")
		}
		schema["minLength"], schema["maxLength"] = 1, 255
	case "kind":
		if schema["type"] != "string" || !hasRule(raw, "min=1") {
			return errors.New("not a non-empty string")
		}
		schema["minLength"], schema["maxLength"] = 1, 64
	case "target":
		return narrowLongTaskTarget(raw, schema)
	case "params":
		// The answers to the kind's typed clarify questions, by id: the kind's manifest says which keys
		// (sim-api checks them); every answer is a string, a bool or distinct option ids.
		if schema["type"] != "object" || schema["properties"] != nil {
			return errors.New("not an open object of answers")
		}
		schema["propertyNames"] = map[string]any{"minLength": 1, "not": map[string]any{"enum": []string{"sources", "target"}}}
		schema["additionalProperties"] = map[string]any{"anyOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "boolean"},
			map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "uniqueItems": true}}}
	case "sources":
		item, _ := schema["items"].(map[string]any)
		itemProps, _ := item["properties"].(map[string]any)
		kind, _ := itemProps["kind"].(map[string]any)
		enum, _ := kind["enum"].([]any)
		if schema["type"] != "array" || !hasRule(raw, "max=50") || !slices.EqualFunc(enum, LongTaskSourceKinds, func(a any, b string) bool { return a == b }) ||
			len(enum) != len(LongTaskSourceKinds) || !slices.Equal(slices.Sorted(maps.Keys(itemProps)), []string{"attachmentId", "kind", "text", "url"}) {
			return errors.New("sources are not 1..50 of {kind, text, url, attachmentId}")
		}
		schema["minItems"], schema["maxItems"] = 1, 50
		item["additionalProperties"] = false
	case "attachmentIds":
		item, _ := schema["items"].(map[string]any)
		if schema["type"] != "array" || item["type"] != "integer" || !hasRule(raw, "max=20") || !hasRule(raw, "min=1") {
			return errors.New("not at most 20 positive integer ids")
		}
		schema["maxItems"] = 20
		item["minimum"] = 1
	case "status":
		item, _ := schema["items"].(map[string]any)
		if schema["type"] != "array" || item["type"] != "string" {
			return errors.New("not a list of strings")
		}
		schema["minItems"], schema["maxItems"], schema["uniqueItems"] = 1, len(LongTaskStatuses), true
		item["enum"] = append([]string{"active", "all"}, LongTaskStatuses...)
	}
	return nil
}

// narrowLongTaskTarget checks target is {mode, template?, layerId?} with the modes LongTaskTargetModes
// names and the bounds sim-api enforces, and closes it to those fields. Which field goes with which
// mode (layerId only with layer, template only with template) is the client's check.
func narrowLongTaskTarget(raw, schema map[string]any) error {
	props, _ := schema["properties"].(map[string]any)
	rawProps, _ := raw["properties"].(map[string]any)
	mode, _ := props["mode"].(map[string]any)
	enum, _ := mode["enum"].([]any)
	required, _ := schema["required"].([]any)
	if schema["type"] != "object" || !slices.Equal(slices.Sorted(maps.Keys(props)), []string{"layerId", "mode", "template"}) ||
		len(enum) != len(LongTaskTargetModes) || !slices.EqualFunc(enum, LongTaskTargetModes, func(a any, b string) bool { return a == b }) ||
		!slices.Equal(required, []any{"mode"}) {
		return errors.New("target is not {mode: template|scratch|layer|none, template?, layerId?}")
	}
	for name, limit := range map[string]string{"layerId": "max=64", "template": "max=128"} {
		field, _ := props[name].(map[string]any)
		rawField, _ := rawProps[name].(map[string]any)
		if field["type"] != "string" || !hasRule(rawField, limit) {
			return errors.New("target." + name + " is not a string of " + limit)
		}
		field["minLength"] = 1
	}
	schema["additionalProperties"] = false
	return nil
}

func hasRule(schema map[string]any, rule string) bool {
	rules, _ := schema["x-validation-rules"].([]any)
	return slices.Contains(rules, any(rule))
}
