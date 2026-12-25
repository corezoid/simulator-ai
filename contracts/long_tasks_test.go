package contracts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

// The projection is pinned by digest to the sim-api revision it was projected from.
func TestLongTaskSourcePin(t *testing.T) {
	raw, err := os.ReadFile("long-tasks-source.json")
	if err != nil {
		t.Fatal(err)
	}
	var source struct {
		Source   string `json:"source"`
		Revision string `json:"revision"`
		Digest   string `json:"projectionSha256"`
		Methods  int    `json:"methods"`
	}
	if err = json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	if source.Revision != "512c433078ff5c0bdf6ce6f08656e8d258d2b47f" || strings.Contains(source.Source, "PENDING") ||
		source.Digest != fmt.Sprintf("%x", sha256.Sum256(LongTaskSource)) || source.Methods != 7 {
		t.Fatal("long task contract source pin drift")
	}
}

func TestLongTaskSchemas(t *testing.T) {
	schemas, err := LongTaskSchemas()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(slices.Sorted(maps.Keys(schemas)), LongTaskMethods()) {
		t.Fatalf("methods %v", schemas)
	}
	for name, s := range schemas {
		if strings.Contains(string(s.Input), "x-validation-rules") || strings.Contains(string(s.Input), `"accId"`) {
			t.Fatalf("%s carries backend tags or the host workspace", name)
		}
	}
	if got := schemas["ai/long_task/get"]; strings.Contains(string(got.Input)+string(got.Result), "kindResult") {
		t.Fatalf("get offers what only the UI needs: %s", got.Result)
	}
	if got := string(schemas["ai/long_task/list"].Result); !strings.Contains(got, `"list"`) || strings.Contains(got, "x-") {
		t.Fatalf("list result %s", got)
	}
	long := strings.Repeat("t", 256)
	fifty := strings.TrimSuffix(strings.Repeat(`{"kind":"text","text":"x"},`, 51), ",")
	for method, tc := range map[string]struct{ valid, invalid []string }{
		"ai/long_task/prepare": {[]string{
			`{"kind":"extraction","title":"Vodafone","sources":[{"kind":"url","url":"https://www.vodafone.ua/"}]}`,
			`{"kind":"k","title":"T","target":{"mode":"layer","layerId":"L"},"sources":[{"kind":"text","text":"x"},{"kind":"attachment","attachmentId":7}]}`,
			`{"kind":"k","title":"T","target":{"mode":"template","template":"tpl"},"sources":[{"kind":"text","text":"x"}]}`,
			`{"kind":"k","title":"T","target":{"mode":"scratch"},"sources":[{"kind":"text","text":"x"}]}`,
			`{"kind":"k","title":"T","target":{"mode":"none"},"sources":[{"kind":"text","text":"x"}]}`,
			`{"kind":"k","title":"T","sources":[{"kind":"url","url":"https://github.com/o/r"}],"params":{"branch":"main","scope":["structure","people"],"history":false}}`,
			`{"kind":"k","title":"T","sources":[{"kind":"text","text":"x"}],"params":{}}`,
		}, []string{
			`{"kind":"k","title":"T","sources":[{"kind":"text","text":"x"}],"params":"branch=main"}`,
			`{"kind":"k","title":"T","sources":[{"kind":"text","text":"x"}],"params":{"depth":3}}`,
			`{"kind":"k","title":"T","sources":[{"kind":"text","text":"x"}],"params":{"scope":["people","people"]}}`,
			`{"kind":"k","title":"T","sources":[{"kind":"text","text":"x"}],"params":{"scope":[1]}}`,
			`{"kind":"k","title":"T","sources":[{"kind":"text","text":"x"}],"params":{"target":"layer"}}`,
			`{"kind":"k","title":"T","sources":[{"kind":"text","text":"x"}],"params":{"":"x"}}`,
			`{}`, `{"kind":"k","title":"T"}`, `{"kind":"","title":"T","sources":[{"kind":"text","text":"x"}]}`,
			`{"kind":"k","title":"","sources":[{"kind":"text","text":"x"}]}`, `{"kind":"k","title":"T","sources":[]}`,
			`{"kind":"k","title":"T","sources":[{"kind":"file","text":"x"}]}`,
			`{"kind":"k","title":"T","sources":[{"kind":"attachment","attachmentId":0}]}`,
			`{"kind":"k","title":"T","sources":[{"kind":"url","url":"https://a","path":"/x"}]}`,
			`{"kind":"k","title":"T","layerId":"L","sources":[{"kind":"text","text":"x"}]}`,
			`{"kind":"k","title":"T","target":{},"sources":[{"kind":"text","text":"x"}]}`,
			`{"kind":"k","title":"T","target":{"mode":"copy"},"sources":[{"kind":"text","text":"x"}]}`,
			`{"kind":"k","title":"T","target":{"mode":"layer","layerId":""},"sources":[{"kind":"text","text":"x"}]}`,
			`{"kind":"k","title":"T","target":{"mode":"layer","layerId":"` + long[:65] + `"},"sources":[{"kind":"text","text":"x"}]}`,
			`{"kind":"k","title":"T","target":{"mode":"template","template":"` + long[:129] + `"},"sources":[{"kind":"text","text":"x"}]}`,
			`{"kind":"k","title":"T","target":{"mode":"none","graphId":"G"},"sources":[{"kind":"text","text":"x"}]}`,
			`{"kind":"k","title":"` + long[:201] + `","sources":[{"kind":"text","text":"x"}]}`,
			`{"kind":"k","title":"T","sources":[` + fifty + `]}`,
			`{"kind":"k","title":"T","sources":[{"kind":"text","text":"x"}],"accId":"other"}`,
		}},
		"ai/long_task/kinds":  {[]string{`{}`}, []string{`{"kind":"k"}`, `{"accId":"other"}`}},
		"ai/long_task/get":    {[]string{`{"taskId":"t1"}`}, []string{`{}`, `{"taskId":""}`, `{"taskId":7}`, `{"taskId":"t","full":true}`, `{"taskId":"t","with":["kindResult"]}`}},
		"ai/long_task/cancel": {[]string{`{"taskId":"t1"}`}, []string{`{}`, `{"taskId":"` + long + `"}`}},
		"ai/long_task/list": {[]string{`{}`, `{"status":["all"],"limit":50,"offset":0}`, `{"status":["running","waiting_input","completed"]}`},
			[]string{`{"status":"all"}`, `{"status":[]}`, `{"status":["paused"]}`, `{"status":["running","running"]}`, `{"limit":51}`, `{"limit":0}`, `{"offset":-1}`}},
		"ai/long_task/message": {[]string{`{"taskId":"t","text":"Also read the price list"}`, `{"taskId":"t","text":"x","attachmentIds":[3]}`},
			[]string{`{"taskId":"t"}`, `{"taskId":"t","text":""}`, `{"taskId":"t","text":"x","attachmentIds":[0]}`,
				`{"taskId":"t","text":"x","attachmentIds":[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21]}`,
				`{"taskId":"t","text":"` + strings.Repeat("x", 16385) + `"}`}},
		"ai/long_task/source/add": {[]string{`{"taskId":"t","sources":[{"kind":"url","url":"https://a.example"}]}`},
			[]string{`{"taskId":"t"}`, `{"taskId":"t","sources":[{}]}`}},
	} {
		validator := compileSchema(t, schemas[method].Input)
		for _, raw := range tc.valid {
			var value any
			if err = json.Unmarshal([]byte(raw), &value); err != nil {
				t.Fatal(err)
			}
			if err = validator.Validate(value); err != nil {
				t.Errorf("%s %s: %v", method, raw, err)
			}
		}
		for _, raw := range tc.invalid {
			var value any
			if err = json.Unmarshal([]byte(raw), &value); err != nil {
				t.Fatal(err)
			}
			if validator.Validate(value) == nil {
				t.Errorf("%s accepted %s", method, raw)
			}
		}
	}
}

