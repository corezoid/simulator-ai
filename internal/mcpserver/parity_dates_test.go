package mcpserver

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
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

// msParam is a param description that names Unix milliseconds; momentWords keeps the ones about a
// moment (a window bound, a timestamp, a date), so a duration in ms is not taken for a date.
var (
	msParam     = regexp.MustCompile(`(?i)\bms\b|millisecond`)
	momentWords = regexp.MustCompile(`(?i)\bunix\b|timestamp|window|\bdate\b|\btime\b`)
)

// secondsParam is a param description that names Unix seconds (not milliseconds).
var secondsParam = regexp.MustCompile(`(?i)\bseconds?\b`)

// notMsDates are params documented in ms that are not converted: transaction_get matches createdAt
// exactly, so a date in seconds finds nothing either way; sim-api itself reads an originalDate up to
// INT32_MAX as seconds (e_transaction.NormalizeOriginalDate).
var notMsDates = []string{"transaction_get.createdAt", "transaction_create.originalDate", "transaction_by_actor_ref_create.originalDate"}

// Every integer param a tool documents in ms is converted from seconds and says so; every param the
// note names is an integer the schema does not document in seconds.
func TestMsDatesCoverDocumentedParams(t *testing.T) {
	note := regexp.MustCompile(`Seconds in ([A-Za-z/]+) are converted to ms\.`)
	for _, profile := range []string{"read", "graph-read", "reactions-read", "console", "console-full"} {
		for name, tool := range consoleTools(t, profile).ListTools() {
			var schema struct {
				Properties map[string]struct {
					Type        any    `json:"type"`
					Description string `json:"description"`
				} `json:"properties"`
			}
			raw := tool.Tool.RawInputSchema
			if len(raw) == 0 {
				raw, _ = json.Marshal(tool.Tool.InputSchema)
			}
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatal(err)
			}
			var noted []string
			if m := note.FindStringSubmatch(tool.Tool.Description); m != nil {
				noted = strings.Split(m[1], "/")
			}
			for k, p := range schema.Properties {
				documented := p.Type == "integer" && msParam.MatchString(p.Description) && momentWords.MatchString(p.Description) && !slices.Contains(notMsDates, name+"."+k)
				if documented != slices.Contains(noted, k) {
					t.Errorf("%s %s.%s: documented in ms %v, converted %v (%q)", profile, name, k, documented, !documented, p.Description)
				}
			}
			for _, k := range noted {
				if p, ok := schema.Properties[k]; !ok || p.Type != "integer" || secondsParam.MatchString(p.Description) {
					t.Errorf("%s %s converts %s, not an integer date in ms", profile, name, k)
				}
			}
		}
	}
}
