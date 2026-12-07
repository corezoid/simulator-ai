package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/internal/publicapi"
)

func TestPlacementRowsDropPicturesAndShapes(t *testing.T) {
	in := `{"list":[{"laId":1,"id":"a","position":{"x":12.6,"y":50},"cellPosition":{"x":"A","y":2},"areaPicture":{"img":"data:image/svg+xml;base64,AAAA"},` +
		`"layerSettings":{"blockId":"process","width":200,"shape":{"type":"primitive"},"textFrame":{"x":1},` +
		`"baseline":{"startDate":1,"endDate":2},"neighbors":["b"],"ganttOrder":1.5,"ganttPhase":"p"},"createdAt":1,"actor":{"id":"a","title":"A"}}],"hasMore":true}`
	got := string(placementRows(json.RawMessage(in)))
	for _, gone := range []string{"areaPicture", "cellPosition", "shape", "textFrame", "12.6", "createdAt"} {
		if strings.Contains(got, gone) {
			t.Errorf("kept %s: %s", gone, got)
		}
	}
	for _, kept := range []string{`"position":{"x":13,"y":50}`, `"blockId":"process"`, `"width":200`, `"actor":{"title":"A"}`, `"id":"a"`, `"hasMore":true`,
		// The Gantt placement keys (sim-api CE-16071) stay: the AI reads them only here.
		`"baseline":{"startDate":1,"endDate":2}`, `"neighbors":["b"]`, `"ganttOrder":1.5`, `"ganttPhase":"p"`} {
		if !strings.Contains(got, kept) {
			t.Errorf("lost %s: %s", kept, got)
		}
	}
	if string(placementRows(json.RawMessage(`[1]`))) != `[1]` {
		t.Error("a non-object answer changed")
	}
}

// A meeting card (sim-api CE-16410) keeps its marker, and a denied card keeps the frame sim-api
// sends instead of the actor — the AI must see that a placement it cannot open is a meeting card.
func TestPlacementRowsKeepMeetingCard(t *testing.T) {
	in := `{"list":[{"laId":1,"id":"a","layerSettings":{"expand":true,"expandType":"meeting","meeting":{"focusUserId":7,"focusSource":"camera","room":true}},"actor":{"id":"a","title":"Office Cams"}},` +
		`{"laId":2,"id":"a","accessDenied":true,"layerSettings":{"expand":true,"expandType":"meeting","nestedFrame":{"w":13},"meeting":{"room":true}}}]}`
	got := string(placementRows(json.RawMessage(in)))
	for _, kept := range []string{`"meeting":{"focusUserId":7,"focusSource":"camera","room":true}`, `"expandType":"meeting"`,
		`"accessDenied":true`, `"nestedFrame":{"w":13}`, `"meeting":{"room":true}`} {
		if !strings.Contains(got, kept) {
			t.Errorf("lost %s: %s", kept, got)
		}
	}
}

func TestEdgeRowsKeepTypeEndsAndLabel(t *testing.T) {
	in := `{"list":[{"laId":5,"id":"e","laIdSource":1,"laIdTarget":2,"edge":{"id":"e","edgeTypeId":1,"source":"a","target":"b","userId":1,"name":"","formField":false,"createdAt":1,"updatedAt":1,"pinned":false}},` +
		`{"laId":6,"id":"f","edge":{"edgeTypeId":2,"source":"b","target":"c","name":"yes","hole":true}}]}`
	got := string(edgeRows(json.RawMessage(in)))
	if !strings.Contains(got, `"edge":{"edgeTypeId":1,"source":"a","target":"b"}`) || !strings.Contains(got, `"edge":{"edgeTypeId":2,"hole":true,"name":"yes","source":"b","target":"c"}`) {
		t.Fatal(got)
	}
}