// A re-pin that moves a method, its scope, audience, params, required params or the validation
// rules behind the plugin's bounds is refused until
// this plugin is reviewed against it.
func TestLongTaskSchemasRefuseDrift(t *testing.T) {
	saved := LongTaskSource
	t.Cleanup(func() { LongTaskSource = saved })
	for _, edit := range []struct{ from, to string }{
		{`"name": "ai/long_task/get"`, `"name": "ai/long_task/read"`},
		{`"name": "ai/long_task/cancel"`, `"name": "ai/long_task/confirm"`},
		{`"x-scope": "actors.readonly"`, `"x-scope": "actors.management"`},
		{`"x-audience": "public"`, `"x-audience": "internal"`},
		{`"name": "target"`, `"name": "destination"`},
		{`"name": "ai/long_task/kinds"`, `"name": "ai/long_task/kinds/list"`},
		{`"enum": [
                  "template",
                  "scratch",`, `"enum": [
                  "template",
                  "copy",`},
		{`"max=64"`, `"max=255"`},
		{`"required": [
              "mode"
            ]`, `"required": []`},
		{`"max=50",
              "dive"`, `"max=100",
              "dive"`},
		{`"max=20",`, `"max=40",`},
		{`"text",
                    "url",
                    "attachment"`, `"text",
                    "url",
                    "file"`},
		{`"name": "text",
          "required": true`, `"name": "text"`},
		{`"name": "kind",
          "required": true,
          "schema": {
            "type": "string"`, `"name": "kind",
          "required": true,
          "schema": {
            "type": "integer"`},
		{`"name": "params",
          "schema": {
            "type": "object"`, `"name": "params",
          "schema": {
            "type": "string"`},
		{`"name": "params",`, `"name": "answers",`},
		{`"name": "with",`, `"name": "extras",`},
		{`"kindResult": {`, `"result": {`},
	} {
		if !strings.Contains(string(saved), edit.from) {
			t.Fatalf("projection lacks %s", edit.from)
		}
		LongTaskSource = []byte(strings.Replace(string(saved), edit.from, edit.to, 1))
		if _, err := LongTaskSchemas(); err == nil {
			t.Errorf("drift %s -> %s accepted", edit.from, edit.to)
		}
	}
}
