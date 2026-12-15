package contracts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestResourcesSourcePin(t *testing.T) {
	var source struct {
		Source   string `json:"source"`
		Revision string `json:"revision"`
		Document string `json:"documentSha256"`
		Digest   string `json:"projectionSha256"`
		Methods  int    `json:"methods"`
	}
	if err := json.Unmarshal(ResourcesPin, &source); err != nil {
		t.Fatal(err)
	}
	if !gitRevision.MatchString(source.Revision) || !sha256Hex.MatchString(source.Document) || source.Source == "" ||
		source.Digest != fmt.Sprintf("%x", sha256.Sum256(Resources)) || source.Methods != len(resourcesMethods) {
		t.Fatal("smart form resources contract source pin drift")
	}
}

func TestResourcesInputSchemas(t *testing.T) {
	for _, method := range ResourcesMethods() {
		schema, err := ResourcesInputSchema(method)
		if err != nil {
			t.Fatal(err)
		}
		if s := string(schema); strings.Contains(s, "x-validation-rules") || strings.Contains(s, `"accId"`) {
			t.Fatalf("%s carries backend tags or the host's workspace", method)
		}
	}
	if !IsResourcesMethod("application/install") || IsResourcesMethod("actor/get") {
		t.Fatal("IsResourcesMethod")
	}
	if _, err := ResourcesInputSchema("actor/get"); err == nil {
		t.Fatal("a method of another pin answered")
	}
	for _, tc := range []struct {
		method     string
		valid, bad []string
	}{
		{"application/resources/check", []string{`{"actorId":"a"}`, `{"actorId":"a","env":"production","source":"{}"}`},
			[]string{`{}`, `{"actorId":"a","env":"staging"}`, `{"actorId":"a","x":1}`, `{"actorId":"a","sources":["files"]}`}},
		{"application/resources/resolve", []string{`{"actorId":"a","paths":["deal","pipe.layers.board"]}`},
			[]string{`{"actorId":"a","paths":"deal"}`}},
		// keys: 1..20 (the backend's min=1,max=20), each a member key.
		{"application/resources/recreate", []string{`{"actorId":"a","releaseId":5,"keys":["deal"]}`},
			[]string{`{"actorId":"a","releaseId":5,"keys":[]}`, `{"actorId":"a","releaseId":5,"keys":[""]}`, `{"actorId":"a","releaseId":0,"keys":["deal"]}`,
				`{"actorId":"a","releaseId":5,"keys":["a","b","c","d","e","f","g","h","i","j","k","l","m","n","o","p","q","r","s","t","u"]}`}},
		{"release/archive/get", []string{`{"actorId":"a","releaseId":1}`}, []string{`{"actorId":"a"}`}},
		{"application/install/preview", []string{`{"fileName":"x.graph"}`, `{"fileName":"x.graph","rootRef":"r","actorId":"a"}`},
			[]string{`{}`, `{"fileName":""}`}},
		{"application/install", []string{`{"fileName":"x.graph","ref":"order-intake","title":"Order intake","members":[{"ref":"crm.deal","type":"form","strategy":"reuse"}],"authorize":["order-intake"]}`},
			[]string{`{"fileName":"x.graph","title":"T"}`, `{"fileName":"x.graph","ref":"abcde","title":"T","members":[{"ref":"r","type":"form","strategy":"update"}]}`,
				`{"fileName":"x.graph","ref":"abcde","title":"T","members":[{"ref":"r","strategy":"reuse"}]}`}},
		{"application/upgrade", []string{`{"actorId":"a","fileName":"x.graph","dataPolicy":"keep","members":[{"ref":"r","type":"form","strategy":"update"}]}`},
			[]string{`{"actorId":"a","fileName":"x.graph"}`, `{"actorId":"a","fileName":"x.graph","dataPolicy":"merge"}`}},
	} {
		schema, err := ResourcesInputSchema(tc.method)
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

// A drifted projection (another scope, a param more or less, a result field gone) fails closed.
func TestResourcesContractDriftFailsClosed(t *testing.T) {
	original := Resources
	defer func() { Resources = original; resourcesOnce = sync.Once{}; resourcesErr = nil; resourcesSchemas = nil }()
	for _, mutate := range []func(string) string{
		func(s string) string {
			return strings.Replace(s, `"x-scope": "actors.management"`, `"x-scope": "actors.readonly"`, 1)
		},
		func(s string) string { return strings.Replace(s, `"name": "dataPolicy"`, `"name": "policy"`, 1) },
		func(s string) string { return strings.Replace(s, `"downloadUrl"`, `"url"`, 1) },
	} {
		Resources = []byte(mutate(string(original)))
		resourcesOnce, resourcesErr, resourcesSchemas = sync.Once{}, nil, nil
		if _, err := ResourcesInputSchema("application/install"); err == nil {
			t.Error("drifted contract accepted")
		}
	}
}
