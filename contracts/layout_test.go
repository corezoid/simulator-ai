package contracts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestLayoutSourcePin(t *testing.T) {
	raw, err := os.ReadFile("layout-source.json")
	if err != nil {
		t.Fatal(err)
	}
	var source struct {
		Revision string `json:"revision"`
		Digest   string `json:"projectionSha256"`
		Methods  int    `json:"methods"`
	}
	if err = json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	if len(source.Revision) != 40 || source.Digest != fmt.Sprintf("%x", sha256.Sum256(LayoutSource)) || source.Methods != len(layoutMethods) {
		t.Fatal("layout contract source pin drift")
	}
}

func TestLayoutSchemas(t *testing.T) {
	layout, revert, err := LayoutSchemas()
	if err != nil {
		t.Fatal(err)
	}
	all := string(layout) + string(revert)
	if strings.Contains(all, "x-validation-rules") || strings.Contains(all, `"accId"`) || strings.Contains(all, `"actorId"`) || strings.Contains(all, `"fields"`) {
		t.Fatal("schemas carry backend tags, backend names or the plan projection")
	}
	if !strings.Contains(string(layout), "compact (3×2 cells) or comfortable (4×3 cells") {
		t.Fatal("density describes the old cell sizes")
	}
	for _, tc := range []struct {
		schema []byte
		valid  []string
		bad    []string
	}{
		{layout, []string{`{"layerId":"L","groupBy":{"kind":"form"}}`,
			`{"layerId":"L","groupBy":{"kind":"field","formId":5,"key":"stage"},"scope":{"laIds":[1,2]},"density":"comfortable","arrange":"rows","apply":true,"planHash":"s2:ab"}`},
			[]string{`{"layerId":"L"}`, `{"groupBy":{"kind":"form"}}`, `{"layerId":"L","groupBy":{"kind":"color"}}`, `{"layerId":"L","groupBy":{}}`,
				`{"layerId":"L","groupBy":{"kind":"form"},"scope":{"laIds":[]}}`, `{"layerId":"L","groupBy":{"kind":"form"},"scope":{"laIds":[0]}}`,
				`{"layerId":"L","groupBy":{"kind":"form"},"density":"wide"}`, `{"layerId":"L","groupBy":{"kind":"form"},"planHash":""}`,
				`{"layerId":"L","groupBy":{"kind":"form"},"moves":true}`, `{"layerId":"L","groupBy":{"kind":"field","formId":5,"field":"stage"}}`}},
		{revert, []string{`{"layerId":"L","layoutId":"5b0e7d2c-3a41-4f6e-9c8d-2e1f0a9b8c7d"}`},
			[]string{`{"layerId":"L"}`, `{"layerId":"L","layoutId":"x"}`, `{"layoutId":"5b0e7d2c-3a41-4f6e-9c8d-2e1f0a9b8c7d"}`}},
	} {
		v := compileSchema(t, tc.schema)
		for _, doc := range tc.valid {
			var x any
			_ = json.Unmarshal([]byte(doc), &x)
			if err := v.Validate(x); err != nil {
				t.Errorf("%s refused: %v", doc, err)
			}
		}
		for _, doc := range tc.bad {
			var x any
			_ = json.Unmarshal([]byte(doc), &x)
			if v.Validate(x) == nil {
				t.Errorf("%s accepted", doc)
			}
		}
	}
}

// A changed method, scope or param set is refused, not silently projected.
func TestLayoutSchemasRefuseDrift(t *testing.T) {
	saved := LayoutSource
	t.Cleanup(func() { LayoutSource = saved })
	for _, swap := range [][2]string{
		{`"x-scope": "actors.management"`, `"x-scope": "actors.readonly"`},
		{`"name": "planHash"`, `"name": "hash"`},
		{`"status",`, `"state",`},
		{`"max=20000"`, `"max=50000"`},
	} {
		LayoutSource = []byte(strings.Replace(string(saved), swap[0], swap[1], 1))
		if string(LayoutSource) == string(saved) {
			t.Fatalf("fixture %q not found", swap[0])
		}
		if _, _, err := LayoutSchemas(); err == nil {
			t.Errorf("drift %q accepted", swap[1])
		}
	}
}
