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

const longTaskJSON = `{"id":"7","kind":"extraction","title":"Vodafone","status":"running","stage":"source 1 of 2","percent":35,` +
	`"layer":{"id":"L","title":"DTO"},"taskActorId":"ev1","sources":[{"id":"s1","kind":"url","label":"vodafone.ua","status":"building"}],` +
	`"usage":{"costUsd":2.5},"capUsd":15,"createdAt":1,"updatedAt":2,"canCancel":true}`

func TestPrepareLongTaskMapsRequestAndResult(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string {
		return `{"draftId":"d1","kind":"extraction","title":"Vodafone","target":{"mode":"template","template":{"ref":"tpl","title":"Template"}},"sources":[{"id":"s1","kind":"url","label":"vodafone.ua","status":"ready"},` +
			`{"id":"s2","kind":"text","label":"notes","status":"ready"}],"estimate":{"seconds":2400,"rough":false,` +
			`"entities":[{"kind":"holes","label":"Template holes","total":104,"matched":98},{"kind":"actors","total":18,"matched":15}],` +
			`"notes":"the price list repeats the site"},"capUsd":15,"expiresAt":1764500000000,"estimating":true,"estimateUntil":1764498395000}`
	})
	got, err := c.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "extraction", Title: "Vodafone", Sources: []LongTaskSourceInput{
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
	if len(params) != 4 || params["accId"] != "ws" || params["kind"] != "extraction" || params["title"] != "Vodafone" || len(sources) != 2 ||
		len(first) != 2 || first["url"] != "https://www.vodafone.ua/" {
		t.Fatalf("params %v", params)
	}
	if _, sent := params["target"]; sent {
		t.Fatal("target sent without one: the kind's defaultTarget is the backend's")
	}
	if got.DraftID != "d1" || got.Target.Mode != "template" || got.Target.Template == nil || got.Target.Template.Title != "Template" || got.Target.Layer != nil || got.Estimate.Seconds != 2400 || got.BudgetLeftUSD != nil || got.CapUSD != 15 ||
		len(got.Estimate.Entities) != 2 || got.Estimate.Entities[0] != (LongTaskEstimateEntity{Kind: "holes", Label: "Template holes", Total: 104, Matched: 98}) ||
		got.Estimate.Entities[1] != (LongTaskEstimateEntity{Kind: "actors", Total: 18, Matched: 15}) || got.Estimate.Notes != "the price list repeats the site" ||
		!got.Estimating || got.EstimateUntil != 1764498395000 {
		t.Fatalf("draft %+v", got)
	}
}

