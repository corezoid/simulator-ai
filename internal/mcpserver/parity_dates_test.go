package mcpserver

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// A positive date up to the largest int32 is in seconds and becomes ms; 0, ms and the rest stay.
func TestSecondsToMs(t *testing.T) {
	for _, tc := range []struct{ in, want int64 }{
		{0, 0},
		{1, 1000},
		{1743465599, 1743465599000},
		{2147483647, 2147483647000},
		{2147483648, 2147483648},
		{1743465599999, 1743465599999},
		{-1, -1},
	} {
		if got := secondsToMs(tc.in); got != tc.want {
			t.Errorf("secondsToMs(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
	if msDate(nil) != nil || *msDate(new(int64)) != 0 {
		t.Fatal("msDate changed an absent or zero date")
	}
	args := map[string]json.RawMessage{"from": json.RawMessage(`1743465599`), "to": json.RawMessage(`1743465599999`),
		"originalDate": json.RawMessage(`null`), "a": json.RawMessage(`"1743465599"`), "b": json.RawMessage(`1743465599.5`), "c": json.RawMessage(`0`)}
	datesToMs(args, []string{"from", "to", "originalDate", "a", "b", "c", "absent"})
	got, _ := json.Marshal(args)
	if string(got) != `{"a":"1743465599","b":1743465599.5,"c":0,"from":1743465599000,"originalDate":null,"to":1743465599999}` {
		t.Fatal(string(got))
	}
}

// A model that sends seconds gets the balance on that date, not the empty one of January 1970: the
// backend receives ms on the plain and the windowed (Around) paths, and chart_data_get too.
func TestDatesInSecondsSentAsMs(t *testing.T) {
	send, calls := parityServer(t, "console-full")
	for _, tc := range []struct {
		tool, args, method string
		want               map[string]string // a param absent from want must not be sent
	}{
		{"account_by_id_get", `{"accountId":"row","to":1743465599}`, "account_actor/by-id/get", map[string]string{"to": "1743465599000"}},
		{"accounts_list", `{"actorId":"a","nameId":"n","from":1740787200,"to":1743465599999}`, "account_actor/list", map[string]string{"from": "1740787200000", "to": "1743465599999"}},
		{"transactions_filter", `{"from":1743465600,"to":1746057599}`, "transaction/filter", map[string]string{"from": "1743465600000", "to": "1746057599000"}},
		{"history_list", `{"objType":"actor","objId":"a","from":0,"to":1743465599}`, "history/list", map[string]string{"from": "0", "to": "1743465599000"}},
		{"trigger_calls_list", `{"from":1743465600,"to":1746057599999}`, "trigger/calls/filter", map[string]string{"from": "1743465600000", "to": "1746057599999"}},
		{"chart_data_get", `{"chartId":"c","from":1743465600,"to":1746057599}`, "dashboard/get", map[string]string{"from": "1743465600000", "to": "1746057599000"}},
	} {
		*calls = nil
		send(fmt.Sprintf(`"method":"tools/call","params":{"name":%q,"arguments":%s}`, tc.tool, tc.args))
		var sent map[string]json.RawMessage
		for _, c := range *calls {
			if c.Method == tc.method {
				sent = c.Params
			}
		}
		if sent == nil {
			t.Errorf("%s made no %s call", tc.tool, tc.method)
			continue
		}
		for _, k := range []string{"from", "to"} {
			if got := string(sent[k]); got != tc.want[k] {
				t.Errorf("%s sent %s %q, want %q", tc.tool, k, got, tc.want[k])
			}
		}
	}
}

// secondsParam is a param description that names Unix seconds (not milliseconds).
var secondsParam = regexp.MustCompile(`(?i)\bseconds?\b`)

// secondsAccepted is how sim-api describes a milliseconds param that also takes seconds: the param is
// still in ms.
const secondsAccepted = "a value up to 2147483647 is read as seconds"

// Every MsDates name is an integer param the tool does not document in seconds (integerParams checks
// the type at startup; this also keeps a seconds param from being multiplied).
func TestMsDatesAreMsParams(t *testing.T) {
	tools := consoleTools(t, "console-full").ListTools()
	for _, pt := range append(allParityTools(), knowledgeTools...) {
		if len(pt.MsDates) == 0 {
			continue
		}
		var schema struct {
			Properties map[string]struct {
				Type        any    `json:"type"`
				Description string `json:"description"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(tools[pt.Name].Tool.RawInputSchema, &schema); err != nil {
			t.Fatalf("%s: %v", pt.Name, err)
		}
		for _, k := range pt.MsDates {
			if p, ok := schema.Properties[k]; !ok || p.Type != "integer" || secondsParam.MatchString(strings.ReplaceAll(p.Description, secondsAccepted, "")) {
				t.Errorf("%s converts %s, not an integer date in ms (%q)", pt.Name, k, p.Description)
			}
		}
	}
}
