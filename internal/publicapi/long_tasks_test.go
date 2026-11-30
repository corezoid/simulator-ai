package publicapi

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/contracts"
)

const longTaskJSON = `{"id":"t1","kind":"migration","title":"Vodafone","status":"running","stage":"source 1 of 2","percent":35,` +
	`"layer":{"id":"L","title":"DTO"},"taskActorId":"ev1","sources":[{"id":"s1","kind":"url","label":"vodafone.ua","status":"building"}],` +
	`"usage":{"costUsd":2.5},"capUsd":15,"createdAt":1,"updatedAt":2,"canCancel":true}`

func TestPrepareLongTaskMapsRequestAndResult(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string {
		return `{"draftId":"d1","kind":"migration","title":"Vodafone","layer":null,"sources":[{"id":"s1","kind":"url","label":"vodafone.ua","status":"ready"},` +
			`{"id":"s2","kind":"text","label":"notes","status":"ready"}],"estimate":{"seconds":2400,"usd":8.1,"rough":false,"holes":104},"capUsd":15,"expiresAt":1764500000000}`
	})
	got, err := c.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "migration", Title: "Vodafone", Sources: []LongTaskSourceInput{
		{Kind: "url", URL: "https://www.vodafone.ua/"}, {Kind: "text", Text: "notes"}}})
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
	if got.DraftID != "d1" || got.Layer != nil || got.Estimate.USD != 8.1 || got.Estimate.Holes == nil || *got.Estimate.Holes != 104 || got.CapUSD != 15 {
		t.Fatalf("draft %+v", got)
	}
}

func TestPrepareLongTaskRefusesBeforeCalling(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string { return `{}` })
	url := []LongTaskSourceInput{{Kind: "url", URL: "https://a.example"}}
	many := make([]LongTaskSourceInput, 21)
	for i := range many {
		many[i] = LongTaskSourceInput{Kind: "text", Text: "x"}
	}
	for _, in := range []LongTaskPrepareInput{
		{Kind: "audit", Title: "T", Sources: url}, {Kind: "migration", Sources: url}, {Kind: "migration", Title: "T"},
		{Kind: "migration", Title: "T", LayerID: " ", Sources: url}, {Kind: "migration", Title: "T", Sources: many},
		{Kind: "migration", Title: "T", Sources: []LongTaskSourceInput{{Kind: "url", URL: "file:///etc/passwd"}}},
		{Kind: "migration", Title: "T", Sources: []LongTaskSourceInput{{Kind: "url", URL: "vodafone.ua"}}},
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
		`{"draftId":"d","kind":"migration","sources":[]}`} {
		c, _ := rpcBackend(t, func(string) string { return answer })
		if _, err := c.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "migration", Title: "T",
			Sources: []LongTaskSourceInput{{Kind: "attachment", AttachmentID: 7}}}); err == nil {
			t.Errorf("%s accepted", answer)
		}
	}
	c, _ := rpcBackend(t, func(string) string {
		return `"error":{"code":-32003,"message":"only an AI Console run prepares a long task","data":{"reason":"forbidden"}}`
	})
	if _, err := c.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "migration", Title: "T",
		Sources: []LongTaskSourceInput{{Kind: "text", Text: "x"}}}); err == nil || !strings.Contains(err.Error(), "only an AI Console run") {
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
	got, err := c.GetLongTask(ctx, LongTaskIDInput{TaskID: "t1"})
	if err != nil || got.Status != "running" || got.Percent != 35 || got.Usage.CostUSD != 2.5 || got.Layer == nil || got.Layer.ID != "L" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err = c.CancelLongTask(ctx, LongTaskIDInput{TaskID: "t1"}); err != nil {
		t.Fatal(err)
	}
	if _, err = c.GetLongTask(ctx, LongTaskIDInput{TaskID: "t2"}); err == nil {
		t.Fatal("another task's answer accepted")
	}
	list, err := c.ListLongTasks(ctx, LongTaskListInput{Status: []any{"running", "waiting_input"}})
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
	for _, in := range []LongTaskListInput{{Status: "done"}, {Status: []any{}}, {Status: []any{"paused"}}, {Status: 3}, {Limit: 51}, {Offset: -1}} {
		if _, err = c.ListLongTasks(ctx, in); err == nil {
			t.Errorf("%+v accepted", in)
		}
	}
	for _, id := range []string{"", " ", strings.Repeat("t", 256)} {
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
	got, err := c.MessageLongTask(ctx, LongTaskMessageInput{TaskID: "t1", Text: "Also read the price list", AttachmentIDs: []int64{3}})
	if err != nil || got.Delivered != "steer" || len(got.Sources) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	added, err := c.AddLongTaskSources(ctx, LongTaskSourcesInput{TaskID: "t1", Sources: []LongTaskSourceInput{{Kind: "url", URL: "https://a.example"}}})
	if err != nil || added.Sources[0].DuplicateOf != "s1" {
		t.Fatalf("%+v %v", added, err)
	}
	if p := (*calls)[0].Params; (*calls)[0].Method != "ai/long_task/message" || p["text"] != "Also read the price list" || len(p["attachmentIds"].([]any)) != 1 {
		t.Fatalf("message %v", (*calls)[0])
	}
	if (*calls)[1].Method != "ai/long_task/source/add" || len((*calls)[1].Params) != 3 {
		t.Fatalf("source/add %v", (*calls)[1])
	}
	for _, in := range []LongTaskMessageInput{{Text: "x"}, {TaskID: "t1"}, {TaskID: "t1", Text: " "}, {TaskID: "t1", Text: strings.Repeat("x", 10001)},
		{TaskID: "t1", Text: "x", AttachmentIDs: []int64{0}}} {
		if _, err = c.MessageLongTask(ctx, in); err == nil {
			t.Errorf("%+v accepted", in)
		}
	}
	if _, err = c.AddLongTaskSources(ctx, LongTaskSourcesInput{TaskID: "t1"}); err == nil {
		t.Error("no sources accepted")
	}
	if len(*calls) != 2 {
		t.Fatalf("refused inputs reached the backend: %d calls", len(*calls))
	}
	answer = `{"delivered":"lost","sources":[]}`
	if _, err = c.MessageLongTask(ctx, LongTaskMessageInput{TaskID: "t1", Text: "x"}); err == nil {
		t.Fatal("an unknown delivery accepted")
	}
}

// The Go result types carry exactly the top-level fields of the pinned results: a field the
// backend adds or drops shows here on re-pin, before the agent gets a silently shorter answer.
func TestLongTaskResultTypesMatchTheContract(t *testing.T) {
	schemas, err := contracts.LongTaskSchemas()
	if err != nil {
		t.Fatal(err)
	}
	for method, value := range map[string]any{
		"ai/long_task/prepare": LongTaskDraft{}, "ai/long_task/get": LongTask{}, "ai/long_task/cancel": LongTask{},
		"ai/long_task/list": LongTaskList{}, "ai/long_task/message": LongTaskMessageResult{}, "ai/long_task/source/add": LongTaskSourcesResult{},
	} {
		if got := jsonFields(reflect.TypeOf(value)); !slices.Equal(got, schemas[method].Result) {
			t.Errorf("%s: Go %v, contract %v", method, got, schemas[method].Result)
		}
	}
}

func jsonFields(t reflect.Type) []string {
	var out []string
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}