// params (CE-16514) go to sim-api as the answers by question id, and come back on the draft and the task.
func TestPrepareLongTaskSendsParams(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string {
		return `{"draftId":"d1","kind":"git-import","title":"Repo","target":{"mode":"scratch"},"sources":[{"id":"s1","kind":"url","label":"github.com","status":"ready"}],` +
			`"estimate":{"seconds":600,"rough":true},"capUsd":5,"budgetLeftUsd":0,"expiresAt":1,"params":{"branch":"dev","scope":["structure"],"history":true}}`
	})
	in := LongTaskPrepareInput{Kind: "git-import", Title: "Repo", Sources: []LongTaskSourceInput{{Kind: "url", URL: "https://github.com/o/r"}},
		Params: LongTaskParams{"branch": "dev", "scope": []any{"structure"}, "history": true}}
	got, err := c.PrepareLongTask(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if sent := (*calls)[0].Params["params"]; !reflect.DeepEqual(sent, map[string]any{"branch": "dev", "scope": []any{"structure"}, "history": true}) {
		t.Fatalf("params sent %v", sent)
	}
	if !reflect.DeepEqual(got.Params, in.Params) {
		t.Fatalf("draft params %v", got.Params)
	}
	if got.BudgetLeftUSD == nil || *got.BudgetLeftUSD != 0 {
		t.Fatalf("a spent budget is 0, not absent: %v", got.BudgetLeftUSD)
	}
	// A Go caller's []string answer is taken as the tool's []any is.
	in.Params = LongTaskParams{"branch": "dev", "scope": []string{"structure", "people"}, "history": true}
	if _, err = c.PrepareLongTask(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	in.Params = nil
	if _, err = c.PrepareLongTask(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if _, sent := (*calls)[2].Params["params"]; sent {
		t.Fatal("params sent without answers")
	}
	var task LongTask
	if err = json.Unmarshal([]byte(strings.TrimSuffix(longTaskJSON, "}")+`,"params":{"branch":"main"}}`), &task); err != nil || task.Params["branch"] != "main" {
		t.Fatalf("task params %+v %v", task.Params, err)
	}
}

// The 8 KiB bound is measured on params as sent: json.Marshal escapes "<" as \u003c (six bytes) and
// sim-api keeps each answer's bytes as they came, so 1400 of them are 8400 bytes there, not 1400.
func TestLongTaskParamsBound(t *testing.T) {
	if err := longTaskParams(LongTaskParams{"note": strings.Repeat("x", 8<<10-11)}); err != nil { // {"note":"…"}: 8192 bytes
		t.Fatal(err)
	}
	if err := longTaskParams(LongTaskParams{"note": strings.Repeat("x", 8<<10-10)}); err == nil {
		t.Fatal("8193 bytes accepted")
	}
	if err := longTaskParams(LongTaskParams{"note": strings.Repeat("<", 1400)}); err == nil {
		t.Fatal("1400 escaped < (8411 bytes sent) accepted")
	}
	if err := longTaskParams(LongTaskParams{"on": nil}); err == nil || !strings.Contains(err.Error(), "never null") {
		t.Fatalf("null answer: %v", err)
	}
}

// A sim-api before CE-16514 drops params it does not know: a draft without the answers sent is
// refused (its card would run on the kind's defaults), as is one that kept other keys.
func TestPrepareLongTaskRefusesADraftWithoutTheAnswers(t *testing.T) {
	for _, answer := range []string{
		`{"draftId":"d","kind":"git-import","target":{"mode":"scratch"},"sources":[{"id":"s"}]}`,
		`{"draftId":"d","kind":"git-import","target":{"mode":"scratch"},"sources":[{"id":"s"}],"params":{"branch":"dev"}}`,
	} {
		c, _ := rpcBackend(t, func(string) string { return answer })
		_, err := c.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "git-import", Title: "T",
			Sources: []LongTaskSourceInput{{Kind: "url", URL: "https://github.com/o/r"}}, Params: LongTaskParams{"branch": "dev", "scope": []any{"people"}}})
		if err == nil || !strings.Contains(err.Error(), "does not take a function's answers") || !strings.Contains(err.Error(), "not to confirm") {
			t.Errorf("%s: %v", answer, err)
		}
	}
}

