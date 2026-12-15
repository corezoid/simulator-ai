package simulation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/internal/publicapi"
)

const tickModel = `
horizon: 30d
initial_events:
  - {event: tick, target: {title: Clock}, every: 1s}
behaviors:
  clock:
    tick:
      - {add: {account: ticks, amount: 1}}
metrics:
  ticks: self_acc_placeholder
`

func tickGraph(t *testing.T) *Graph {
	t.Helper()
	g, err := LoadGraph([]byte(`layerId: x
actors:
  - {id: c, title: Clock, sim: {type: clock}}
edges: []
sim:
  valueTypes: {n: {kind: integer}}
  accounts:
    - {actor_id: c, name: ticks, value_type: n, value: "0"}
`))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func tickModelFor(t *testing.T) *Model {
	t.Helper()
	m, err := LoadModel([]byte(strings.Replace(tickModel, "self_acc_placeholder", `"actor(refs.clock).acc('ticks')"`, 1) +
		"refs: {clock: {title: Clock}}\n"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Review of #111: `every: 1s` over 30 days queued 2.6M events up front. The queue must
// hold only the next occurrence, while pending_events still counts the whole rest.
func TestRecurringEventQueueStaysBounded(t *testing.T) {
	g, m := tickGraph(t), tickModelFor(t)
	e, err := NewEngine(g.clone(), m, ScenarioFrom(NewOMap()), nil)
	if err != nil {
		t.Fatal(err)
	}
	e.MaxSteps = 1000
	r := e.Run()
	if r.Status != "stopped_by_limit" || r.Steps != 1000 {
		t.Fatalf("status %s steps %d: %s", r.Status, r.Steps, r.Error)
	}
	if e.queue.Len() > 1 {
		t.Errorf("queue holds %d events, want 1", e.queue.Len())
	}
	if want := 30*86400 + 1 - 1000; r.PendingEvents != want {
		t.Errorf("pending_events = %d, want %d", r.PendingEvents, want)
	}
	if got := MetricText(r.Metrics["ticks"]); got != "1000" {
		t.Errorf("ticks = %s, want 1000", got)
	}
	src := []byte(strings.Replace(tickModel, "self_acc_placeholder", `"actor(refs.clock).acc('ticks')"`, 1) + "refs: {clock: {title: Clock}}\n")
	rep := Check(src, g, nil)
	if len(rep.Warnings) == 0 || !strings.Contains(strings.Join(rep.Warnings, "\n"), "2,592,001 occurrences") {
		t.Errorf("check should warn about the step limit, got %v", rep.Warnings)
	}
}

func TestRunStopsWhenContextIsDone(t *testing.T) {
	g, m := tickGraph(t), tickModelFor(t)
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(errors.New("time limit 1s reached"))
	r := RunScenario(g, m, ScenarioFrom(NewOMap()), nil, RunOptions{Ctx: ctx})
	if r.Status != "stopped_by_time" || r.Steps != 0 || !strings.Contains(r.Error, "time limit 1s reached") {
		t.Errorf("status %s steps %d error %q", r.Status, r.Steps, r.Error)
	}
	s := RunMany(ctx, g, m, ScenarioFrom(NewOMap()), 50, nil, NewOMap())
	if s.Runs != 0 || s.Requested != 50 || !strings.Contains(s.Note, "stopped after 0 of 50 runs") {
		t.Errorf("runs %d/%d note %q", s.Runs, s.Requested, s.Note)
	}
}

func TestRunLogIsCapped(t *testing.T) {
	g, m := tickGraph(t), tickModelFor(t)
	sc := ScenarioFrom(NewOMap())
	sc.Horizon = ratInt(100)
	r := RunScenario(g, m, sc, nil, RunOptions{LogLimit: 5})
	if r.Steps != 101 || len(r.Log) != 5 {
		t.Errorf("steps %d log %d, want 101 and 5", r.Steps, len(r.Log))
	}
}

// Review of #111: the layer endpoints apply LIMIT before dropping deleted elements, so a
// short page is not the last one; an actor whose accounts are not readable is skipped.
func TestSnapshotReadsPastShortPageAndSkipsUnreadable(t *testing.T) {
	node := func(i int) map[string]any {
		return map[string]any{"laId": i + 1, "id": fmt.Sprintf("n%03d", i), "actor": map[string]any{"title": fmt.Sprint("N", i), "formTitle": "t"}}
	}
	pages := map[string][]map[string]any{}
	for i := 0; i < 199; i++ { // 200 asked, one deleted actor filtered out by the server
		pages[""] = append(pages[""], node(i))
	}
	for i := 199; i < 210; i++ {
		pages["p2"] = append(pages["p2"], node(i))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     string `json:"id"`
			Method string `json:"method"`
			Params struct {
				ActorID     string   `json:"actorId"`
				Cursor      string   `json:"cursor"`
				AccountType string   `json:"accountType"`
				With        []string `json:"with"`
			} `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		reply := func(result string) {
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"` + req.ID + `",` + result + `}`))
		}
		list := func(v any) {
			b, _ := json.Marshal(map[string]any{"list": v, "hasMore": false})
			reply(`"result":` + string(b))
		}
		switch req.Method {
		case "graph/layer/actors/list":
			// The short first page says hasMore; its nextCursor reads the rest.
			more := req.Params.Cursor == ""
			b, _ := json.Marshal(map[string]any{"list": pages[req.Params.Cursor], "hasMore": more, "nextCursor": map[bool]string{true: "p2"}[more]})
			reply(`"result":` + string(b))
		case "account_actor/list":
			if req.Params.AccountType != "fact" || fmt.Sprint(req.Params.With) != "[meta]" {
				t.Errorf("accounts read without fact rows and meta: %+v", req.Params)
			}
			switch req.Params.ActorID {
			case "n007":
				reply(`"error":{"code":403,"message":"no access","data":{"reason":"accessDenied"}}`)
			case "n001":
				reply(`"result":{"list":[{"meta":{"accountName":"cash","currencyName":"UAH"},"currencyId":1,"nameId":"a",` +
					`"amount":1234567890123456.12345678,"incomeType":"credit","type":"fact"}]}`)
			default:
				list([]any{})
			}
		default:
			list([]any{})
		}
	}))
	defer srv.Close()
	c, err := publicapi.New(publicapi.Config{Origin: srv.URL, Workspace: "ws", Profile: "console-full", Authorization: "Simulator test"})
	if err != nil {
		t.Fatal(err)
	}
	g, err := Snapshot(context.Background(), c, "layer", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.actors) != 210 {
		t.Errorf("actors = %d, want 210 (the short first page is not the last)", len(g.actors))
	}
	if v, _ := g.Source.Get("accounts_not_readable"); fmt.Sprint(v) != "[N7]" {
		t.Errorf("accounts_not_readable = %v, want [N7]", v)
	}
	if v := g.accIdx[accKey{"n001", "cash"}].Value; Canon(v) != "1234567890123456.12345678" {
		t.Errorf("cash = %s, want the exact amount", Canon(v))
	}
	if getString(g.Source, "workspace") != "ws" {
		t.Errorf("workspace = %v", g.Source)
	}
}

// Review of #111: aliases are expanded by hand, so yaml.v3's alias-bomb guard never runs.
func TestYAMLAliasBombIsRefused(t *testing.T) {
	src := "a: &a [x, x, x, x, x, x, x, x, x, x]\n"
	prev := "a"
	for _, n := range []string{"b", "c", "d", "e", "f"} {
		src += fmt.Sprintf("%s: &%s [*%s, *%s, *%s, *%s, *%s, *%s, *%s, *%s, *%s, *%s]\n", n, n, prev, prev, prev, prev, prev, prev, prev, prev, prev, prev)
		prev = n
	}
	if _, err := parseYAML([]byte(src)); err == nil || !strings.Contains(err.Error(), "aliases expand to too many nodes") {
		t.Fatalf("err = %v, want the alias limit", err)
	}
	if _, err := parseYAML([]byte("base: &b {x: 1}\nuse: [*b, *b]\n")); err != nil {
		t.Errorf("a small alias must still work: %v", err)
	}
}
