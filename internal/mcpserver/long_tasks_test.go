package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/mark3labs/mcp-go/server"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

var longTaskToolNames = []string{"long_task_kinds", "long_task_prepare", "long_task_get", "long_task_list", "long_task_message",
	"long_task_add_source", "long_task_cancel"}

// longTaskServer is console-full over a canned sim-api that answers each ai/long_task/* method.
func longTaskServer(t *testing.T, answers map[string]string) (*server.MCPServer, *[]string) {
	t.Helper()
	var methods []string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID     string `json:"id"`
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
		}
		methods = append(methods, q.Method)
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,%s}`, q.ID, answers[q.Method])
	}))
	t.Cleanup(backend.Close)
	client, err := publicapi.New(publicapi.Config{Origin: backend.URL, Workspace: "workspace", Authorization: "Simulator run", Profile: "console-full"})
	if err != nil {
		t.Fatal(err)
	}
	return New(client), &methods
}

func callLongTaskTool(t *testing.T, s *server.MCPServer, name, args string) string {
	t.Helper()
	out, err := json.Marshal(s.HandleMessage(context.Background(), json.RawMessage(fmt.Sprintf(
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args))))
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestLongTaskTools(t *testing.T) {
	task := `"result":{"id":"7","kind":"extraction","title":"Vodafone","status":"running","stage":"source 1 of 2","percent":35,` +
		`"layer":null,"taskActorId":"ev1","sources":[{"id":"s1","kind":"url","label":"vodafone.ua","status":"building"}],` +
		`"usage":{"costUsd":2.5},"capUsd":15,"createdAt":1,"updatedAt":2,"canCancel":true}`
	sources := `[{"id":"s2","kind":"text","label":"notes","status":"skipped","duplicateOf":"s1"}]`
	s, methods := longTaskServer(t, map[string]string{
		"ai/long_task/kinds": `"result":{"list":[{"id":"extraction","title":"Extraction","targets":["template","scratch"],"defaultTarget":"template",` +
			`"templates":[{"ref":"tpl","title":"Template"}],"estimate":true,"manifest":{"id":"extraction","description":"Moves facts.",` +
			`"inputs":{"sources":{"required":true,"description":"Files","accepts":["url","file"]}},"clarify":[{"id":"target","question":"Which template?"},` +
			`{"id":"scope","question":"What?","type":"multiselect","options":[{"id":"people","label":"People"}],"default":["people"]},` +
			`{"id":"deep","question":"Deep?","type":"boolean","default":true}]}}]}`,
		"ai/long_task/prepare": `"result":{"draftId":"d1","kind":"extraction","title":"Vodafone","target":{"mode":"scratch"},"sources":` + sources +
			`,"estimate":{"seconds":2400,"usd":8.1,"rough":true},"capUsd":15,"expiresAt":1764500000000,"params":{"scope":["people"],"deep":true}}`,
		"ai/long_task/get":        task,
		"ai/long_task/cancel":     task,
		"ai/long_task/list":       `"result":{"list":[` + strings.TrimPrefix(task, `"result":`) + `]}`,
		"ai/long_task/message":    `"result":{"delivered":"inbox","sources":` + sources + `}`,
		"ai/long_task/source/add": `"result":{"sources":` + sources + `}`,
	})
	tools := s.ListTools()
	for _, tc := range []struct {
		tool, args, method, want string
	}{
		{"long_task_kinds", `{"lang":"uk"}`, "ai/long_task/kinds", `"type":"boolean","default":true,"required":true`},
		{"long_task_prepare", `{"kind":"extraction","title":"Vodafone","target":{"mode":"scratch"},"sources":[{"kind":"url","url":"https://www.vodafone.ua/"},{"kind":"text","text":"notes"}],` +
			`"params":{"scope":["people"],"deep":true}}`, "ai/long_task/prepare", `"params":{"deep":true,"scope":["people"]}`},
		{"long_task_get", `{"taskId":"7"}`, "ai/long_task/get", `"status":"running"`},
		{"long_task_list", `{"status":["running"]}`, "ai/long_task/list", `"list":[{`},
		{"long_task_message", `{"taskId":"7","text":"Also read the price list","attachmentIds":[3]}`, "ai/long_task/message", `"delivered":"inbox"`},
		{"long_task_add_source", `{"taskId":"7","sources":[{"kind":"attachment","attachmentId":3}]}`, "ai/long_task/source/add", `"duplicateOf":"s1"`},
		{"long_task_cancel", `{"taskId":"7"}`, "ai/long_task/cancel", `"canCancel":true`},
	} {
		before := len(*methods)
		out := callLongTaskTool(t, s, tc.tool, tc.args)
		if strings.Contains(out, `"isError":true`) || !strings.Contains(out, tc.want) {
			t.Fatalf("%s: %s", tc.tool, out)
		}
		if got := (*methods)[before:]; len(got) != 1 || got[0] != tc.method {
			t.Fatalf("%s called %v", tc.tool, got)
		}
		var envelope struct {
			Result struct {
				Structured any `json:"structuredContent"`
			} `json:"result"`
		}
		var schema any
		if err := json.Unmarshal([]byte(out), &envelope); err != nil {
			t.Fatal(err)
		}
		raw := tools[tc.tool].Tool.RawOutputSchema
		if raw == nil {
			raw, _ = json.Marshal(tools[tc.tool].Tool.OutputSchema)
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		compiler := jsonschema.NewCompiler()
		if err := compiler.AddResource("https://test.example/"+tc.tool, schema); err != nil {
			t.Fatal(err)
		}
		validator, err := compiler.Compile("https://test.example/" + tc.tool)
		if err != nil {
			t.Fatal(err)
		}
		if err = validator.Validate(envelope.Result.Structured); err != nil {
			t.Fatalf("%s: %v", tc.tool, err)
		}
	}
	before := len(*methods)
	for _, tc := range [][2]string{
		{"long_task_kinds", `{"lang":"ukr"}`},
		{"long_task_prepare", `{"kind":"extraction","title":"T","target":{"mode":"scratch","layerId":"L"},"sources":[{"kind":"text","text":"x"}]}`},
		{"long_task_prepare", `{"kind":"extraction","title":"T","sources":[{"kind":"text","text":"x"}],"params":{"depth":3}}`},
		// The server does not validate arguments against the input schema: a number and target as a key are
		// refused by the client's own check (longTaskParams) before any call; the schema tells the host the same.
		{"long_task_prepare", `{"kind":"extraction","title":"T","sources":[{"kind":"text","text":"x"}],"params":{"target":"layer"}}`},
		{"long_task_get", `{}`},
		{"long_task_list", `{"status":["done"]}`},
		{"long_task_message", `{"taskId":"7"}`},
		{"long_task_add_source", `{"taskId":"7","sources":[{"kind":"url","url":"ftp://a.example"}]}`},
		{"long_task_cancel", `{"taskId":"7","accId":"other"}`},
	} {
		if out := callLongTaskTool(t, s, tc[0], tc[1]); !strings.Contains(out, `"isError":true`) && !strings.Contains(out, `"error":`) {
			t.Errorf("%s accepted %s: %s", tc[0], tc[1], out)
		}
	}
	if len(*methods) != before {
		t.Fatalf("refused arguments reached the backend: %v", (*methods)[before:])
	}
}

// Reads are read-only, every write is non-destructive except cancel, and prepare says the person
// starts the task: the agent must never report it running before Confirm.
func TestLongTaskAnnotationsAndDescriptions(t *testing.T) {
	tools := consoleTools(t, "console-full").ListTools()
	for _, name := range longTaskToolNames {
		tool, ok := tools[name]
		if !ok {
			t.Fatalf("%s missing from console-full", name)
		}
		a := tool.Tool.Annotations
		read := name == "long_task_kinds" || name == "long_task_get" || name == "long_task_list"
		if *a.ReadOnlyHint != read || *a.DestructiveHint != (name == "long_task_cancel") || *a.IdempotentHint != (read || name == "long_task_cancel") {
			t.Errorf("%s annotations %+v", name, a)
		}
		if !strings.Contains(tool.Tool.Description, "long") && !strings.Contains(tool.Tool.Description, "Long") {
			t.Errorf("%s description does not say long task", name)
		}
	}
	prepare := tools["long_task_prepare"].Tool.Description
	for _, must := range []string{"DRAFT", "PERSON clicks Confirm", "Підтвердити", "never say the task is started", "ONE prepare per turn",
		"request's attachments", "notConfigured", "notAvailable", "never null", "must be answered"} {
		if !strings.Contains(prepare, must) {
			t.Errorf("long_task_prepare description lacks %q", must)
		}
	}
	if !strings.Contains(tools["long_task_add_source"].Tool.Description, "get their yes first") ||
		!strings.Contains(tools["long_task_list"].Tool.Description, "NOT completed") {
		t.Error("add_source must ask before more paid work; list must say active leaves completed out")
	}
}

// long_task_kinds tells each kind as its profile describes it, in the person's language where the
// profile has it; a kind without a manifest (or with another kind's) keeps only sim-api's knobs.
func TestDescribeLongTaskKinds(t *testing.T) {
	list := publicapi.LongTaskKindList{List: []publicapi.LongTaskKind{
		{ID: "extraction", Title: "Data extraction", Targets: []string{"template", "layer"}, DefaultTarget: "template",
			Templates: []publicapi.LongTaskTemplate{{Ref: "tpl", Title: "Template"}}, Manifest: json.RawMessage(`{"id":"extraction",` +
				`"title":"Extraction","description":"Moves facts.","i18n":{"uk":{"title":"Екстракція","description":"Переносить факти."},` +
				`"de":{"title":"Extraktion"}},"inputs":{"sources":{"required":true,"description":"Files"}},"clarify":[{"id":"target","question":"Which?"}]}`)},
		{ID: "probe", Title: "", Targets: []string{"none"}, DefaultTarget: "none", Manifest: json.RawMessage(`null`)},
		{ID: "other", Title: "Other", Targets: []string{"none"}, DefaultTarget: "none", Manifest: json.RawMessage(`{"id":"extraction","description":"Not mine."}`)},
	}}
	en := describeLongTaskKinds(list, "")
	if k := en.Kinds[0]; k.Title != "Data extraction" || k.Description != "Moves facts." || len(k.Inputs) != 1 || k.Inputs[0].Name != "sources" ||
		len(k.Clarify) != 1 || k.Clarify[0].Question != "Which?" || k.DefaultTarget != "template" || k.Templates[0].Ref != "tpl" {
		t.Fatalf("%+v", k)
	}
	if k := en.Kinds[1]; k.Title != "probe" || k.Description != "" || k.Inputs != nil || k.Clarify != nil || k.Targets[0] != "none" {
		t.Fatalf("no manifest: %+v", k)
	}
	if k := en.Kinds[2]; k.Description != "" {
		t.Fatalf("another kind's manifest used: %+v", k)
	}
	if k := describeLongTaskKinds(list, "uk").Kinds[0]; k.Title != "Екстракція" || k.Description != "Переносить факти." {
		t.Fatalf("uk: %+v", k)
	}
	if k := describeLongTaskKinds(list, "de").Kinds[0]; k.Title != "Extraktion" || k.Description != "Moves facts." {
		t.Fatalf("de: %+v", k)
	}
	// typed mirrors the git-import kind's questions (long-hermes-profiles git-import/kind.yaml): branch
	// has no default (empty is the link's branch), scope defaults to two of its options.
	typed := publicapi.LongTaskKindList{List: []publicapi.LongTaskKind{{ID: "git-import", Title: "Import from Git", Targets: []string{"layer", "scratch"},
		DefaultTarget: "layer", Manifest: json.RawMessage(`{"id":"git-import","intro":"Reads the repository.",` +
			`"i18n":{"uk":{"title":"Імпорт з Git","intro":"Прочитає репозиторій.","clarify":{"scope":{"question":"Що перенести?","options":{"people":"Люди"}}}}},` +
			`"clarify":[{"id":"branch","question":"Which branch?","type":"text","required":false},` +
			`{"id":"scope","question":"What to bring over?","type":"multiselect","options":[{"id":"structure","label":"Structure"},` +
			`{"id":"people","label":"People"}],"default":["structure","people"],"required":false}]}`)}}}
	if k := describeLongTaskKinds(typed, "").Kinds[0]; k.Intro != "Reads the repository." || k.Clarify[1].Question != "What to bring over?" ||
		k.Clarify[1].Options[1].Label != "People" || k.Clarify[0].Type != "text" || k.Clarify[0].Default != nil || *k.Clarify[1].Required {
		t.Fatalf("typed: %+v", k)
	}
	uk := describeLongTaskKinds(typed, "uk").Kinds[0]
	if uk.Intro != "Прочитає репозиторій." || uk.Clarify[0].Question != "Which branch?" || uk.Clarify[1].Question != "Що перенести?" ||
		uk.Clarify[1].Type != "multiselect" || uk.Clarify[1].Options[0] != (publicapi.LongTaskClarifyOption{ID: "structure", Label: "Structure"}) ||
		uk.Clarify[1].Options[1] != (publicapi.LongTaskClarifyOption{ID: "people", Label: "Люди"}) {
		t.Fatalf("typed uk: %+v", uk)
	}
	if out, err := json.Marshal(uk); err != nil || !strings.Contains(string(out), `"default":["structure","people"]`) {
		t.Fatalf("typed default %s %v", out, err)
	}
	if out := describeLongTaskKinds(publicapi.LongTaskKindList{}, "uk"); out.Kinds == nil {
		t.Fatal("no kinds must be an empty list")
	}
}

// The long task tools name no kind, template or layer of their own: what a kind is for is its
// profile's (long_task_kinds).
func TestLongTaskDescriptionsNameNoKind(t *testing.T) {
	for name, d := range longTaskDescriptions {
		for _, word := range []string{"migration", "migrate", "extraction", "Adam", "DTO", "перенеси"} {
			if strings.Contains(d, word) {
				t.Errorf("%s names %q", name, word)
			}
		}
	}
}

// Only console-full has the long tasks: the plain console catalog has no budget for them, and the
// other profiles are not an AI Console run.
func TestLongTasksOnlyInConsoleFull(t *testing.T) {
	plain := consoleTools(t, "console").ListTools()
	for _, name := range longTaskToolNames {
		if _, ok := plain[name]; ok {
			t.Errorf("%s in the plain console catalog", name)
		}
	}
	for _, profile := range []string{"read", "graph-read", "graph-create", "smart-forms", "reactions-read"} {
		c, err := publicapi.New(publicapi.Config{Origin: "http://127.0.0.1:1", Workspace: "ws", Profile: profile, APIKey: "k"})
		if err != nil {
			t.Fatal(err)
		}
		for name := range New(c).ListTools() {
			if strings.HasPrefix(name, "long_task_") {
				t.Errorf("%s in %s", name, profile)
			}
		}
	}
}

// sim-api's refusals of params reach the agent in the tool result with their reason and message: a
// required question left unanswered (invalidParams params.<id>) and a kind whose questions cannot be
// read yet (notAvailable: prepare again shortly with the same params).
func TestLongTaskPrepareParamsRefusals(t *testing.T) {
	for reason, tc := range map[string]struct{ answer, message string }{
		"invalidParams": {`"error":{"code":-32602,"message":"invalid params: params.scope: required","data":{"reason":"invalidParams"}}`,
			"params.scope: required"},
		"notAvailable": {`"error":{"code":-32000,"message":"service not available: try again in a moment","data":{"reason":"notAvailable"}}`,
			"try again in a moment"},
	} {
		s, methods := longTaskServer(t, map[string]string{"ai/long_task/prepare": tc.answer})
		out := callLongTaskTool(t, s, "long_task_prepare", `{"kind":"k","title":"T","sources":[{"kind":"text","text":"x"}],"params":{"branch":"dev"}}`)
		if len(*methods) != 1 || !strings.Contains(out, `"isError":true`) || !strings.Contains(out, "reason="+reason) || !strings.Contains(out, tc.message) {
			t.Errorf("%s: %s", reason, out)
		}
	}
}
