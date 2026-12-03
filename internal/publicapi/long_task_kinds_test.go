package publicapi

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

const longTaskKindsJSON = `{"list":[{"id":"extraction","title":"Екстракція даних","targets":["template","scratch","layer"],"defaultTarget":"template",` +
	`"templates":[{"ref":"tpl","title":"Template"}],"estimate":true,"manifest":{"id":"extraction","title":"Data extraction",` +
	`"description":"Moves facts into the twin.","i18n":{"uk":{"title":"Екстракція даних","description":"Переносить факти."}},` +
	`"inputs":{"target":{"required":true,"description":"Where the facts go."},"sources":{"required":true,"description":"What they come from."}},` +
	`"clarify":[{"id":"target","question":"Template, scratch or a layer?","when":"not said","default":"the kind's default"},` +
	`{"id":"subject","question":"Whose twin?","required":false}]}},` +
	`{"id":"probe","title":"Probe","targets":["none"],"defaultTarget":"none","templates":[],"estimate":false,"manifest":null}]}`

func TestLongTaskKinds(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string { return longTaskKindsJSON })
	got, err := c.LongTaskKinds(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0].Method != "ai/long_task/kinds" || len((*calls)[0].Params) != 1 || (*calls)[0].Params["accId"] != "ws" {
		t.Fatalf("calls %v", *calls)
	}
	if len(got.List) != 2 || got.List[0].DefaultTarget != "template" || got.List[0].Templates[0] != (LongTaskTemplate{"tpl", "Template"}) ||
		!got.List[0].Estimate || string(got.List[1].Manifest) != "null" {
		t.Fatalf("%+v", got)
	}
	for _, answer := range []string{
		`{"list":[{"id":"","targets":["none"],"defaultTarget":"none"}]}`,
		`{"list":[{"id":"a","targets":["none"],"defaultTarget":"none"},{"id":"a","targets":["none"],"defaultTarget":"none"}]}`,
		`{"list":[{"id":"a","targets":[],"defaultTarget":"none"}]}`,
		`{"list":[{"id":"a","targets":["layer"],"defaultTarget":"none"}]}`,
	} {
		bad, _ := rpcBackend(t, func(string) string { return answer })
		if _, err = bad.LongTaskKinds(context.Background()); err == nil {
			t.Errorf("%s accepted", answer)
		}
	}
	empty, _ := rpcBackend(t, func(string) string { return `{"list":null}` })
	if list, err := empty.LongTaskKinds(context.Background()); err != nil || list.List == nil {
		t.Fatalf("no kinds: %+v %v", list, err)
	}
	read, err := New(Config{Origin: "http://127.0.0.1:1", Workspace: "ws", Profile: "graph-read", APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = read.LongTaskKinds(context.Background()); err == nil {
		t.Fatal("kinds listed outside the console profiles")
	}
}

// The manifest is read as long-hermes-profiles writes kind.yaml (inputs by name, clarify objects),
// and as sim-api's brief sketches it (inputs a list, clarify strings); a key of another shape drops
// only itself.
func TestReadLongTaskManifest(t *testing.T) {
	var list LongTaskKindList
	if err := json.Unmarshal([]byte(longTaskKindsJSON), &list); err != nil {
		t.Fatal(err)
	}
	m, ok := ReadLongTaskManifest(list.List[0].Manifest)
	no := false
	if !ok || m.ID != "extraction" || m.Description != "Moves facts into the twin." || m.I18n["uk"].Title != "Екстракція даних" ||
		!reflect.DeepEqual(m.Inputs, []LongTaskManifestInput{{"sources", true, "What they come from."}, {"target", true, "Where the facts go."}}) ||
		!reflect.DeepEqual(m.Clarify, []LongTaskClarification{{ID: "target", Question: "Template, scratch or a layer?", When: "not said", Default: "the kind's default"},
			{ID: "subject", Question: "Whose twin?", Required: &no}}) {
		t.Fatalf("%+v", m)
	}
	if _, ok = ReadLongTaskManifest(list.List[1].Manifest); ok {
		t.Fatal("a null manifest read as one")
	}
	if _, ok = ReadLongTaskManifest(json.RawMessage(`[1]`)); ok {
		t.Fatal("an array read as a manifest")
	}
	m, ok = ReadLongTaskManifest(json.RawMessage(`{"title":7,"description":"d","i18n":"uk","inputs":[{"name":"sources","required":true}],` +
		`"clarify":["Which files?",{"question":""},{"question":3},"  "]}`))
	if !ok || m.Title != "" || m.Description != "d" || m.I18n != nil || len(m.Inputs) != 1 || m.Inputs[0].Name != "sources" ||
		len(m.Clarify) != 1 || m.Clarify[0].Question != "Which files?" {
		t.Fatalf("%+v", m)
	}
	if m, _ = ReadLongTaskManifest(json.RawMessage(`{"inputs":["url","text"]}`)); m.Inputs != nil {
		t.Fatalf("inputs of strings: %+v", m.Inputs)
	}
}
