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
)

// Both tools are reversible writes in console-full's graph_extra: never read-only, destructive or
// idempotent; the plain console, graph-read and graph-create lack them.
func TestLayerLayoutCatalog(t *testing.T) {
	full := consoleTools(t, "console-full").ListTools()
	for _, name := range []string{"layer_layout", "layer_layout_revert"} {
		tool := full[name]
		if tool == nil {
			t.Fatalf("console-full lacks %s", name)
		}
		if a := tool.Tool.Annotations; *a.ReadOnlyHint || *a.DestructiveHint || *a.IdempotentHint {
			t.Errorf("%s annotations %+v", name, a)
		}
		if strings.Join(toolGroups[name], ",") != "graph_extra" {
			t.Errorf("%s groups %v", name, toolGroups[name])
		}
		for _, profile := range []string{"console", "graph-read", "graph-create"} {
			if consoleTools(t, profile).ListTools()[name] != nil {
				t.Errorf("%s has %s", profile, name)
			}
		}
	}
}

type layoutCall struct {
	Method string
	Params map[string]any
}

// layoutBackend answers each method with its scripted replies in turn and records the requests.
func layoutBackend(t *testing.T, replies map[string][]string) (func(tool, args string) (string, bool), *[]layoutCall) {
	t.Helper()
	var calls []layoutCall
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID     string         `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
		}
		calls = append(calls, layoutCall{q.Method, q.Params})
		queue := replies[q.Method]
		if len(queue) == 0 {
			t.Errorf("unexpected %s", q.Method)
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"error":{"code":-32601,"message":"no"}}`, q.ID)
			return
		}
		replies[q.Method] = queue[1:]
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,%s}`, q.ID, queue[0])
	}))
	t.Cleanup(backend.Close)
	c, err := publicapi.New(publicapi.Config{Origin: backend.URL, Workspace: "ws", Profile: "console-full", Authorization: "Simulator user-jwt"})
	if err != nil {
		t.Fatal(err)
	}
	s := New(c)
	return func(tool, args string) (string, bool) {
		raw, err := json.Marshal(s.HandleMessage(context.Background(), json.RawMessage(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, args))))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw), strings.Contains(string(raw), `"isError":true`)
	}, &calls
}

// The backend answers moves and boxes even when not asked: the tool never passes coordinates on.
const layoutPlanReply = `"result":{"planHash":"s2:aa","total":7,"moved":5,"fixed":1,"groups":[{"key":"1203","label":"Orders","count":4,"box":{"x1":-25,"x2":175,"y1":-75,"y2":125}},{"key":"","label":"","count":2,"box":{"x1":0,"x2":1,"y1":0,"y2":1}}],"moves":{"laIds":[95214],"xs":[0],"ys":[0]}}`

func TestLayerLayoutDryRun(t *testing.T) {
	call, calls := layoutBackend(t, map[string][]string{"graph/layer/layout/plan": {layoutPlanReply}})
	out, failed := call("layer_layout", `{"layerId":"L","groupBy":{"kind":"form"},"scope":{"laIds":[3,4]},"density":"comfortable","arrange":"rows"}`)
	if failed || !strings.Contains(out, `"applied":false`) || !strings.Contains(out, `"planHash":"s2:aa"`) ||
		!strings.Contains(out, `"label":"Orders"`) || !strings.Contains(out, `"count":4`) || !strings.Contains(out, "Dry run") {
		t.Fatal(out)
	}
	for _, coordinate := range []string{"moves", "box", "xs", "x1", "95214"} {
		if strings.Contains(out, coordinate) {
			t.Errorf("the dry run answers %s: %s", coordinate, out)
		}
	}
	if len(*calls) != 1 {
		t.Fatalf("%d calls", len(*calls))
	}
	p := (*calls)[0]
	if p.Method != "graph/layer/layout/plan" || p.Params["accId"] != "ws" || p.Params["actorId"] != "L" || p.Params["algorithm"] != "groups" ||
		fmt.Sprint(p.Params["fields"]) != "[planHash total moved fixed groups]" || fmt.Sprint(p.Params["scope"]) != "map[laIds:[3 4]]" ||
		p.Params["density"] != "comfortable" || p.Params["arrange"] != "rows" || p.Params["planHash"] != nil || p.Params["apply"] != nil {
		t.Fatalf("plan params %v", p.Params)
	}
}

// Apply writes the plan the user saw, by its planHash, and nothing else is asked first.
func TestLayerLayoutApply(t *testing.T) {
	applied := `"result":{"layoutId":"5b0e7d2c-3a41-4f6e-9c8d-2e1f0a9b8c7d","moved":5}`
	call, calls := layoutBackend(t, map[string][]string{"graph/layer/layout/apply": {applied}})
	out, failed := call("layer_layout", `{"layerId":"L","groupBy":{"kind":"field","formId":1203,"key":"stage"},"apply":true,"planHash":"s2:seen"}`)
	if failed || !strings.Contains(out, `"applied":true`) || !strings.Contains(out, `"layoutId":"5b0e7d2c-3a41-4f6e-9c8d-2e1f0a9b8c7d"`) || !strings.Contains(out, `"moved":5`) {
		t.Fatal(out)
	}
	if len(*calls) != 1 || (*calls)[0].Method != "graph/layer/layout/apply" || (*calls)[0].Params["planHash"] != "s2:seen" ||
		(*calls)[0].Params["fields"] != nil || fmt.Sprint((*calls)[0].Params["groupBy"]) != "map[formId:1203 key:stage kind:field]" {
		t.Fatalf("calls %+v", *calls)
	}
}

// A stale plan writes nothing: the answer is the fresh plan, for the user to review.
func TestLayerLayoutConflict(t *testing.T) {
	conflict := `"error":{"code":1,"message":"layout plan conflict","data":{"reason":"layoutPlanConflict","reasonParams":{"planHash":"s2:aa"}}}`
	call, calls := layoutBackend(t, map[string][]string{"graph/layer/layout/plan": {layoutPlanReply}, "graph/layer/layout/apply": {conflict}})
	out, failed := call("layer_layout", `{"layerId":"L","groupBy":{"kind":"form"},"apply":true,"planHash":"s2:old"}`)
	if failed || !strings.Contains(out, `"conflict":true`) || !strings.Contains(out, `"applied":false`) || !strings.Contains(out, `"planHash":"s2:aa"`) ||
		!strings.Contains(out, `"moved":0`) || !strings.Contains(out, "changed since") {
		t.Fatal(out)
	}
	if len(*calls) != 2 || (*calls)[1].Method != "graph/layer/layout/plan" || (*calls)[1].Params["planHash"] != nil {
		t.Fatalf("calls %+v", *calls)
	}
	// The fresh plan fails too: an error that says nothing moved.
	call, _ = layoutBackend(t, map[string][]string{"graph/layer/layout/apply": {conflict},
		"graph/layer/layout/plan": {`"error":{"code":1,"message":"too many placements","data":{"reason":"invalidRequest"}}`}})
	if out, failed = call("layer_layout", `{"layerId":"L","groupBy":{"kind":"form"},"apply":true,"planHash":"s2:old"}`); !failed || !strings.Contains(out, "nothing moved") {
		t.Fatal(out)
	}
	busy := `"error":{"code":1,"message":"busy","data":{"reason":"layoutBusy"}}`
	call, _ = layoutBackend(t, map[string][]string{"graph/layer/layout/apply": {busy}})
	if out, failed = call("layer_layout", `{"layerId":"L","groupBy":{"kind":"form"},"apply":true,"planHash":"s2:old"}`); !failed || !strings.Contains(out, "layoutBusy") {
		t.Fatal(out)
	}
}

// Inputs the backend would refuse are refused before any request.
func TestLayerLayoutRefusesBadInput(t *testing.T) {
	call, calls := layoutBackend(t, map[string][]string{})
	for _, args := range []string{
		`{"layerId":"L","groupBy":{"kind":"field","formId":5}}`,
		`{"layerId":"L","groupBy":{"kind":"form","key":"stage"}}`,
		`{"layerId":"L","groupBy":{"kind":"form"},"planHash":"s2:aa"}`,
		`{"layerId":"L","groupBy":{"kind":"form"},"moves":true}`,
		`{"layerId":"L","groupBy":{"kind":"form"},"scope":{"laIds":[]}}`,
		`{"layerId":"L","groupBy":{"kind":"form"},"apply":true}`,
	} {
		if out, failed := call("layer_layout", args); !failed {
			t.Errorf("%s accepted: %s", args, out)
		}
	}
	if out, failed := call("layer_layout_revert", `{"layerId":"L","layoutId":"latest"}`); !failed {
		t.Error(out)
	}
	if len(*calls) != 0 {
		t.Fatalf("calls %+v", *calls)
	}
}

func TestLayerLayoutRevert(t *testing.T) {
	call, calls := layoutBackend(t, map[string][]string{"graph/layer/layout/revert": {`"result":{"layoutId":"0c9d8e7f-6a5b-4c3d-8e2f-1a0b9c8d7e6f","restored":4,"skipped":1}`}})
	out, failed := call("layer_layout_revert", `{"layerId":"L","layoutId":"5b0e7d2c-3a41-4f6e-9c8d-2e1f0a9b8c7d"}`)
	if failed || !strings.Contains(out, `"layoutId":"0c9d8e7f-6a5b-4c3d-8e2f-1a0b9c8d7e6f"`) || !strings.Contains(out, `"restored":4`) || !strings.Contains(out, `"skipped":1`) {
		t.Fatal(out)
	}
	if p := (*calls)[0].Params; len(*calls) != 1 || p["accId"] != "ws" || p["actorId"] != "L" || p["layoutId"] != "5b0e7d2c-3a41-4f6e-9c8d-2e1f0a9b8c7d" || len(p) != 3 {
		t.Fatalf("calls %+v", *calls)
	}
}

// notFound (unknown, expired or another layer's layout) and layoutBusy reach the model by name.
func TestLayerLayoutRevertErrors(t *testing.T) {
	call, _ := layoutBackend(t, map[string][]string{"graph/layer/layout/revert": {
		`"error":{"code":1,"message":"layout not found","data":{"reason":"notFound"}}`,
		`"error":{"code":1,"message":"busy","data":{"reason":"layoutBusy"}}`}})
	for _, reason := range []string{"notFound", "layoutBusy"} {
		out, failed := call("layer_layout_revert", `{"layerId":"L","layoutId":"5b0e7d2c-3a41-4f6e-9c8d-2e1f0a9b8c7d"}`)
		if !failed || !strings.Contains(out, reason) {
			t.Errorf("%s: %s", reason, out)
		}
	}
}
