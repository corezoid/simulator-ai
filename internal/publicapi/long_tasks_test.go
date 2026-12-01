package publicapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/contracts"
)

const longTaskJSON = `{"id":"7","kind":"migration","title":"Vodafone","status":"running","stage":"source 1 of 2","percent":35,` +
	`"layer":{"id":"L","title":"DTO"},"taskActorId":"ev1","sources":[{"id":"s1","kind":"url","label":"vodafone.ua","status":"building"}],` +
	`"usage":{"costUsd":2.5},"capUsd":15,"createdAt":1,"updatedAt":2,"canCancel":true}`

func TestPrepareLongTaskMapsRequestAndResult(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string {
		return `{"draftId":"d1","kind":"migration","title":"Vodafone","layer":null,"sources":[{"id":"s1","kind":"url","label":"vodafone.ua","status":"ready"},` +
			`{"id":"s2","kind":"text","label":"notes","status":"ready"}],"estimate":{"seconds":2400,"usd":8.1,"rough":false,` +
			`"entities":[{"kind":"holes","label":"Template holes","total":104,"matched":98},{"kind":"actors","total":18,"matched":15}],` +
			`"notes":"the price list repeats the site"},"capUsd":15,"expiresAt":1764500000000,"estimating":true,"estimateUntil":1764498395000}`
	})
	got, err := c.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "migration", Title: "Vodafone", Sources: []LongTaskSourceInput{
		{Kind: "url", URL: " https://www.vodafone.ua/\n"}, {Kind: "text", Text: "notes"}}}) // sim-api trims a url: sent trimmed
	if err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0].Method != "ai/long_task/prepare" {
		t.Fatalf("calls %v", *calls)
	}
	params := (*calls)[0].Params
	sources, _ := params["sources"].([]any)
	first, _ := sources[0].(map[string]any)
	if len(params) != 4 || params["accId"] != "ws" || params["kind"] != "migration" || params["title"] != "Vodafone" || len(sources) != 2 ||
		len(first) != 2 || first["url"] != "https://www.vodafone.ua/" {
		t.Fatalf("params %v", params)
	}
	if _, sent := params["layerId"]; sent {
		t.Fatal("layerId sent without one: a new layer from the template is the backend's default")
	}
	if got.DraftID != "d1" || got.Layer != nil || got.Estimate.USD != 8.1 || got.CapUSD != 15 ||
		len(got.Estimate.Entities) != 2 || got.Estimate.Entities[0] != (LongTaskEstimateEntity{Kind: "holes", Label: "Template holes", Total: 104, Matched: 98}) ||
		got.Estimate.Entities[1] != (LongTaskEstimateEntity{Kind: "actors", Total: 18, Matched: 15}) || got.Estimate.Notes != "the price list repeats the site" ||
		!got.Estimating || got.EstimateUntil != 1764498395000 {
		t.Fatalf("draft %+v", got)
	}
}

func TestPrepareLongTaskRefusesBeforeCalling(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string { return `{}` })
	url := []LongTaskSourceInput{{Kind: "url", URL: "https://a.example"}}
	many := make([]LongTaskSourceInput, 51)
	for i := range many {
		many[i] = LongTaskSourceInput{Kind: "text", Text: "x"}
	}
	for _, in := range []LongTaskPrepareInput{
		{Kind: "audit", Title: "T", Sources: url}, {Kind: "migration", Sources: url}, {Kind: "migration", Title: "T"},
		{Kind: "migration", Title: strings.Repeat("t", 201), Sources: url},
		{Kind: "migration", Title: "T", LayerID: " ", Sources: url}, {Kind: "migration", Title: "T", LayerID: " L", Sources: url}, {Kind: "migration", Title: "T", Sources: many},
		{Kind: "migration", Title: "T", Sources: []LongTaskSourceInput{{Kind: "url", URL: "file:///etc/passwd"}}},
		{Kind: "migration", Title: "T", Sources: []LongTaskSourceInput{{Kind: "url", URL: "vodafone.ua"}}},
		{Kind: "migration", Title: "T", Sources: []LongTaskSourceInput{{Kind: "url", URL: "https://user:pw@a.example"}}},
		{Kind: "migration", Title: "T", Sources: []LongTaskSourceInput{{Kind: "text", Text: strings.Repeat("ї", 100001)}}}, // 200002 bytes
		{Kind: "migration", Title: "T", Sources: []LongTaskSourceInput{{Kind: "text", Text: "  "}}},
		{Kind: "migration", Title: "T", Sources: []LongTaskSourceInput{{Kind: "text", Text: "x", URL: "https://a.example"}}},
		{Kind: "migration", Title: "T", Sources: []LongTaskSourceInput{{Kind: "attachment"}}},
		{Kind: "migration", Title: "T", Sources: []LongTaskSourceInput{{Kind: "file", Text: "x"}}},
	} {
		if _, err := c.PrepareLongTask(context.Background(), in); err == nil {
			t.Errorf("%+v accepted", in)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("calls %v", *calls)
	}
	read, err := New(Config{Origin: "http://127.0.0.1:1", Workspace: "ws", Profile: "graph-read", APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = read.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "migration", Title: "T", Sources: url}); err == nil {
		t.Fatal("prepared outside the console profiles")
	}
}

