package publicapi

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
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
		!reflect.DeepEqual(m.Inputs, []LongTaskManifestInput{{Name: "sources", Required: true, Description: "What they come from."},
			{Name: "target", Required: true, Description: "Where the facts go."}}) ||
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

// gitImportManifest is long-hermes-profiles git-import/kind.yaml (schemaVersion 2) as the profile's
// gateway serves it: its ids, types, options, defaults and required as the profile has them (branch
// has no default on purpose: an empty branch is the link's own), the words shortened.
const gitImportManifest = `{"schemaVersion":2,"id":"git-import","title":"Import from Git","toolGroups":["core","graph"],` +
	`"description":"Builds a public repository into the twin.","intro":"The assistant reads the public repository.",` +
	`"ui":{"icon":"git","order":20,"surfaces":["graph","console"],"stage":"beta"},` +
	`"i18n":{"uk":{"title":"Імпорт з Git","description":"Переносить репозиторій.","intro":"Асистент прочитає репозиторій.",` +
	`"clarify":{"sources":{"question":"Який репозиторій?"},"branch":{"question":"Яку гілку імпортувати?"},` +
	`"scope":{"question":"Що перенести?","options":{"structure":"Структура","people":"Люди","commits":"Історія"}}}}},` +
	`"inputs":{"sources":{"required":true,"description":"The repository link.","accepts":["url"]},` +
	`"target":{"required":false,"description":"Where it goes.","prefer":"layer"}},` +
	`"clarify":[{"id":"sources","question":"Which repository?","when":"no link"},` +
	`{"id":"target","question":"Open layer or new?","when":"on a graph","default":"the open layer","required":false},` +
	`{"id":"branch","question":"Which branch? Empty: the link's.","type":"text","required":false},` +
	`{"id":"scope","question":"What to bring over?","type":"multiselect","options":[{"id":"structure","label":"Structure"},` +
	`{"id":"people","label":"People"},{"id":"commits","label":"History"}],"default":["structure","people"],"required":false}]}`

