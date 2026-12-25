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

const textSearchRefusal = `{"code":-32602,"message":"invalid params: text search over transactions and transfers is disabled on this host, filter by ref or transferId instead","data":{"reason":"invalidParams"}}`

// textOffServer is a host with the text search off: transaction/filter and transfer/filter refuse a query.
func textOffServer(t *testing.T) func(tool, args string) string {
	t.Helper()
	answer := func(method string, params map[string]json.RawMessage) string {
		if params["query"] != nil {
			return `"error":` + textSearchRefusal
		}
		if method == "actor/context/get" {
			return `"result":{"actor":{"id":"c22","title":"Contract №22"},"data":[]}`
		}
		return `"result":{"list":[]}`
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID     string                     `json:"id"`
			Method string                     `json:"method"`
			Params map[string]json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		if q.Method != "batch" {
			_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,%s}`, q.ID, answer(q.Method, q.Params))
			return
		}
		var list []struct {
			Method string                     `json:"method"`
			Params map[string]json.RawMessage `json:"params"`
		}
		_ = json.Unmarshal(q.Params["list"], &list)
		items := make([]string, len(list))
		for i, item := range list {
			items[i] = fmt.Sprintf(`{"id":"%d",%s}`, i, answer(item.Method, item.Params))
		}
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":{"list":[%s]}}`, q.ID, strings.Join(items, ","))
	}))
	t.Cleanup(api.Close)
	c, err := publicapi.New(publicapi.Config{Origin: api.URL, Workspace: "ws", Profile: "console-full", Authorization: "Simulator user-jwt"})
	if err != nil {
		t.Fatal(err)
	}
	s := New(c)
	return func(tool, args string) string {
		msg := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, args)
		b, _ := json.Marshal(s.HandleMessage(context.Background(), json.RawMessage(msg)))
		return string(b)
	}
}

// The agent reads why a text search is refused and what to filter by, and the params say it upfront.
func TestTextSearchOff(t *testing.T) {
	send := textOffServer(t)
	tools := consoleTools(t, "console-full").ListTools()
	for _, name := range []string{"transactions_filter", "transactions_filter_count", "transfers_filter", "transfers_filter_count"} {
		r := send(name, `{"query":"rent"}`)
		if !strings.Contains(r, `"isError":true`) || !strings.Contains(r, "disabled on this host, filter by ref") {
			t.Errorf("%s: %s", name, r)
		}
		var in struct {
			Properties map[string]struct {
				Description string `json:"description"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(listed(tools[name].Tool).RawInputSchema, &in); err != nil || !strings.Contains(in.Properties["query"].Description, "disabled on this host") {
			t.Errorf("%s: query does not name the refusal (%v): %s", name, err, in.Properties["query"].Description)
		}
	}
	if r := send("transfers_filter", `{"ref":"inv-1"}`); strings.Contains(r, `"isError":true`) {
		t.Errorf("a filter without a text: %s", r)
	}
}

// Payments found by the contract's number cannot be searched there: the card says so.
func TestCardPaymentsTextSearchOff(t *testing.T) {
	r := textOffServer(t)("entity_context_get", `{"actorId":"c22","fields":["actor","payments"]}`)
	if !strings.Contains(r, `"paymentsNote":"`+paymentsTextOff) || strings.Contains(r, `"payments":`) || strings.Contains(r, `"isError":true`) {
		t.Fatal(r)
	}
}