func TestPrepareLongTaskChecksTheResult(t *testing.T) {
	for _, answer := range []string{`{"kind":"migration","sources":[{"id":"s"}]}`, `{"draftId":"d","kind":"other","sources":[{"id":"s"}]}`,
		`{"draftId":"d","kind":"migration","sources":[]}`, `{"draftId":"d","kind":"migration","layer":null,"sources":[{"id":"s"}]}`,
		`{"draftId":"d","kind":"migration","layer":{"id":"L2","title":"x"},"sources":[{"id":"s"}]}`} {
		c, _ := rpcBackend(t, func(string) string { return answer })
		if _, err := c.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "migration", Title: "T", LayerID: "L",
			Sources: []LongTaskSourceInput{{Kind: "attachment", AttachmentID: 7}}}); err == nil {
			t.Errorf("%s accepted", answer)
		}
	}
	c, _ := rpcBackend(t, func(string) string {
		return `"error":{"code":-32003,"message":"access denied: a long task is prepared only by an AI Console turn; the person confirms it","data":{"reason":"accessDenied"}}`
	})
	if _, err := c.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "migration", Title: "T",
		Sources: []LongTaskSourceInput{{Kind: "text", Text: "x"}}}); err == nil || !strings.Contains(err.Error(), "only by an AI Console turn") {
		t.Fatalf("backend refusal: %v", err)
	}
}

func TestLongTaskReadsAndCancel(t *testing.T) {
	c, calls := rpcBackend(t, func(method string) string {
		if method == "ai/long_task/list" {
			return `{"list":[` + longTaskJSON + `]}`
		}
		return longTaskJSON
	})
	ctx := context.Background()
	got, err := c.GetLongTask(ctx, LongTaskIDInput{TaskID: "7"})
	if err != nil || got.Status != "running" || got.Percent != 35 || got.Usage.CostUSD != 2.5 || got.Layer == nil || got.Layer.ID != "L" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err = c.CancelLongTask(ctx, LongTaskIDInput{TaskID: "7"}); err != nil {
		t.Fatal(err)
	}
	if _, err = c.GetLongTask(ctx, LongTaskIDInput{TaskID: "8"}); err == nil {
		t.Fatal("another task's answer accepted")
	}
	list, err := c.ListLongTasks(ctx, LongTaskListInput{Status: []string{"running", "waiting_input"}})
	if err != nil || len(list.List) != 1 {
		t.Fatalf("%+v %v", list, err)
	}
	if _, err = c.ListLongTasks(ctx, LongTaskListInput{}); err != nil {
		t.Fatal(err)
	}
	var methods []string
	for _, call := range *calls {
		methods = append(methods, call.Method)
		if call.Params["accId"] != "ws" {
			t.Fatalf("no workspace: %v", call.Params)
		}
	}
	if strings.Join(methods, ",") != "ai/long_task/get,ai/long_task/cancel,ai/long_task/get,ai/long_task/list,ai/long_task/list" {
		t.Fatal(methods)
	}
	if p := (*calls)[3].Params; len(p) != 3 || p["limit"] != float64(20) || len(p["status"].([]any)) != 2 {
		t.Fatalf("list params %v", p)
	}
	if p := (*calls)[4].Params; p["limit"] != float64(20) || p["status"] != nil {
		t.Fatalf("default list params %v", p)
	}
	for _, in := range []LongTaskListInput{{Status: []string{"done"}}, {Status: []string{}}, {Status: []string{"paused"}},
		{Status: []string{"running", "running"}}, {Status: []string{"active", "completed"}}, {Status: []string{"all", "active"}},
		{Limit: 51}, {Offset: -1}} {
		if _, err = c.ListLongTasks(ctx, in); err == nil {
			t.Errorf("%+v accepted", in)
		}
	}
	for _, id := range []string{"", " ", " 7", "7 ", "07", "+7", "0", "-7", "t1", strings.Repeat("7", 256)} {
		if _, err = c.GetLongTask(ctx, LongTaskIDInput{TaskID: id}); err == nil {
			t.Errorf("taskId %q accepted", id)
		}
		if _, err = c.CancelLongTask(ctx, LongTaskIDInput{TaskID: id}); err == nil {
			t.Errorf("cancel %q accepted", id)
		}
	}
	if len(*calls) != 5 {
		t.Fatalf("refused inputs reached the backend: %d calls", len(*calls))
	}
	if _, err = c.ListLongTasks(ctx, LongTaskListInput{Limit: 1, Status: []string{"all"}}); err != nil {
		t.Fatal(err)
	}
	if p := (*calls)[5].Params; fmt.Sprint(p["status"]) != "[all]" {
		t.Fatalf("all goes as a list of one: %v", p)
	}
	tooMany, _ := rpcBackend(t, func(string) string { return `{"list":[` + longTaskJSON + `,` + longTaskJSON + `]}` })
	if _, err = tooMany.ListLongTasks(ctx, LongTaskListInput{Limit: 1}); err == nil {
		t.Fatal("a page longer than limit accepted")
	}
}

