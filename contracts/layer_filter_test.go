package contracts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func TestLayerFilterSourcePin(t *testing.T) {
	raw, err := os.ReadFile("layer-filter-source.json")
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
	if source.Revision != "58e83ae2cb138c9bb088f8ef0f4f9ae4d063a602" || source.Digest != fmt.Sprintf("%x", sha256.Sum256(LayerFilterSource)) || source.Methods != len(layerFilterParams) {
		t.Fatal("layer filter contract source pin drift")
	}
}

func TestLayerFilterSchemas(t *testing.T) {
	histogram, match, timeline, err := LayerFilterSchemas()
	if err != nil {
		t.Fatal(err)
	}
	all := string(histogram) + string(match) + string(timeline)
	if strings.Contains(all, "x-validation-rules") || strings.Contains(all, `"accId"`) || strings.Contains(all, `"actorId"`) {
		t.Fatal("schemas carry backend tags or backend names")
	}
	cond := `{"formId":7,"fieldId":"score","kind":"range","min":10}`
	nine := "[" + strings.TrimSuffix(strings.Repeat(cond+",", 9), ",") + "]"
	for _, tc := range []struct {
		schema []byte
		valid  []string
		bad    []string
	}{
		{histogram, []string{
			`{"layerId":"L","facets":[{"facet":"form"}]}`,
			`{"layerId":"L","facets":[{"facet":"created","step":"week"},{"facet":"field","formId":7,"fieldId":"score","buckets":10}],"timeZoneOffset":-180,` +
				`"filter":{"forms":[7],"statuses":["none"],"created":{"from":1,"to":2},"fields":[` + cond + `]}}`,
		}, []string{
			`{"layerId":"L"}`, `{"layerId":"L","facets":[]}`, `{"layerId":"L","facets":[{"facet":"colour"}]}`,
			`{"layerId":"L","facets":[{"facet":"form"}],"timeZoneOffset":900}`,
			`{"layerId":"L","facets":[{"facet":"form"}],"filter":{"fields":` + nine + `}}`,
			`{"layerId":"L","facets":[{"facet":"form"}],"filter":{"owner":"me"}}`,
			`{"layerId":"L","facets":[{"facet":"form"}],"accId":"other"}`,
			`{"layerId":"L","facets":[{"facet":"form"}],"filter":{"statuses":["approved"]}}`,
			`{"layerId":"L","facets":[{"facet":"form"}],"filter":{"forms":[0]}}`,
			`{"layerId":"L","facets":[{"facet":"form"}],"filter":{"created":{"from":1,"until":2}}}`,
		}},
		{match, []string{`{"layerId":"L","fields":[` + cond + `]}`, `{"layerId":"L","fields":[{"formId":7,"fieldId":"kind","kind":"values","values":["a","b"]}]}`},
			[]string{`{"layerId":"L","fields":[]}`, `{"layerId":"L","fields":` + nine + `}`, `{"layerId":"L","fields":[{"formId":7,"fieldId":"kind","kind":"values","values":[]}]}`,
				`{"layerId":"L","fields":[{"formId":7,"fieldId":"kind","kind":"like"}]}`, `{"layerId":"L","fields":[{"formId":7,"fieldId":"x","kind":"filled","extra":1}]}`}},
		{timeline, []string{`{"layerId":"L"}`, `{"layerId":"L","from":1,"to":2,"limit":500}`},
			[]string{`{}`, `{"layerId":"L","limit":501}`, `{"layerId":"L","limit":0}`, `{"layerId":"L","from":"yesterday"}`, `{"layerId":"L","accId":"x"}`}},
	} {
		var doc any
		if err := json.Unmarshal(tc.schema, &doc); err != nil {
			t.Fatal(err)
		}
		c := jsonschema.NewCompiler()
		if err := c.AddResource("tool.json", doc); err != nil {
			t.Fatal(err)
		}
		sch, err := c.Compile("tool.json")
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range tc.valid {
			var x any
			_ = json.Unmarshal([]byte(v), &x)
			if err := sch.Validate(x); err != nil {
				t.Errorf("valid rejected %s: %v", v, err)
			}
		}
		for _, v := range tc.bad {
			var x any
			_ = json.Unmarshal([]byte(v), &x)
			if sch.Validate(x) == nil {
				t.Errorf("bad accepted %s", v)
			}
		}
	}
}

// A projection that drifted from the reviewed contract is refused, not silently narrowed.
func TestLayerFilterContractDrift(t *testing.T) {
	saved := LayerFilterSource
	t.Cleanup(func() { LayerFilterSource = saved })
	for _, mutate := range []func(string) string{
		func(s string) string {
			return strings.Replace(s, `"x-audience": "public"`, `"x-audience": "internal"`, 1)
		},
		func(s string) string { return strings.Replace(s, `"name": "timeZoneOffset"`, `"name": "tz"`, 1) },
		func(s string) string { return strings.Replace(s, `"maxLaId"`, `"newestLaId"`, 1) },
		func(s string) string { return strings.Replace(s, `"filled"`+"\n", `"empty"`+"\n", 1) },
		func(s string) string { return strings.Replace(s, `"median"`, `"middle"`, 1) },
		func(s string) string { return strings.Replace(s, `"from"`, `"since"`, 1) },
		func(s string) string { return strings.Replace(s, `"sourceIds"`, `"fromIds"`, 1) },
		func(s string) string { return strings.Replace(s, `"removedAt"`, `"deletedAt"`, 1) },
	} {
		LayerFilterSource = []byte(mutate(string(saved)))
		if string(LayerFilterSource) == string(saved) {
			t.Fatal("mutation did not apply")
		}
		if _, _, _, err := LayerFilterSchemas(); err == nil {
			t.Error("drifted contract accepted")
		}
	}
}
