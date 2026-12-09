package contracts

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// LayerFilterSource is the generated projection of the reviewed public layer analysis descriptors
// (sim-api CE-16488); layer-filter-source.json pins the sim-api revision it was projected from.
//
//go:embed layer-filter-openrpc.json
var LayerFilterSource []byte

const (
	layerHistogramMethod = "graph/layer/histogram/get"
	layerMatchMethod     = "graph/layer/filter/match"
	layerTimelineMethod  = "graph/layer/timeline/get"
)

// layerFilterParams is the exact param set of each method this plugin was reviewed against.
var layerFilterParams = map[string][]string{
	layerHistogramMethod: {"accId", "actorId", "facets", "filter", "timeZoneOffset"},
	layerMatchMethod:     {"accId", "actorId", "fields"},
	layerTimelineMethod:  {"accId", "actorId", "from", "to"},
}

// layerFilterResults is the exact result field set of each method the tools project.
var layerFilterResults = map[string][]string{
	layerHistogramMethod: {"facets", "matched", "total"},
	layerMatchMethod:     {"laIds", "maxLaId", "mode"},
	layerTimelineMethod:  {"actorIds", "addedAt", "colors", "edges", "formIds", "laIds", "removedAt", "titles", "truncated", "xs", "ys"},
}

// layerNestedResults pins the nested result objects the tools read: a renamed key there would
// pass the top-level check and come out of a tool empty.
var layerNestedResults = map[string]map[string][]string{
	layerHistogramMethod: {
		"facets":          {"buckets", "class", "count", "facet", "fieldId", "formId", "max", "median", "min", "step", "values"},
		"facets.buckets":  {"count", "from", "matched", "to"},
		"facets.values":   {"color", "count", "key", "matched", "title"},
		"param.facets":    {"buckets", "facet", "fieldId", "formId", "step"},
		"param.timeRange": {"from", "to"},
	},
	layerTimelineMethod: {"edges": {"addedAt", "edgeIds", "laIds", "removedAt", "sourceIds", "targetIds"}},
}

// The bounds sim-api validates (x-validation-rules) that the tool schemas restate as JSON Schema,
// so a host rejects an oversized call before it leaves the process.
const (
	maxHistogramFacets = 16
	maxFieldConditions = 8
	maxConditionValues = 100
	maxFilterForms     = 500
)

// layerStatuses are the statuses sim-api's filter takes (oneof, which OpenRPC does not carry as an enum).
var layerStatuses = []any{"verified", "pending", "rejected", "none"}

// LayerFilterMethods are the methods the projection must hold, sorted.
func LayerFilterMethods() []string { return slices.Sorted(maps.Keys(layerFilterParams)) }

