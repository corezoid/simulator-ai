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

// graph-read may plan (a read) but never apply or revert; a dry run with no groups answers [].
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
	c, err := New(Config{Origin: backend.URL, Workspace: "ws", Profile: "graph-read", APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	in := LayerLayoutInput{LayerID: "L", GroupBy: LayoutGroupBy{Kind: "status"}}
	dry, err := c.LayerLayout(context.Background(), in)
	if err != nil || dry.Applied || dry.Plan == nil || dry.Plan.Groups == nil || dry.Moved != 0 {
		t.Fatalf("%+v %v", dry, err)
	}
	in.Apply = true
	if _, err = c.LayerLayout(context.Background(), in); err == nil || !strings.Contains(err.Error(), "apply is not available") {
		t.Fatal(err)
	}
	if _, err = c.RevertLayerLayout(context.Background(), LayoutRevertInput{LayerID: "L", LayoutID: "x"}); err == nil {
		t.Fatal("graph-read reverted a layout")
	}
	if strings.Join(methods, ",") != "graph/layer/layout/plan" {
		t.Fatalf("methods %v", methods)
	}
	c, _ = New(Config{Origin: backend.URL, Workspace: "ws", Profile: "read", APIKey: "k"})
	if _, err = c.LayerLayout(context.Background(), in); err == nil {
		t.Fatal("the read profile planned a layout")
	}
}
