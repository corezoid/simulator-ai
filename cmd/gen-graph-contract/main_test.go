package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/corezoid/simulator-ai/contracts"
)

func TestProjectionRefusesMissingPrivateAndDuplicateMethods(t *testing.T) {
	d := document{}
	for _, name := range names {
		d.Methods = append(d.Methods, descriptor{Name: name, Audience: "public", Scope: "forms.readonly", Params: json.RawMessage(`[]`), Result: json.RawMessage(`{"schema":{"type":"object"}}`)})
	}
	marshal := func() []byte {
		b, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if _, err := project(marshal()); err != nil {
		t.Fatal(err)
	}
	d.Methods[0].Audience = "internal"
	if _, err := project(marshal()); err == nil {
		t.Fatal("internal method accepted")
	}
	d.Methods[0].Audience = "public"
	d.Methods = append(d.Methods, d.Methods[0])
	if _, err := project(marshal()); err == nil {
		t.Fatal("duplicate accepted")
	}
	d.Methods = d.Methods[:2]
	if _, err := project(marshal()); err == nil {
		t.Fatal("missing method accepted")
	}
}

// The long-tasks profile projects exactly the methods contracts.LongTaskSchemas reviews, in the
// committed projection's order, so re-pinning from sim-api's OpenRPC is the one command.
func TestLongTaskProfileReproducesTheProjection(t *testing.T) {
	committed, err := os.ReadFile("../../contracts/long-tasks-openrpc.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := projectNames(committed, longTaskNames)
	if err != nil {
		t.Fatal(err)
	}
	if string(append(got, '\n')) != string(committed) {
		t.Fatal("the long-tasks profile does not reproduce contracts/long-tasks-openrpc.json")
	}
	if want := contracts.LongTaskMethods(); !slices.Equal(slices.Sorted(slices.Values(longTaskNames)), want) {
		t.Fatalf("profile %v, reviewed %v", longTaskNames, want)
	}
}

// The layout profile projects exactly the methods contracts.LayoutSchemas reviews, in the committed
// projection's order.
func TestLayoutProfileReproducesTheProjection(t *testing.T) {
	committed, err := os.ReadFile("../../contracts/layout-openrpc.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := projectNames(committed, layoutNames)
	if err != nil {
		t.Fatal(err)
	}
	if string(append(got, '\n')) != string(committed) {
		t.Fatal("the layout profile does not reproduce contracts/layout-openrpc.json")
	}
	if want := contracts.LayoutMethods(); !slices.Equal(slices.Sorted(slices.Values(layoutNames)), want) {
		t.Fatalf("profile %v, reviewed %v", layoutNames, want)
	}
}

// The layer-filter profile projects exactly the methods contracts.LayerFilterSchemas reviews.
func TestLayerFilterProfileReproducesTheProjection(t *testing.T) {
	committed, err := os.ReadFile("../../contracts/layer-filter-openrpc.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := projectNames(committed, layerFilterNames)
	if err != nil {
		t.Fatal(err)
	}
	if string(append(got, '\n')) != string(committed) {
		t.Fatal("the layer-filter profile does not reproduce contracts/layer-filter-openrpc.json")
	}
	if want := contracts.LayerFilterMethods(); !slices.Equal(slices.Sorted(slices.Values(layerFilterNames)), want) {
		t.Fatalf("profile %v, reviewed %v", layerFilterNames, want)
	}
}

// The resources profile projects exactly the methods contracts.ResourcesInputSchema reviews.
func TestResourcesProfileReproducesTheProjection(t *testing.T) {
	committed, err := os.ReadFile("../../contracts/resources-openrpc.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := projectNames(committed, resourcesNames)
	if err != nil {
		t.Fatal(err)
	}
	if string(append(got, '\n')) != string(committed) {
		t.Fatal("the resources profile does not reproduce contracts/resources-openrpc.json")
	}
	if want := contracts.ResourcesMethods(); !slices.Equal(slices.Sorted(slices.Values(resourcesNames)), want) {
		t.Fatalf("profile %v, reviewed %v", resourcesNames, want)
	}
}

// The market profile projects exactly the methods contracts.MarketInputSchema reviews.
func TestMarketProfileReproducesTheProjection(t *testing.T) {
	committed, err := os.ReadFile("../../contracts/market-openrpc.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := projectNames(committed, marketNames)
	if err != nil {
		t.Fatal(err)
	}
	if string(append(got, '\n')) != string(committed) {
		t.Fatal("the market profile does not reproduce contracts/market-openrpc.json")
	}
	if want := contracts.MarketMethods(); !slices.Equal(slices.Sorted(slices.Values(marketNames)), want) {
		t.Fatalf("profile %v, reviewed %v", marketNames, want)
	}
}
