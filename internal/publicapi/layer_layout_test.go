package publicapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Plan needs modify on the layer, so the read-only profiles call none of the three; apply asks for
// the planHash of a dry run before any request.
func TestLayerLayoutProfiles(t *testing.T) {
	var methods []string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID     string `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		methods = append(methods, q.Method)
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":{"planHash":"s2:aa","total":0,"moved":0,"fixed":0}}`, q.ID)
	}))
	defer backend.Close()
	in := LayerLayoutInput{LayerID: "L", GroupBy: LayoutGroupBy{Kind: "status"}}
	for _, profile := range []string{"graph-read", "read"} {
		c, err := New(Config{Origin: backend.URL, Workspace: "ws", Profile: profile, APIKey: "k"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = c.LayerLayout(context.Background(), in); err == nil {
			t.Errorf("%s planned a layout", profile)
		}
		if _, err = c.RevertLayerLayout(context.Background(), LayoutRevertInput{LayerID: "L", LayoutID: "x"}); err == nil {
			t.Errorf("%s reverted a layout", profile)
		}
	}
	c, err := New(Config{Origin: backend.URL, Workspace: "ws", Profile: "console-full", APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	dry, err := c.LayerLayout(context.Background(), in)
	if err != nil || dry.Applied || dry.Plan == nil || dry.Plan.Groups == nil || dry.Moved != 0 {
		t.Fatalf("%+v %v", dry, err)
	}
	in.Apply = true
	if _, err = c.LayerLayout(context.Background(), in); err == nil || !strings.Contains(err.Error(), "planHash") {
		t.Fatal(err)
	}
	if strings.Join(methods, ",") != "graph/layer/layout/plan" {
		t.Fatalf("methods %v", methods)
	}
}
