// gen-graph-contract pins only the reviewed public graph-read profile descriptors.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

var createNames = []string{"actor/create", "actor/operation/get", "edge/create", "edge/operation/get", "graph/layer/actors/manage", "graph/layer/operation/get"}

var names = []string{"edge_type/list", "form/flowchart-block/search", "form/system/get"}

type descriptor struct {
	Name     string          `json:"name"`
	Params   json.RawMessage `json:"params"`
	Result   json.RawMessage `json:"result"`
	Audience string          `json:"x-audience"`
	Scope    string          `json:"x-scope"`
}
type document struct {
	Methods []descriptor `json:"methods"`
}

func project(raw []byte) ([]byte, error) { return projectNames(raw, names) }

func projectNames(raw []byte, selectedNames []string) ([]byte, error) {
	var source document
	if err := json.Unmarshal(raw, &source); err != nil {
		return nil, err
	}
	byName := map[string]descriptor{}
	for _, method := range source.Methods {
		if _, exists := byName[method.Name]; exists {
			return nil, fmt.Errorf("duplicate method: %s", method.Name)
		}
		byName[method.Name] = method
	}
	selected := document{Methods: make([]descriptor, 0, len(selectedNames))}
	for _, name := range selectedNames {
		method, ok := byName[name]
		if !ok || method.Audience != "public" || method.Scope == "" || len(method.Params) == 0 || len(method.Result) == 0 {
			return nil, fmt.Errorf("missing or unsupported public descriptor: %s", name)
		}
		selected.Methods = append(selected.Methods, method)
	}
	return json.MarshalIndent(selected, "", "  ")
}

func main() {
	profile := flag.String("profile", "read", "read, create, elements, layer-stats, reactions-read, dashboard, collapse, console-command, long-tasks, layout, layer-filter, resources or market")
	input := flag.String("input", "", "reviewed local public OpenRPC artifact")
	revision := flag.String("revision", "", "reviewed backend commit")
	output := flag.String("output", "contracts/graph-openrpc.json", "projection destination")
	flag.Parse()
	if *input == "" || len(*revision) != 40 {
		fail(fmt.Errorf("input and full reviewed revision required"))
	}
	raw, err := os.ReadFile(*input)
	if err != nil {
		fail(err)
	}
	selected := names
	if *profile == "create" {
		selected = createNames
	} else if *profile == "elements" {
		selected = []string{"graph/layer/elements/list"}
	} else if *profile == "reactions-read" {
		selected = []string{"reaction/stats/get"}
	} else if *profile == "layer-stats" {
		selected = []string{"graph/layer/stats/get"}
	} else if *profile == "layer-filter" {
		selected = layerFilterNames
	} else if *profile == "dashboard" {
		selected = []string{"dashboard/get"}
	} else if *profile == "collapse" {
		selected = collapseNames
	} else if *profile == "console-command" {
		selected = []string{"ai/console/command"}
	} else if *profile == "long-tasks" {
		selected = longTaskNames
	} else if *profile == "layout" {
		selected = layoutNames
	} else if *profile == "resources" {
		selected = resourcesNames
	} else if *profile == "market" {
		selected = marketNames
	} else if *profile != "read" {
		fail(fmt.Errorf("unsupported profile"))
	}
	result, err := projectNames(raw, selected)
	if err != nil {
		fail(err)
	}
	result = append(result, '\n')
	if err = os.WriteFile(*output, result, 0644); err != nil {
		fail(err)
	}
	fmt.Printf("%d public graph-%s methods; backend %s; projection sha256 %x\n", len(selected), *profile, *revision, sha256.Sum256(result))
}
func fail(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }

// collapseNames are the public collapse methods behind the layer_collapse_* tools.
var collapseNames = []string{"graph/layer/collapse/children", "graph/layer/collapse/count", "graph/layer/collapse/resolve",
	"graph/layer/collapse/state/get", "graph/layer/collapse/state/update"}

// longTaskNames are the public long task methods behind the long_task_* tools (sim-api CE-16314);
// contracts.LongTaskSchemas checks the projection.
var longTaskNames = []string{"ai/long_task/prepare", "ai/long_task/get", "ai/long_task/list", "ai/long_task/message",
	"ai/long_task/source/add", "ai/long_task/cancel", "ai/long_task/kinds"}

// layoutNames are the public group-layout methods behind layer_layout and layer_layout_revert
// (sim-api CE-16489); contracts.LayoutSchemas checks the projection.
var layoutNames = []string{"graph/layer/layout/plan", "graph/layer/layout/apply", "graph/layer/layout/revert"}

// layerFilterNames are the public layer analysis methods behind layer_histogram_get,
// layer_filter_match and layer_timeline_get (sim-api CE-16488); contracts.LayerFilterSchemas checks the projection.
var layerFilterNames = []string{"graph/layer/histogram/get", "graph/layer/filter/match", "graph/layer/timeline/get"}

// resourcesNames are the public Smart Form resources, release archive and install methods behind the
// smart_form_resources_*, smart_form_release_archive_*, smart_form_install* and smart_form_upgrade
// tools; contracts.ResourcesInputSchema checks the projection.
var resourcesNames = []string{"application/resources/check", "application/resources/resolve", "application/resources/recreate",
	"release/archive/get", "release/archive/retry", "application/install/preview", "application/install", "application/upgrade"}

// marketNames are the public consumer methods of the graph templates Market behind the market_*
// tools (sim-api CE-16500 M6): read the catalog, preview and install, upgrade a Smart Form copy, rate
// one; contracts.MarketInputSchema checks the projection. Publishing stays internal to sim-api.
var marketNames = []string{"market/access/get", "market/category/list", "market/template/list", "market/template/count",
	"market/template/get", "market/installed/list", "market/template/install/preview", "market/template/install",
	"market/template/upgrade", "market/template/rate"}