// LayerFilterSchemas are the input schemas of layer_histogram_get, layer_filter_match and
// layer_timeline_get, derived from the projection after checking it is the reviewed contract. The
// layer is layerId (the backend's actorId); the workspace is host configuration, so accId is never a
// tool argument.
func LayerFilterSchemas() (histogram, match, timeline json.RawMessage, err error) {
	params, err := layerFilterContract()
	if err != nil {
		return nil, nil, nil, err
	}
	h := params[layerHistogramMethod]
	facets, err := boundedArray(h["facets"], 1, maxHistogramFacets)
	if err != nil {
		return nil, nil, nil, err
	}
	filter, ok := h["filter"].(map[string]any)
	if !ok || filter["type"] != "object" {
		return nil, nil, nil, errors.New("layer histogram filter drift")
	}
	filterProps, _ := filter["properties"].(map[string]any)
	wantFilter := []string{"changed", "created", "fields", "forms", "placed", "statuses"}
	if !slices.Equal(slices.Sorted(maps.Keys(filterProps)), wantFilter) {
		return nil, nil, nil, errors.New("layer histogram filter fields drift")
	}
	if err = layerFilterColumns(filterProps); err != nil {
		return nil, nil, nil, err
	}
	conditions, err := fieldConditions(filterProps["fields"], 0)
	if err != nil {
		return nil, nil, nil, err
	}
	filterProps["fields"] = conditions
	filter["additionalProperties"] = false
	tz, ok := h["timeZoneOffset"].(map[string]any)
	if !ok || tz["minimum"] != float64(-840) || tz["maximum"] != float64(720) {
		return nil, nil, nil, errors.New("layer histogram timeZoneOffset drift")
	}
	histogram, err = json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "required": []string{"layerId", "facets"},
		"properties": map[string]any{"layerId": layerIDSchema, "facets": compact(facets, 1), "filter": compact(filter, 1), "timeZoneOffset": tz}})
	if err != nil {
		return nil, nil, nil, err
	}
	fields, err := fieldConditions(params[layerMatchMethod]["fields"], 1)
	if err != nil {
		return nil, nil, nil, err
	}
	match, err = json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "required": []string{"layerId", "fields"},
		"properties": map[string]any{"layerId": layerIDSchema, "fields": compact(fields, 1)}})
	if err != nil {
		return nil, nil, nil, err
	}
	t := params[layerTimelineMethod]
	for _, name := range []string{"from", "to"} {
		if p, ok := t[name].(map[string]any); !ok || p["type"] != "integer" {
			return nil, nil, nil, errors.New("layer timeline window drift")
		}
	}
	timeline, err = json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "required": []string{"layerId"},
		"properties": map[string]any{"layerId": layerIDSchema,
			"from": map[string]any{"type": "integer", "description": "Only intervals removed after this time, unix seconds"},
			"to":   map[string]any{"type": "integer", "description": "Only intervals added before this time (or of unknown start), unix seconds"},
			"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": MaxTimelineRows,
				"description": "Rows of each kind, the most recently removed first; 100 by default"}}})
	return histogram, match, timeline, err
}

// MaxTimelineRows bounds layer_timeline_get's actor rows and edge rows.
const MaxTimelineRows = 500

// layerFilterColumns restates the bounds of the filter's column predicates: the status values, the
// template list and the date windows.
func layerFilterColumns(props map[string]any) error {
	statuses, ok := props["statuses"].(map[string]any)
	items, _ := statuses["items"].(map[string]any)
	if !ok || statuses["type"] != "array" || items["type"] != "string" {
		return errors.New("layer filter statuses drift")
	}
	items["enum"], statuses["maxItems"] = layerStatuses, len(layerStatuses)
	forms, ok := props["forms"].(map[string]any)
	formItems, _ := forms["items"].(map[string]any)
	if !ok || forms["type"] != "array" || formItems["type"] != "integer" {
		return errors.New("layer filter forms drift")
	}
	formItems["minimum"], forms["maxItems"] = 1, maxFilterForms
	for _, name := range []string{"created", "changed", "placed"} {
		window, ok := props[name].(map[string]any)
		bounds, _ := window["properties"].(map[string]any)
		if !ok || window["type"] != "object" || !slices.Equal(slices.Sorted(maps.Keys(bounds)), []string{"from", "to"}) {
			return errors.New("layer filter window drift")
		}
		window["additionalProperties"] = false
	}
	return nil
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
		for path, want := range layerNestedResults[m.Name] {
			if got := nestedKeys(props, byName, path); !slices.Equal(got, want) {
				return nil, fmt.Errorf("layer filter nested drift: %s %s", m.Name, path)
			}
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

// nestedKeys lists the properties of a nested object: "a" and "a.b" walk the result (through array
// items), "param.<name>" a param's items, "param.timeRange" the histogram filter's created window.
func nestedKeys(result, params map[string]any, path string) []string {
	var node any = result
	switch path {
	case "param.facets":
		node = map[string]any{"facets": params["facets"]}
		path = "facets"
	case "param.timeRange":
		f, _ := params["filter"].(map[string]any)
		node, path = f["properties"], "created"
	}
	for _, step := range strings.Split(path, ".") {
		m, _ := node.(map[string]any)
		next, _ := m[step].(map[string]any)
		if items, ok := next["items"].(map[string]any); ok {
			next = items
		}
		node = next["properties"]
	}
	m, _ := node.(map[string]any)
	return slices.Sorted(maps.Keys(m))
}