// sim-api's refusals of params reach the agent as sent: a required question left unanswered
// (invalidParams) and a kind whose questions cannot be read yet (notAvailable, retry).
func TestPrepareLongTaskParamsRefusals(t *testing.T) {
	for reason, answer := range map[string]string{
		"invalidParams": `"error":{"code":-32602,"message":"invalid params: params.scope: required — the kind's question «What?» has no default","data":{"reason":"invalidParams"}}`,
		"notAvailable": `"error":{"code":-32000,"message":"service not available: the questions of the kind 'k' cannot be read now; try again in a moment",` +
			`"data":{"reason":"notAvailable"}}`,
	} {
		c, _ := rpcBackend(t, func(string) string { return answer })
		_, err := c.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "k", Title: "T",
			Sources: []LongTaskSourceInput{{Kind: "text", Text: "x"}}, Params: LongTaskParams{"branch": "dev"}})
		var api *APIError
		if !errors.As(err, &api) || api.Reason != reason {
			t.Fatalf("%s lost: %v", reason, err)
		}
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
		{Title: "T", Sources: url}, {Kind: " extraction", Title: "T", Sources: url}, {Kind: strings.Repeat("k", 65), Title: "T", Sources: url},
		{Kind: "extraction", Sources: url}, {Kind: "extraction", Title: "T"},
		{Kind: "extraction", Title: strings.Repeat("t", 201), Sources: url}, {Kind: "extraction", Title: "T", Sources: many},
		{Kind: "k", Title: "T", Sources: url, Target: &LongTaskTargetIn{}}, {Kind: "k", Title: "T", Sources: url, Target: &LongTaskTargetIn{Mode: "copy"}},
		{Kind: "k", Title: "T", Sources: url, Target: &LongTaskTargetIn{Mode: "layer"}},
		{Kind: "k", Title: "T", Sources: url, Target: &LongTaskTargetIn{Mode: "layer", LayerID: " L"}},
		{Kind: "k", Title: "T", Sources: url, Target: &LongTaskTargetIn{Mode: "layer", LayerID: strings.Repeat("l", 65)}},
		{Kind: "k", Title: "T", Sources: url, Target: &LongTaskTargetIn{Mode: "layer", LayerID: "L", Template: "tpl"}},
		{Kind: "k", Title: "T", Sources: url, Target: &LongTaskTargetIn{Mode: "scratch", LayerID: "L"}},
		{Kind: "k", Title: "T", Sources: url, Target: &LongTaskTargetIn{Mode: "none", Template: "tpl"}},
		{Kind: "k", Title: "T", Sources: url, Target: &LongTaskTargetIn{Mode: "template", Template: strings.Repeat("t", 129)}},
		{Kind: "extraction", Title: "T", Sources: []LongTaskSourceInput{{Kind: "url", URL: "file:///etc/passwd"}}},
		{Kind: "extraction", Title: "T", Sources: []LongTaskSourceInput{{Kind: "url", URL: "vodafone.ua"}}},
		{Kind: "extraction", Title: "T", Sources: []LongTaskSourceInput{{Kind: "url", URL: "https://user:pw@a.example"}}},
		{Kind: "extraction", Title: "T", Sources: []LongTaskSourceInput{{Kind: "text", Text: strings.Repeat("ї", 100001)}}}, // 200002 bytes
		{Kind: "extraction", Title: "T", Sources: []LongTaskSourceInput{{Kind: "text", Text: "  "}}},
		{Kind: "extraction", Title: "T", Sources: []LongTaskSourceInput{{Kind: "text", Text: "x", URL: "https://a.example"}}},
		{Kind: "extraction", Title: "T", Sources: []LongTaskSourceInput{{Kind: "attachment"}}},
		{Kind: "extraction", Title: "T", Sources: []LongTaskSourceInput{{Kind: "file", Text: "x"}}},
		{Kind: "k", Title: "T", Sources: url, Params: LongTaskParams{"depth": float64(3)}},
		{Kind: "k", Title: "T", Sources: url, Params: LongTaskParams{"scope": []any{"a", "a"}}},
		{Kind: "k", Title: "T", Sources: url, Params: LongTaskParams{"scope": []string{"a", "b", "a"}}},
		{Kind: "k", Title: "T", Sources: url, Params: LongTaskParams{"scope": []any{"a", 1.0}}},
		{Kind: "k", Title: "T", Sources: url, Params: LongTaskParams{"note": nil}},
		{Kind: "k", Title: "T", Sources: url, Params: LongTaskParams{"sources": "https://a.example"}},
		{Kind: "k", Title: "T", Sources: url, Params: LongTaskParams{"target": "layer"}},
		{Kind: "k", Title: "T", Sources: url, Params: LongTaskParams{"": "x"}},
		{Kind: "k", Title: "T", Sources: url, Params: LongTaskParams{"note": strings.Repeat("x", 8<<10)}},
		{Kind: "k", Title: "T", Sources: url, Params: LongTaskParams{"note": strings.Repeat("x", 8<<10-10)}}, // {"note":"…"} is 8193 bytes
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
	if _, err = read.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "extraction", Title: "T", Sources: url}); err == nil {
		t.Fatal("prepared outside the console profiles")
	}
}

