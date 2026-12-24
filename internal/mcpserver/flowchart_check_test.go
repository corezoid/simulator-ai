package mcpserver

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// flowchartLayer answers the reads of a layer: Start → «Stock» —yes→ End, —no→ «Wait» with no way on,
// a picture, a Start and an End of the workspace's own under ids only the catalog explains.
func flowchartLayer(t *testing.T, change func(method, answer string) string) (func(tool, args string) string, *[]kbCall) {
	t.Helper()
	return kbServer(t, func(method string, p map[string]json.RawMessage) string {
		answer := `{}`
		switch method {
		case "graph/layer/actors/list":
			if string(p["fields"]) != `["title","id","formId","pictureObject"]` {
				t.Errorf("fields %s", p["fields"])
			}
			answer = `{"list":[` +
				`{"laId":1,"id":"s","actor":{"title":"Order comes"},"layerSettings":{"blockId":"b-17"}},` +
				`{"laId":2,"id":"d","actor":{"title":"Stock"},"layerSettings":{"blockId":"process"}},` +
				`{"laId":3,"id":"w","actor":{"title":"Wait"},"layerSettings":{"blockId":"process"}}],"hasMore":true,"nextCursor":"3"}`
			if p["cursor"] != nil {
				answer = `{"list":[{"laId":4,"id":"e","actor":{"title":"Order closed"},"layerSettings":{"blockId":"b-17"}},` +
					`{"laId":5,"id":"p","actor":{"title":"Scheme"},"areaPicture":{"img":"x"}}],"hasMore":false}`
			}
		case "graph/layer/edges/list":
			answer = `{"list":[{"laId":11,"id":"x1","laIdSource":1,"laIdTarget":2,"edge":{"name":null}},` +
				// The label on the layer goes before the edge's own name.
				`{"laId":12,"id":"x2","laIdSource":2,"laIdTarget":4,"layerSettings":{"name":"yes"},"edge":{"name":"so"}},` +
				`{"laId":13,"id":"x3","laIdSource":2,"laIdTarget":3,"layerSettings":{"name":""},"edge":{"name":"no"}},` +
				`{"laId":14,"id":"x4","laIdSource":5,"laIdTarget":2},{"laId":15,"id":"x5","laIdSource":3}],"hasMore":false}`
		case "form/flowchart-block/search":
			if string(p["blockIds"]) != `["b-17"]` {
				t.Errorf("block ids %s", p["blockIds"])
			}
			answer = `{"list":[{"id":1,"blockId":"b-17","title":"Start / Stop"}],"hasMore":false}`
		default:
			t.Errorf("%s is no read of a layer", method)
		}
		if change != nil {
			answer = change(method, answer)
		}
		return answer
	})
}

func TestFlowchartCheck(t *testing.T) {
	send, calls := flowchartLayer(t, nil)
	r := send("flowchart_check", `{"layerId":"L"}`)
	want := `{"kindResult":{"version":1,"counts":{"flowcharts":1,"blocks":4,"issues":2,"suggestions":0,"items":2,"leftOut":0},"partial":false,"starts":[1],"ends":[4],"skipLinks":[],"items":[` +
		`{"id":"r1","ruleId":"path.deadEnd","blocks":[{"laId":3,"actorId":"w"}],"params":{"block":"Wait"},"changesBehaviour":true,"steps":[{"op":"link","from":"w","to":"e"}],"conflictsWith":[]},` +
		`{"id":"r2","ruleId":"block.wrongType","blocks":[{"laId":2,"actorId":"d"}],"params":{"block":"Stock"},"changesBehaviour":false,"steps":[{"op":"retype","actor":"d","title":"Stock","role":"decision"}],"conflictsWith":[]}]}`
	if !strings.Contains(r, want) {
		t.Errorf("got  %s\nwant %s", r, want)
	}
	if len(*calls) != 4 {
		t.Errorf("%d calls: two pages of placements, the edges and the catalog are enough", len(*calls))
	}
	r = send("flowchart_check", `{"layerId":"L","actorIds":["w"],"suggestions":[`+
		`{"id":"1","kind":"rename","actor":"d","title":"In stock?","headline":"Name the question","why":"It is one"},{"id":"2","kind":"remove","actor":"gone","headline":"x"},{"kind":"wish","headline":"x"}]}`)
	for _, part := range []string{`"id":"s1","ruleId":"ai.rename"`, `"headline":"Name the question","why":"It is one"`, `"conflictsWith":["r2"]`,
		`"dropped":[{"id":"2","reason":"stale"},{"id":"3","reason":"invalid"}]`} {
		if !strings.Contains(r, part) {
			t.Errorf("no %s in %s", part, r)
		}
	}
	approved := `{"layerId":"L","approved":[{"id":"r1","steps":[{"op":"link","from":"w","to":"e"}]},{"id":"s1","steps":[{"op":"rename","actor":"d","title":"Was","to":"Now"}]}]}`
	if r = send("flowchart_check", approved); !strings.Contains(r, `{"holds":true,"partial":false,"stale":["s1"],"conflicts":[],"newIssues":[]}`) || strings.Contains(r, "kindResult") {
		t.Errorf("the verdict: %s", r)
	}
	if r = send("flowchart_check", `{"layerId":"L","approved":[{"id":"x","steps":[{"op":"unlink","from":"d","to":"e"}]}]}`); !strings.Contains(r, `"holds":false`) || !strings.Contains(r, `"ruleId":"end.missing"`) && !strings.Contains(r, `"ruleId":"block.`) {
		t.Errorf("a broken layer: %s", r)
	}
}

