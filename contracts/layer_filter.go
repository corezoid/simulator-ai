package contracts

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// LayerFilterSource is the generated projection of the reviewed public layer analysis descriptors
// (sim-api CE-16488); layer-filter-source.json pins the sim-api revision it was projected from.
//
//go:embed layer-filter-openrpc.json
var LayerFilterSource []byte

const (
	layerHistogramMethod = "graph/layer/histogram/get"
	layerMatchMethod     = "graph/layer/filter/match"
)

// layerFilterParams is the exact param set of each method this plugin was reviewed against.
var layerFilterParams = map[string][]string{
	layerHistogramMethod: {"accId", "actorId", "facets", "filter", "timeZoneOffset"},
	layerMatchMethod:     {"accId", "actorId", "fields"},
}

// layerFilterResults is the exact result field set of each method the tools project.
var layerFilterResults = map[string][]string{
	layerHistogramMethod: {"facets", "matched", "total"},
	layerMatchMethod:     {"laIds", "maxLaId", "mode"},
}

// The bounds sim-api validates (x-validation-rules) that the tool schemas restate as JSON Schema,
// so a host rejects an oversized call before it leaves the process.
const (
	maxHistogramFacets = 16
	maxFieldConditions = 8
	maxConditionValues = 100
)

// LayerFilterMethods are the methods the projection must hold, sorted.
func LayerFilterMethods() []string { return slices.Sorted(maps.Keys(layerFilterParams)) }

// LayerFilterSchemas are the input schemas of layer_histogram_get and layer_filter_match, derived
// from the projection after checking it is the reviewed contract. The layer is layerId (the backend's
// actorId); the workspace is host configuration, so accId is never a tool argument.
func LayerFilterSchemas() (histogram, match json.RawMessage, err error) {
	params, err := layerFilterContract()
	if err != nil {
		return nil, nil, err
	}
	h := params[layerHistogramMethod]
	facets, err := boundedArray(h["facets"], 1, maxHistogramFacets)
	if err != nil {
		return nil, nil, err
	}
	filter, ok := h["filter"].(map[string]any)
	if !ok || filter["type"] != "object" {
		return nil, nil, errors.New("layer histogram filter drift")
	}
	filterProps, _ := filter["properties"].(map[string]any)
	wantFilter := []string{"changed", "created", "fields", "forms", "placed", "statuses"}
	if !slices.Equal(slices.Sorted(maps.Keys(filterProps)), wantFilter) {
		return nil, nil, errors.New("layer histogram filter fields drift")
	}
	conditions, err := fieldConditions(filterProps["fields"], 0)
	if err != nil {
		return nil, nil, err
	}
	filterProps["fields"] = conditions
	filter["additionalProperties"] = false
	tz, ok := h["timeZoneOffset"].(map[string]any)
	if !ok || tz["minimum"] != float64(-840) || tz["maximum"] != float64(720) {
		return nil, nil, errors.New("layer histogram timeZoneOffset drift")
	}
	histogram, err = json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "required": []string{"layerId", "facets"},
		"properties": map[string]any{"layerId": layerIDSchema, "facets": compact(facets, 1), "filter": compact(filter, 1), "timeZoneOffset": tz}})
	if err != nil {
		return nil, nil, err
	}
	fields, err := fieldConditions(params[layerMatchMethod]["fields"], 1)
	if err != nil {
		return nil, nil, err
	}
	match, err = json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "required": []string{"layerId", "fields"},
		"properties": map[string]any{"layerId": layerIDSchema, "fields": compact(fields, 1)}})
	return histogram, match, err
}

// layerFilterContract checks the projection against the reviewed methods, scopes, params and result
// fields, and returns each method's param schemas by name, without x- extensions.
func layerFilterContract() (map[string]map[string]any, error) {
	var source struct {
		Methods []struct {
			Method
			Result struct {
				Schema map[string]any `json:"schema"`
			} `json:"result"`
		} `json:"methods"`
	}
	if err := json.Unmarshal(LayerFilterSource, &source); err != nil {
		return nil, err
	}
	if len(source.Methods) != len(layerFilterParams) {
		return nil, errors.New("unsupported layer filter contract")
	}
	params := map[string]map[string]any{}
	for _, m := range source.Methods {
		want, ok := layerFilterParams[m.Name]
		if !ok || m.Audience != "public" || m.Scope != "actors.readonly" || params[m.Name] != nil {
			return nil, fmt.Errorf("layer filter contract drift: %s", m.Name)
		}
		byName := map[string]any{}
		for _, p := range m.Params {
			byName[p.Name] = withoutExtensions(p.Schema)
		}
		if !slices.Equal(slices.Sorted(maps.Keys(byName)), want) {
			return nil, fmt.Errorf("layer filter parameter drift: %s", m.Name)
		}
		props, _ := m.Result.Schema["properties"].(map[string]any)
		if !slices.Equal(slices.Sorted(maps.Keys(props)), layerFilterResults[m.Name]) {
			return nil, fmt.Errorf("layer filter result drift: %s", m.Name)
		}
		params[m.Name] = byName
	}
	return params, nil
}

// fieldConditions bounds the field-condition array (minimum 0 in the histogram filter, 1 in match)
// and its values list, after checking the condition kinds are the reviewed three.
func fieldConditions(v any, minItems int) (map[string]any, error) {
	arr, err := boundedArray(v, minItems, maxFieldConditions)
	if err != nil {
		return nil, err
	}
	item, ok := arr["items"].(map[string]any)
	if !ok {
		return nil, errors.New("layer field condition drift")
	}
	props, _ := item["properties"].(map[string]any)
	want := []string{"fieldId", "filled", "formId", "kind", "max", "min", "values"}
	if !slices.Equal(slices.Sorted(maps.Keys(props)), want) {
		return nil, errors.New("layer field condition fields drift")
	}
	kind, _ := props["kind"].(map[string]any)
	if enum, _ := kind["enum"].([]any); len(enum) != 3 || enum[0] != "range" || enum[1] != "values" || enum[2] != "filled" {
		return nil, errors.New("layer field condition kinds drift")
	}
	values, ok := props["values"].(map[string]any)
	if !ok || values["type"] != "array" {
		return nil, errors.New("layer field condition values drift")
	}
	values["minItems"], values["maxItems"] = 1, maxConditionValues
	item["additionalProperties"] = false
	return arr, nil
}

// boundedArray restates an array param's item bounds as JSON Schema.
func boundedArray(v any, minItems, maxItems int) (map[string]any, error) {
	arr, ok := v.(map[string]any)
	if !ok || arr["type"] != "array" {
		return nil, errors.New("layer filter array drift")
	}
	if minItems > 0 {
		arr["minItems"] = minItems
	}
	arr["maxItems"] = maxItems
	return arr, nil
}
