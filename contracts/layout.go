package contracts

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// LayoutSource is the projection of the public graph/layer/layout/* methods behind layer_layout and
// layer_layout_revert (sim-api CE-16489), made by cmd/gen-graph-contract -profile layout from the
// public OpenRPC of the sim-api revision layout-source.json pins.
//
//go:embed layout-openrpc.json
var LayoutSource []byte

// layoutMethod is the reviewed shape of one method: every param (accId is the host's) and every
// result field, sorted.
type layoutMethod struct {
	params, result []string
}

var layoutMethods = map[string]layoutMethod{
	"graph/layer/layout/plan": {[]string{"accId", "actorId", "algorithm", "arrange", "density", "fields", "groupBy", "scope"},
		[]string{"fixed", "groups", "moved", "moves", "planHash", "total"}},
	"graph/layer/layout/apply": {[]string{"accId", "actorId", "algorithm", "arrange", "density", "groupBy", "planHash", "scope"},
		[]string{"layoutId", "moved"}},
	"graph/layer/layout/revert": {[]string{"accId", "actorId", "layoutId"}, []string{"layoutId", "restored", "skipped"}},
}

// LayoutMethods are the projected method names, sorted.
func LayoutMethods() []string { return slices.Sorted(maps.Keys(layoutMethods)) }

// maxLayoutScope is scope.laIds' bound (the backend's max=20000 rule, which its JSON schema lacks).
const maxLayoutScope = 20000

// LayoutSchemas are the input schemas of layer_layout and layer_layout_revert, derived from the
// projection after checking it is the reviewed contract: exactly these public methods with the
// actors.management scope, params and result fields, the groupBy kinds and the scope bound.
func LayoutSchemas() (layout, revert json.RawMessage, err error) {
	var source struct {
		Methods []struct {
			Method
			Result struct {
				Schema struct {
					Properties map[string]any `json:"properties"`
				} `json:"schema"`
			} `json:"result"`
		} `json:"methods"`
	}
	if err = json.Unmarshal(LayoutSource, &source); err != nil {
		return nil, nil, err
	}
	if len(source.Methods) != len(layoutMethods) {
		return nil, nil, errors.New("unsupported layout contract")
	}
	params := map[string]map[string]map[string]any{}
	for _, m := range source.Methods {
		want, ok := layoutMethods[m.Name]
		if !ok || m.Audience != "public" || m.Scope != "actors.management" {
			return nil, nil, fmt.Errorf("layout contract drift: %s", m.Name)
		}
		byName := map[string]map[string]any{}
		for _, p := range m.Params {
			byName[p.Name] = p.Schema
		}
		if !slices.Equal(slices.Sorted(maps.Keys(byName)), want.params) {
			return nil, nil, fmt.Errorf("layout parameter drift: %s", m.Name)
		}
		if !slices.Equal(slices.Sorted(maps.Keys(m.Result.Schema.Properties)), want.result) {
			return nil, nil, fmt.Errorf("layout result drift: %s", m.Name)
		}
		params[m.Name] = byName
	}
	plan, apply := params["graph/layer/layout/plan"], params["graph/layer/layout/apply"]
	groupBy := withoutExtensions(plan["groupBy"]).(map[string]any)
	kind, _ := groupBy["properties"].(map[string]any)["kind"].(map[string]any)
	if kind == nil || fmt.Sprint(kind["enum"]) != "[form status field]" {
		return nil, nil, errors.New("layout groupBy drift")
	}
	// A misspelt formId or key would otherwise be dropped and group by something else.
	groupBy["additionalProperties"] = false
	density := withoutExtensions(plan["density"]).(map[string]any)
	if fmt.Sprint(density["enum"]) != "[compact comfortable]" {
		return nil, nil, errors.New("layout density drift")
	}
	// sim-api's param text gives the cells of an earlier grid; its method doc and
	// layoutgroups give compact 3×2 and comfortable 4×3.
	density["description"] = "Room per actor: compact (3×2 cells) or comfortable (4×3 cells)"
	scope, err := layoutScope(plan["scope"])
	if err != nil {
		return nil, nil, err
	}
	layout, err = json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "required": []string{"layerId", "groupBy"},
		"properties": map[string]any{
			"layerId":  layerIDSchema,
			"groupBy":  groupBy,
			"scope":    scope,
			"density":  compact(density, 0),
			"arrange":  compact(withoutExtensions(plan["arrange"]), 0),
			"planHash": compact(withoutExtensions(apply["planHash"]), 0),
			"apply": map[string]any{"type": "boolean",
				"description": "Write the layout (default false: a dry run that only plans). Needs planHash: writes exactly that plan"},
		}})
	if err != nil {
		return nil, nil, err
	}
	layoutID := withoutExtensions(params["graph/layer/layout/revert"]["layoutId"]).(map[string]any)
	if !slices.Contains(validationRules(params["graph/layer/layout/revert"]["layoutId"]), "uuid") {
		return nil, nil, errors.New("layout layoutId drift")
	}
	layoutID["pattern"] = "^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$"
	revert, err = json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "required": []string{"layerId", "layoutId"},
		"properties": map[string]any{"layerId": layerIDSchema, "layoutId": compact(layoutID, 0)}})
	return layout, revert, err
}

// layoutScope bounds scope.laIds as the backend's validation rules do.
func layoutScope(raw map[string]any) (map[string]any, error) {
	laIDs, _ := raw["properties"].(map[string]any)["laIds"].(map[string]any)
	if rules := validationRules(laIDs); !slices.Contains(rules, fmt.Sprintf("max=%d", maxLayoutScope)) || !slices.Contains(rules, "dive") {
		return nil, errors.New("layout scope drift")
	}
	description, _ := raw["description"].(string)
	return map[string]any{"type": "object", "additionalProperties": false, "required": []string{"laIds"}, "description": firstSentence(description),
		"properties": map[string]any{"laIds": map[string]any{"type": "array", "minItems": 1, "maxItems": maxLayoutScope, "uniqueItems": true,
			"items": map[string]any{"type": "integer", "minimum": 1}}}}, nil
}

func validationRules(schema map[string]any) []string {
	raw, _ := schema["x-validation-rules"].([]any)
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		if s, ok := r.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