func TestFlowchartCheckRefusals(t *testing.T) {
	send, calls := flowchartLayer(t, nil)
	for args, want := range map[string]string{
		`{"layerId":" "}`: "layerId required",
		`{"layerId":"L","suggestions":[{}],"approved":[{"id":"r1","steps":[{"op":"unlink","from":"d","to":"e"}]}]}`: "do not go in one call",
		`{"layerId":"L","actorIds":["` + strings.Repeat(`a","`, 50) + `a"]}`:                                        "maxItems: got 51, want 50",
		`{"layerId":"L","wish":1}`: "additional properties 'wish' not allowed",
		`{"layerId":"L","suggestions":[{"why":"` + strings.Repeat("a", maxFlowchartCheckInput) + `"}]}`: "oversized",
	} {
		if r := send("flowchart_check", args); !strings.Contains(r, want) || !strings.Contains(r, `"isError":true`) {
			t.Errorf("no %q in %s", want, r[:min(len(r), 300)])
		}
	}
	if len(*calls) != 0 {
		t.Errorf("a refused call reads nothing: %v", *calls)
	}
	for args, want := range map[string]string{
		`{"layerId":"L","actorIds":["gone"]}`:                              "none of actorIds",
		`{"layerId":"L","approved":[{"id":"r1","steps":[{"op":"wish"}]}]}`: `unknown op \"wish\"`,
	} {
		if r := send("flowchart_check", args); !strings.Contains(strings.ReplaceAll(r, `\\\"`, `\"`), want) {
			t.Errorf("no %q in %s", want, r)
		}
	}
}

// The platform's own blocks are known without the catalog: a caller with no scope for forms can check them.
func TestFlowchartCheckOwnBlocks(t *testing.T) {
	send, calls := flowchartLayer(t, func(method, answer string) string {
		if method == "form/flowchart-block/search" {
			t.Error("the catalog is asked for nothing")
		}
		return strings.ReplaceAll(answer, `"b-17"`, `"startStop"`)
	})
	if r := send("flowchart_check", `{"layerId":"L"}`); !strings.Contains(r, `"starts":[1],"ends":[4]`) || len(*calls) != 3 {
		t.Errorf("%d calls: %s", len(*calls), r)
	}
}

// A block closed to the caller, and a layer over the bound, leave nothing to fix.
func TestFlowchartCheckPartial(t *testing.T) {
	send, _ := flowchartLayer(t, func(method, answer string) string {
		return strings.Replace(answer, `"id":"w","actor":{"title":"Wait"}`, `"id":"w","accessDenied":true`, 1)
	})
	if r := send("flowchart_check", `{"layerId":"L"}`); !strings.Contains(r, `"partial":true`) || !strings.Contains(r, "block.wrongType") || strings.Contains(r, `"op"`) {
		t.Errorf("a closed block: %s", r)
	}
	page := 0
	send, calls := flowchartLayer(t, func(method, answer string) string {
		page++
		return fmt.Sprintf(`{"list":[],"hasMore":true,"nextCursor":"%d"}`, page)
	})
	if r := send("flowchart_check", `{"layerId":"L"}`); !strings.Contains(r, `"partial":true`) || !strings.Contains(r, `"items":[]`) || len(*calls) != 100 {
		t.Errorf("a layer too large, %d calls: %s", len(*calls), r)
	}
	if r := send("flowchart_check", `{"layerId":"L","approved":[{"id":"r1","steps":[{"op":"link","from":"w","to":"e"}]}]}`); !strings.Contains(r, `"holds":false,"partial":true`) {
		t.Errorf("nothing is written on it: %s", r)
	}
}