func TestSkeletonCapsWithTotalsAndBox(t *testing.T) {
	var nodes, edges []string
	for i := 0; i < skeletonCap+5; i++ {
		nodes = append(nodes, `{"laId":`+itoa(i)+`,"id":"n","position":{"x":`+itoa(i*10)+`,"y":-`+itoa(i)+`},"cellPosition":{"x":"A","y":1}}`)
		edges = append(edges, `{"laId":2,"id":"e","laIdSource":`+itoa(i)+`,"laIdTarget":`+itoa(i+1)+`}`)
	}
	got := skeleton(json.RawMessage(`{"nodes":[` + strings.Join(nodes, ",") + `],"edges":[` + strings.Join(edges, ",") + `]}`))
	var out struct {
		Nodes, Edges []map[string]any
		Total        map[string]int
		Box          map[string]float64
		Truncated    bool
	}
	if err := json.Unmarshal(got, &out); err != nil {
		t.Fatal(err)
	}
	// Nodes 0..149 are kept; edge i joins i and i+1, so edges 149.. reach a node left out.
	if len(out.Nodes) != skeletonCap || len(out.Edges) != skeletonCap-1 || !out.Truncated || out.Total["nodes"] != skeletonCap+5 ||
		out.Box["x2"] != float64((skeletonCap+4)*10) || out.Box["y1"] != -float64(skeletonCap+4) || out.Nodes[0]["cellPosition"] != nil ||
		out.Edges[len(out.Edges)-1]["laIdTarget"] != float64(skeletonCap-1) {
		t.Fatalf("%+v %v %v", out.Total, out.Box, out.Truncated)
	}
	small := string(skeleton(json.RawMessage(`{"nodes":[],"edges":null}`)))
	if small != `{"edges":[],"nodes":[],"total":{"edges":0,"nodes":0}}` {
		t.Fatal(small)
	}
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

func TestCompactAllSummarizesAndCaps(t *testing.T) {
	x, y, f1, f2 := 75.0, -30.0, int64(7), int64(9)
	list := []publicapi.LayerPlacement{
		{LaID: 1, ActorID: "a", FormID: &f1, Position: &publicapi.Position{X: &x, Y: &y}},
		{LaID: 2, ActorID: "b", FormID: &f2},
		{LaID: 3, ActorID: "c", FormID: &f1},
	}
	out := compactAll(list, allPlacementsInput{Limit: 2})
	if out.Count != 3 || !out.Truncated || len(out.List) != 2 || out.List[0].Position != nil || out.List[0].Cell != "C, -1" ||
		out.Summary == nil || out.Summary.Forms[0] != (publicapi.FormCount{FormID: 7, Count: 2}) || *out.Summary.Box != (publicapi.GraphBox{X1: 75, Y1: -30, X2: 75, Y2: -30}) {
		t.Fatalf("%+v %+v", out, out.Summary)
	}
	if list[0].Position == nil {
		t.Fatal("compacting changed the caller's rows")
	}
	if full := compactAll(list, allPlacementsInput{Full: true}); len(full.List) != 3 || full.Summary != nil || full.List[0].Position == nil {
		t.Fatalf("%+v", full)
	}
}

// The template avatar a with:["avatar"] read adds (sim-api formColor / formPictureObject) is how the
// graph draws an actor with no colour or picture of its own: compaction keeps it, unlike areaPicture.
func TestPlacementRowsKeepTemplateAvatar(t *testing.T) {
	in := `{"list":[{"laId":1,"id":"a","actor":{"id":"a","title":"A","formColor":"#c6dcba",` +
		`"formPictureObject":{"img":"pic.png","type":"image","width":120,"height":80}}}]}`
	got := string(placementRows(json.RawMessage(in)))
	for _, kept := range []string{`"formColor":"#c6dcba"`, `"formPictureObject":{"img":"pic.png","type":"image","width":120,"height":80}`} {
		if !strings.Contains(got, kept) {
			t.Errorf("lost %s: %s", kept, got)
		}
	}
}

// A posting's reply keeps what the next step acts on — its id and ref, the amount and the account's balance
// after it — and the type of a leg that was not completed; full answers as sim-api did.
func TestPostingRowsKeepTheBalanceAfterEachPosting(t *testing.T) {
	in := `{"list":[` +
		`{"id":1,"ref":"r1","amount":10.5,"parentAmount":0,"accountAmount":110.5,"accountHoldAmount":0,"comment":"row 1 p.3",` +
		`"accountId":"acc","actorId":"a","userId":7,"type":"completed","data":{"x":1},"isDone":true,"commission":0,"createdAt":1,"originalDate":2},` +
		`{"id":2,"ref":"r2","amount":5,"accountAmount":110.5,"accountHoldAmount":5,"accountId":"acc","type":"declined","comment":"over the limit"}]}`
	got := string(postingRows(json.RawMessage(in)))
	want := `{"list":[{"accountAmount":110.5,"accountId":"acc","amount":10.5,"id":1,"ref":"r1"},` +
		`{"accountAmount":110.5,"accountHoldAmount":5,"accountId":"acc","amount":5,"id":2,"ref":"r2","type":"declined"}]}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	shape := compactUnlessFull(postingRows)
	full, err := shape(map[string]json.RawMessage{"full": json.RawMessage("true")}, json.RawMessage(in))
	if err != nil || string(full) != in {
		t.Fatalf("full: %s %v", full, err)
	}
}
