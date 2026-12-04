package mcpserver

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestTransferPairCappedWindows(t *testing.T) {
	for _, tc := range []struct {
		name   string
		counts []int
		want   string
		calls  int
	}{{"cross-window", []int{2, 2, 2}, `"capped":true`, 2}, {"exact", []int{3, 0, 0}, `"count":3`, 3}, {"later", []int{3, 0, 1}, `"capped":true`, 3}} {
		t.Run(tc.name, func(t *testing.T) {
			index := 0
			send, calls := kbServer(t, func(method string, p map[string]json.RawMessage) string {
				if method != "transfer/filter/count" || string(p["between"]) != `{"a":"a","b":"b","direction":"both"}` {
					t.Fatalf("unexpected call %s %s", method, p["between"])
				}
				var cap int
				json.Unmarshal(p["cap"], &cap)
				n := tc.counts[index]
				index++
				return fmt.Sprintf(`{"count":%d,"capped":%v}`, min(n, cap), n > cap)
			})
			out := send("transfers_filter_count", fmt.Sprintf(`{"from":0,"to":%d,"cap":3,"between":{"a":"a","b":"b","direction":"both"}}`, 3*maxWindowMs))
			if !strings.Contains(out, tc.want) || !strings.Contains(out, `"count":3`) || len(*calls) != tc.calls {
				t.Fatalf("%d calls: %s", len(*calls), out)
			}
			if tc.name == "exact" && strings.Contains(out, `"capped":true`) {
				t.Fatal(out)
			}
		})
	}
}

func TestTransferPairCappedWindowCoverage(t *testing.T) {
	const to = 10 * maxWindowMs
	send, calls := kbServer(t, func(method string, p map[string]json.RawMessage) string {
		if method != "transfer/filter/count" || string(p["from"]) != fmt.Sprint(to-maxWindowMs) || string(p["to"]) != fmt.Sprint(to) {
			t.Errorf("unexpected window: %s %+v", method, p)
		}
		return `{"count":3,"capped":true}`
	})
	out := send("transfers_filter_count", fmt.Sprintf(`{"from":0,"to":%d,"cap":3,"between":{"a":"a","b":"b"}}`, to))
	if len(*calls) != 1 || !strings.Contains(out, `"windows":1`) || !strings.Contains(out, `"capped":true`) {
		t.Fatalf("%d calls: %s", len(*calls), out)
	}
	for _, want := range []string{
		"count stopped at cap; queried 1 of 5 allowed windows",
		"oldest queried window starting " + day(to-maxWindowMs),
		"Separately, the 5-window ceiling is " + day(to-maxWindows*maxWindowMs),
		"earlier windows were not queried",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing coverage %q: %s", want, out)
		}
	}
	if strings.Contains(out, "read 5 windows") || strings.Contains(out, "ask for it with to before") {
		t.Fatalf("reported unqueried windows as read or skipped them in continuation: %s", out)
	}
}