// The list tool offers exactly the filters the client accepts, and source kinds are the contract's.
func TestLongTaskEnumsMatchTheContract(t *testing.T) {
	schemas, err := contracts.LongTaskSchemas()
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		Properties struct {
			Status struct {
				Items struct{ Enum []string } `json:"items"`
			} `json:"status"`
		} `json:"properties"`
	}
	var prepare struct {
		Properties struct {
			Sources struct {
				Items struct {
					Properties struct {
						Kind struct{ Enum []string } `json:"kind"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"sources"`
		} `json:"properties"`
	}
	if err = json.Unmarshal(schemas["ai/long_task/list"].Input, &list); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(schemas["ai/long_task/prepare"].Input, &prepare); err != nil {
		t.Fatal(err)
	}
	for _, s := range list.Properties.Status.Items.Enum {
		if !validLongTaskStatus([]string{s}) {
			t.Errorf("the list tool offers %s, which the client refuses", s)
		}
	}
	if len(list.Properties.Status.Items.Enum) != len(contracts.LongTaskStatuses)+2 ||
		!reflect.DeepEqual(prepare.Properties.Sources.Items.Properties.Kind.Enum, contracts.LongTaskSourceKinds) {
		t.Fatalf("status %v, source kinds %v", list.Properties.Status.Items.Enum, prepare.Properties.Sources.Items.Properties.Kind.Enum)
	}
}

func TestLongTaskMessageAndSources(t *testing.T) {
	answer := `{"delivered":"steer","sources":[{"id":"s3","kind":"attachment","label":"prices.xlsx","status":"queued"}]}`
	c, calls := rpcBackend(t, func(method string) string {
		if method == "ai/long_task/source/add" {
			return `{"sources":[{"id":"s4","kind":"url","label":"a.example","status":"skipped","duplicateOf":"s1"}]}`
		}
		return answer
	})
	ctx := context.Background()
	got, err := c.MessageLongTask(ctx, LongTaskMessageInput{TaskID: "7", Text: " Also read the price list\n", AttachmentIDs: []int64{3}})
	if err != nil || got.Delivered != "steer" || len(got.Sources) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	added, err := c.AddLongTaskSources(ctx, LongTaskSourcesInput{TaskID: "7", Sources: []LongTaskSourceInput{{Kind: "url", URL: "https://a.example"}}})
	if err != nil || added.Sources[0].DuplicateOf != "s1" {
		t.Fatalf("%+v %v", added, err)
	}
	if p := (*calls)[0].Params; (*calls)[0].Method != "ai/long_task/message" || p["text"] != "Also read the price list" || len(p["attachmentIds"].([]any)) != 1 {
		t.Fatalf("message %v", (*calls)[0])
	}
	if (*calls)[1].Method != "ai/long_task/source/add" || len((*calls)[1].Params) != 3 {
		t.Fatalf("source/add %v", (*calls)[1])
	}
	for _, in := range []LongTaskMessageInput{{Text: "x"}, {TaskID: "7"}, {TaskID: "7", Text: " "}, {TaskID: "7", Text: strings.Repeat("x", 16385)},
		{TaskID: "7", Text: strings.Repeat("ї", 8193)}, // 16386 bytes: sim-api counts bytes
		{TaskID: "7", Text: "x", AttachmentIDs: []int64{0}}} {
		if _, err = c.MessageLongTask(ctx, in); err == nil {
			t.Errorf("%+v accepted", in)
		}
	}
	if _, err = c.AddLongTaskSources(ctx, LongTaskSourcesInput{TaskID: "7"}); err == nil {
		t.Error("no sources accepted")
	}
	if len(*calls) != 2 {
		t.Fatalf("refused inputs reached the backend: %d calls", len(*calls))
	}
	answer = `{"delivered":"lost","sources":[]}`
	if _, err = c.MessageLongTask(ctx, LongTaskMessageInput{TaskID: "7", Text: "x"}); err == nil {
		t.Fatal("an unknown delivery accepted")
	}
}

// The Go input and result types carry exactly the fields of the pinned params and results, at every
// level, with matching JSON types: a re-pin that renames, adds, drops or retypes a field anywhere
// (an estimate's usd, a source's attachmentId) fails here before the agent gets a refused call or
// a silently shorter answer.
func TestLongTaskTypesMatchTheContract(t *testing.T) {
	schemas, err := contracts.LongTaskSchemas()
	if err != nil {
		t.Fatal(err)
	}
	for method, types := range map[string][2]any{
		"ai/long_task/prepare":    {LongTaskPrepareInput{}, LongTaskDraft{}},
		"ai/long_task/get":        {LongTaskIDInput{}, LongTask{}},
		"ai/long_task/cancel":     {LongTaskIDInput{}, LongTask{}},
		"ai/long_task/list":       {LongTaskListInput{}, LongTaskList{}},
		"ai/long_task/message":    {LongTaskMessageInput{}, LongTaskMessageResult{}},
		"ai/long_task/source/add": {LongTaskSourcesInput{}, LongTaskSourcesResult{}},
	} {
		for i, raw := range []json.RawMessage{schemas[method].Input, schemas[method].Result} {
			var schema map[string]any
			if err = json.Unmarshal(raw, &schema); err != nil {
				t.Fatal(err)
			}
			for _, problem := range schemaMismatch(schema, reflect.TypeOf(types[i]), method) {
				t.Error(problem)
			}
		}
	}
	// The walker itself notices a renamed nested field.
	if len(schemaMismatch(map[string]any{"type": "object", "properties": map[string]any{"usd": map[string]any{"type": "number"}}},
		reflect.TypeOf(struct {
			Cost float64 `json:"cost"`
		}{}), "x")) == 0 {
		t.Fatal("schemaMismatch missed a renamed field")
	}
}

// schemaMismatch walks a JSON schema and a Go type together and names every difference.
func schemaMismatch(schema map[string]any, typ reflect.Type, path string) []string {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	types := map[string]bool{}
	switch v := schema["type"].(type) {
	case string:
		types[v] = true
	case []any:
		for _, x := range v {
			s, _ := x.(string)
			types[s] = true
		}
	}
	want := map[reflect.Kind]string{reflect.String: "string", reflect.Bool: "boolean", reflect.Float64: "number",
		reflect.Int: "integer", reflect.Int64: "integer", reflect.Slice: "array", reflect.Struct: "object"}[typ.Kind()]
	if !types[want] {
		return []string{fmt.Sprintf("%s: schema %v, Go %s", path, schema["type"], typ)}
	}
	switch typ.Kind() {
	case reflect.Slice:
		items, _ := schema["items"].(map[string]any)
		return schemaMismatch(items, typ.Elem(), path+"[]")
	case reflect.Struct:
		props, _ := schema["properties"].(map[string]any)
		var out []string
		seen := map[string]bool{}
		for i := range typ.NumField() {
			name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
			seen[name] = true
			sub, ok := props[name].(map[string]any)
			if !ok {
				out = append(out, fmt.Sprintf("%s.%s: in Go, not in the contract", path, name))
				continue
			}
			out = append(out, schemaMismatch(sub, typ.Field(i).Type, path+"."+name)...)
		}
		for name := range props {
			if !seen[name] {
				out = append(out, fmt.Sprintf("%s.%s: in the contract, not in Go", path, name))
			}
		}
		return out
	}
	return nil
}

// A stand without long tasks configured answers every method notConfigured; the reason reaches the
// agent as sent, not as remote_error.
func TestLongTaskNotConfigured(t *testing.T) {
	c, _ := rpcBackend(t, func(string) string {
		return `"error":{"code":-32000,"message":"AI long tasks are not configured","data":{"reason":"notConfigured"}}`
	})
	_, err := c.ListLongTasks(context.Background(), LongTaskListInput{})
	var api *APIError
	if !errors.As(err, &api) || api.Reason != "notConfigured" {
		t.Fatalf("reason lost: %v", err)
	}
}
