package publicapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// layerClient answers every call with result and counts the calls.
func layerClient(t *testing.T, profile, result string) (*Client, *int) {
	t.Helper()
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		q := readSmart(t, r)
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":%s}`, q.ID, result)
	}))
	t.Cleanup(server.Close)
	c, err := New(Config{Origin: server.URL, Workspace: "workspace-a", APIKey: "synthetic", Profile: profile})
	if err != nil {
		t.Fatal(err)
	}
	return c, &calls
}

func TestLayerAnalysisRefusals(t *testing.T) {
	ctx := context.Background()
	from, to := int64(5), int64(5)
	c, calls := layerClient(t, "graph-read", `{}`)
	if _, err := c.GetLayerTimeline(ctx, LayerTimelineInput{LayerID: "L", From: &from, To: &to}); err == nil || !strings.Contains(err.Error(), "before") {
		t.Fatal("empty window accepted", err)
	}
	if _, err := c.GetLayerHistogram(ctx, LayerHistogramInput{Facets: []LayerFacetRequest{{Facet: "form"}}}); err == nil {
		t.Fatal("missing layer accepted")
	}
	if *calls != 0 {
		t.Fatalf("%d requests sent", *calls)
	}
	c, _ = layerClient(t, "graph-create", `{}`)
	if _, err := c.MatchLayerFilter(ctx, LayerFilterMatchInput{LayerID: "L"}); err == nil {
		t.Fatal("graph-create profile served the layer analysis")
	}
}

func TestLayerAnalysisRefusesBrokenAnswers(t *testing.T) {
	ctx := context.Background()
	c, _ := layerClient(t, "graph-read", `{"total":1,"matched":1,"facets":[]}`)
	if _, err := c.GetLayerHistogram(ctx, LayerHistogramInput{LayerID: "L", Facets: []LayerFacetRequest{{Facet: "form"}}}); err == nil || !strings.Contains(err.Error(), "do not match") {
		t.Fatal("facet count mismatch accepted", err)
	}
	c, _ = layerClient(t, "graph-read", `{"mode":"maybe","laIds":[1],"maxLaId":1}`)
	if _, err := c.MatchLayerFilter(ctx, LayerFilterMatchInput{LayerID: "L"}); err == nil || !strings.Contains(err.Error(), "unknown mode") {
		t.Fatal("unknown mode accepted", err)
	}
	c, _ = layerClient(t, "graph-read", `{"mode":"pass","laIds":null,"maxLaId":0}`)
	out, err := c.MatchLayerFilter(ctx, LayerFilterMatchInput{LayerID: "L"})
	if err != nil || out.LaIDs == nil || out.Count != 0 || out.Truncated {
		t.Fatal("empty match", out, err)
	}
}

func TestLayerTimelineDefaultLimit(t *testing.T) {
	ids, removed, nulls := make([]string, 150), make([]string, 150), make([]string, 150)
	for i := range ids {
		ids[i], removed[i], nulls[i] = fmt.Sprintf("%q", fmt.Sprint("a", i)), fmt.Sprint(i+1), "null"
	}
	col := func(v []string) string { return "[" + strings.Join(v, ",") + "]" }
	c, _ := layerClient(t, "graph-read", `{"actorIds":`+col(ids)+`,"titles":`+strings.ReplaceAll(col(nulls), "null", `""`)+
		`,"formIds":`+strings.ReplaceAll(col(nulls), "null", "0")+`,"laIds":`+col(nulls)+`,"addedAt":`+col(nulls)+`,"removedAt":`+col(removed)+
		`,"edges":{"edgeIds":[],"sourceIds":[],"targetIds":[],"laIds":[],"addedAt":[],"removedAt":[]},"truncated":false}`)
	out, err := c.GetLayerTimeline(context.Background(), LayerTimelineInput{LayerID: "L"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Actors) != 100 || out.ActorCount != 150 || !out.Truncated || out.Actors[0].ActorID != "a149" || out.Actors[0].RemovedAt != 150 || out.Edges == nil {
		t.Fatalf("timeline %+v", out)
	}
}