// A typed question keeps its type, options and a default of its own shape (option ids): before
// CE-16514 a non-string default dropped the whole question.
func TestReadLongTaskManifestTypedQuestions(t *testing.T) {
	m, ok := ReadLongTaskManifest(json.RawMessage(gitImportManifest))
	no, yes := false, true
	if !ok || m.Intro != "The assistant reads the public repository." || m.I18n["uk"].Intro != "Асистент прочитає репозиторій." ||
		m.I18n["uk"].Clarify["scope"].Options["people"] != "Люди" || m.I18n["uk"].Clarify["branch"].Question != "Яку гілку імпортувати?" {
		t.Fatalf("%+v", m)
	}
	if !reflect.DeepEqual(m.Inputs, []LongTaskManifestInput{
		{Name: "sources", Required: true, Description: "The repository link.", Accepts: []string{"url"}},
		{Name: "target", Description: "Where it goes.", Prefer: "layer"}}) {
		t.Fatalf("inputs %+v", m.Inputs)
	}
	want := []LongTaskClarification{
		{ID: "sources", Question: "Which repository?", When: "no link"},
		{ID: "target", Question: "Open layer or new?", When: "on a graph", Default: "the open layer", Required: &no},
		{ID: "branch", Question: "Which branch? Empty: the link's.", Type: "text", Required: &no},
		{ID: "scope", Question: "What to bring over?", Type: "multiselect", Options: []LongTaskClarifyOption{{"structure", "Structure"},
			{"people", "People"}, {"commits", "History"}}, Default: []string{"structure", "people"}, Required: &no},
	}
	if !reflect.DeepEqual(m.Clarify, want) {
		t.Fatalf("clarify\n%+v\nwant\n%+v", m.Clarify, want)
	}
	// A synthetic manifest: each part of a question of another shape is left out alone, never the
	// question, and an item is typed only where sim-api takes it for a field (service_ai_longtask
	// fieldsOf): it decodes as one, its id is not sources or target, and it is the first of its id.
	m, _ = ReadLongTaskManifest(json.RawMessage(`{"i18n":{"uk":{"title":"T","clarify":{"a":{"question":"Q"},"b":7,"c":{"options":{"x":1,"y":"Y"}}}},"de":3},` +
		`"inputs":{"sources":{"required":true,"accepts":"url"},"target":7},"clarify":[` +
		`{"id":"a","question":"A?","type":"slider","default":"5"},{"id":"b","question":"B?","type":"boolean","default":"yes"},` +
		`{"id":"c","question":"C?","type":"multiselect","options":[{"id":"x","label":"X"},{"label":"no id"},5],"default":"x"},` +
		`{"id":"d","question":"D?","type":"text","options":[{"id":"x","label":"X"}],"required":null,"when":3},` +
		`{"id":"sources","question":"S?","type":"text"},{"id":"d","question":"D again?","type":"boolean"},` +
		`{"id":"g","question":"G?","type":"text","default":""},{"id":"h","question":"H?","type":"boolean","required":"no","default":true},` +
		`{"id":"history","question":"Include history?","type":"boolean","default":false},` +
		`{"id":"s","question":"Which?","type":"select","options":[{"id":"","label":"none"},{"id":"one","label":"One"}]},` +
		`{"id":"a","question":"A again?","type":"text"}]}`))
	if len(m.I18n) != 1 || m.I18n["uk"].Title != "T" || len(m.I18n["uk"].Clarify) != 2 || m.I18n["uk"].Clarify["a"].Question != "Q" ||
		!reflect.DeepEqual(m.I18n["uk"].Clarify["c"].Options, map[string]string{"y": "Y"}) ||
		!reflect.DeepEqual(m.Inputs, []LongTaskManifestInput{{Name: "sources", Required: true}}) {
		t.Fatalf("%+v", m)
	}
	want = []LongTaskClarification{
		{ID: "a", Question: "A?", Default: "5"},
		{ID: "b", Question: "B?", Type: "boolean", Required: &yes},
		{ID: "c", Question: "C?", Default: "x"},
		{ID: "d", Question: "D?", Type: "text", Required: &yes},
		{ID: "sources", Question: "S?"},
		{ID: "d", Question: "D again?"},
		{ID: "g", Question: "G?", Type: "text", Default: "", Required: &yes},
		{ID: "h", Question: "H?"},
		{ID: "history", Question: "Include history?", Type: "boolean", Default: false, Required: &yes},
		{ID: "s", Question: "Which?", Type: "select", Options: []LongTaskClarifyOption{{"one", "One"}}, Required: &yes},
		// "a" was claimed by the slider item above: sim-api takes an unknown type for a field too.
		{ID: "a", Question: "A again?"},
	}
	if !reflect.DeepEqual(m.Clarify, want) {
		t.Fatalf("clarify\n%+v\nwant\n%+v", m.Clarify, want)
	}
	// A present empty default is a default (sim-api: a required question with one need not be answered).
	if out, _ := json.Marshal(m.Clarify[6]); !strings.Contains(string(out), `"default":""`) {
		t.Fatalf("empty default lost: %s", out)
	}
}

// A secret question (a token) is typed, required by default, and never carries a default: the agent
// is told it is the card's to ask, never a params key.
func TestReadLongTaskManifestSecretQuestion(t *testing.T) {
	m, ok := ReadLongTaskManifest(json.RawMessage(`{"clarify":[` +
		`{"id":"token","question":"Access token","type":"secret","hint":"git-token","default":"never"},` +
		`{"id":"other","question":"Other key","type":"secret","required":false}]}`))
	if !ok || len(m.Clarify) != 2 {
		t.Fatalf("manifest: %+v", m)
	}
	token, other := m.Clarify[0], m.Clarify[1]
	if token.Type != "secret" || token.Required == nil || !*token.Required || token.Default != nil || token.Options != nil {
		t.Fatalf("token: %+v", token)
	}
	if other.Type != "secret" || other.Required == nil || *other.Required {
		t.Fatalf("other: %+v", other)
	}
}