func TestPrepareLongTaskChecksTheResult(t *testing.T) {
	layer := &LongTaskTargetIn{Mode: "layer", LayerID: "L"}
	template := &LongTaskTargetIn{Mode: "template", Template: "tpl"}
	for _, tc := range []struct {
		target *LongTaskTargetIn
		answer string
	}{
		{layer, `{"kind":"extraction","target":{"mode":"layer","layer":{"id":"L"}},"sources":[{"id":"s"}]}`},
		{layer, `{"draftId":"d","kind":"other","target":{"mode":"layer","layer":{"id":"L"}},"sources":[{"id":"s"}]}`},
		{layer, `{"draftId":"d","kind":"extraction","target":{"mode":"layer","layer":{"id":"L"}},"sources":[]}`},
		{layer, `{"draftId":"d","kind":"extraction","target":{"mode":"layer"},"sources":[{"id":"s"}]}`},
		{layer, `{"draftId":"d","kind":"extraction","target":{"mode":"layer","layer":{"id":"L2"}},"sources":[{"id":"s"}]}`},
		{layer, `{"draftId":"d","kind":"extraction","target":{"mode":"scratch"},"sources":[{"id":"s"}]}`},
		{template, `{"draftId":"d","kind":"extraction","target":{"mode":"template","template":{"ref":"other"}},"sources":[{"id":"s"}]}`},
		{template, `{"draftId":"d","kind":"extraction","target":{"mode":"template"},"sources":[{"id":"s"}]}`},
		{nil, `{"draftId":"d","kind":"extraction","sources":[{"id":"s"}]}`},
		{nil, `{"draftId":"d","kind":"extraction","target":{"mode":"copy"},"sources":[{"id":"s"}]}`},
	} {
		c, _ := rpcBackend(t, func(string) string { return tc.answer })
		if _, err := c.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "extraction", Title: "T", Target: tc.target,
			Sources: []LongTaskSourceInput{{Kind: "attachment", AttachmentID: 7}}}); err == nil || !strings.Contains(err.Error(), "not to confirm") {
			t.Errorf("%s accepted: %v", tc.answer, err)
		}
	}
	for _, tc := range []struct {
		target *LongTaskTargetIn
		answer string
	}{
		{layer, `{"draftId":"d","kind":"extraction","target":{"mode":"layer","layer":{"id":"L","title":"Market"}},"sources":[{"id":"s"}]}`},
		{template, `{"draftId":"d","kind":"extraction","target":{"mode":"template","template":{"ref":"tpl","title":"tpl"}},"sources":[{"id":"s"}]}`},
		{&LongTaskTargetIn{Mode: "template"}, `{"draftId":"d","kind":"extraction","target":{"mode":"template","template":{"ref":"first","title":"First"}},"sources":[{"id":"s"}]}`},
		{&LongTaskTargetIn{Mode: "scratch"}, `{"draftId":"d","kind":"extraction","target":{"mode":"scratch"},"sources":[{"id":"s"}]}`},
		{nil, `{"draftId":"d","kind":"extraction","target":{"mode":"none"},"sources":[{"id":"s"}]}`},
	} {
		c, calls := rpcBackend(t, func(string) string { return tc.answer })
		if _, err := c.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "extraction", Title: "T", Target: tc.target,
			Sources: []LongTaskSourceInput{{Kind: "attachment", AttachmentID: 7}}}); err != nil {
			t.Errorf("%s refused: %v", tc.answer, err)
		}
		if sent, _ := (*calls)[0].Params["target"].(map[string]any); tc.target != nil && (sent["mode"] != tc.target.Mode || len(sent) != 1+min(len(tc.target.Template), 1)+min(len(tc.target.LayerID), 1)) {
			t.Errorf("target sent %v", sent)
		}
	}
	c, _ := rpcBackend(t, func(string) string {
		return `"error":{"code":-32003,"message":"access denied: a long task is prepared only by an AI Console turn; the person confirms it","data":{"reason":"accessDenied"}}`
	})
	if _, err := c.PrepareLongTask(context.Background(), LongTaskPrepareInput{Kind: "extraction", Title: "T",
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
// (an estimate's seconds, a source's attachmentId) fails here before the agent gets a refused call or
// a silently shorter answer.
func TestLongTaskTypesMatchTheContract(t *testing.T) {
	schemas, err := contracts.LongTaskSchemas()
	if err != nil {
		t.Fatal(err)
	}
	for method, types := range map[string][2]any{
		"ai/long_task/prepare":    {LongTaskPrepareInput{}, LongTaskDraft{}},
		"ai/long_task/kinds":      {struct{}{}, LongTaskKindList{}},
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
	if typ == reflect.TypeFor[json.RawMessage]() || typ == reflect.TypeFor[LongTaskParams]() {
		// An explicit passthrough (a kind's manifest): the contract types it an object (or null).
		if !types["object"] {
			return []string{fmt.Sprintf("%s: schema %v, Go json.RawMessage (an object passed through)", path, schema["type"])}
		}
		return nil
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
