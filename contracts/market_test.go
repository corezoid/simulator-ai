package contracts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestMarketSourcePin(t *testing.T) {
	var source struct {
		Source   string `json:"source"`
		Revision string `json:"revision"`
		Document string `json:"documentSha256"`
		Digest   string `json:"projectionSha256"`
		Methods  int    `json:"methods"`
	}
	if err := json.Unmarshal(MarketPin, &source); err != nil {
		t.Fatal(err)
	}
	if !gitRevision.MatchString(source.Revision) || !sha256Hex.MatchString(source.Document) || source.Source == "" ||
		source.Digest != fmt.Sprintf("%x", sha256.Sum256(Market)) || source.Methods != len(marketMethods) {
		t.Fatal("market contract source pin drift")
	}
}

func TestMarketInputSchemas(t *testing.T) {
	for _, method := range MarketMethods() {
		schema, err := MarketInputSchema(method)
		if err != nil {
			t.Fatal(err)
		}
		if s := string(schema); strings.Contains(s, "x-validation-rules") || strings.Contains(s, `"accId"`) {
			t.Fatalf("%s carries backend tags or the host's workspace", method)
		}
	}
	if !IsMarketMethod("market/template/install") || IsMarketMethod("market/template/publish") || IsMarketMethod("application/install") {
		t.Fatal("IsMarketMethod")
	}
	if _, err := MarketInputSchema("market/template/publish"); err == nil {
		t.Fatal("an internal publisher method answered")
	}
	for _, tc := range []struct {
		method     string
		valid, bad []string
	}{
		{"market/access/get", []string{`{}`}, []string{`{"accId":"x"}`}},
		{"market/template/list", []string{`{}`, `{"kind":"smartForm","sort":"topRated","limit":60,"contains":["processes"],"query":"crm","cursor":"c"}`},
			[]string{`{"kind":"app"}`, `{"limit":0}`, `{"limit":61}`, `{"sort":"cheapest"}`, `{"contains":["users"]}`, `{"status":"yanked"}`}},
		{"market/template/count", []string{`{"cap":100,"kind":"graph"}`}, []string{`{"cap":0}`, `{"cursor":"c"}`}},
		{"market/template/get", []string{`{"ref":"smart-form-basic","version":"1.0.2"}`}, []string{`{}`, `{"ref":"abc"}`}},
		{"market/template/install/preview", []string{`{"ref":"crm-pipeline"}`, `{"ref":"crm-pipeline","actorId":"a","source":"sim-prod"}`},
			[]string{`{"actorId":"a"}`}},
		{"market/template/install", []string{`{"ref":"crm-pipeline","appRef":"my-crm","title":"My CRM","sharedWith":"allWorkspaceUsers","members":[{"ref":"crm.deal","type":"form","strategy":"reuse"}],"authorize":["tpl-crm"]}`},
			[]string{`{"ref":"crm-pipeline","title":"T"}`, `{"ref":"crm-pipeline","appRef":"abcd","title":"T"}`,
				`{"ref":"crm-pipeline","appRef":"abcde","title":"T","members":[{"ref":"r","type":"form","strategy":"update"}]}`,
				`{"ref":"crm-pipeline","appRef":"abcde","title":"T","fileName":"x.graph"}`}},
		{"market/template/upgrade", []string{`{"actorId":"a","dataPolicy":"keep","members":[{"ref":"r","type":"form","strategy":"update"}]}`},
			[]string{`{"actorId":"a"}`, `{"actorId":"a","dataPolicy":"merge"}`}},
		{"market/template/rate", []string{`{"actorId":"a","stars":5}`}, []string{`{"actorId":"a","stars":0}`, `{"actorId":"a","stars":6}`, `{"stars":3}`}},
	} {
		schema, err := MarketInputSchema(tc.method)
		if err != nil {
			t.Fatal(err)
		}
		v := compileSchema(t, schema)
		for _, doc := range tc.valid {
			var x any
			_ = json.Unmarshal([]byte(doc), &x)
			if err := v.Validate(x); err != nil {
				t.Errorf("%s: %s refused: %v", tc.method, doc, err)
			}
		}
		for _, doc := range tc.bad {
			var x any
			_ = json.Unmarshal([]byte(doc), &x)
			if v.Validate(x) == nil {
				t.Errorf("%s: %s accepted", tc.method, doc)
			}
		}
	}
}

// A drifted projection (another scope, a param renamed, a result field gone) fails closed.
func TestMarketContractDriftFailsClosed(t *testing.T) {
	original := Market
	defer func() { Market = original; marketOnce = sync.Once{}; marketErr = nil; marketSchemas = nil }()
	for _, mutate := range []func(string) string{
		func(s string) string {
			return strings.Replace(s, `"x-scope": "actors.management"`, `"x-scope": "actors.readonly"`, 1)
		},
		func(s string) string { return strings.Replace(s, `"name": "appRef"`, `"name": "ref2"`, 1) },
		func(s string) string { return strings.Replace(s, `"nextCursor"`, `"cursor2"`, 1) },
		func(s string) string {
			return strings.Replace(s, `"x-audience": "public"`, `"x-audience": "internal"`, 1)
		},
	} {
		Market = []byte(mutate(string(original)))
		marketOnce, marketErr, marketSchemas = sync.Once{}, nil, nil
		if _, err := MarketInputSchema("market/template/install"); err == nil {
			t.Error("drifted contract accepted")
		}
	}
}
