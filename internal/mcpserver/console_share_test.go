package mcpserver

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/corezoid/simulator-ai/internal/simfake"
)

// seedShare is graph g with layer l and two actors on it: one the caller's (member 1), one
// member 2's that the caller may modify. Member 3 is the grantee, 9 a group.
func seedShare(f *simfake.Server) {
	f.Set(func(s *simfake.Server) {
		s.KB.SystemForms = map[string]int64{"Graphs": 8, "Layers": 7}
		s.ACL = simfake.NewACL(1)
		s.ACL.Members = map[int64]simfake.Member{1: {SaID: 101, Nick: "Me"}, 2: {SaID: 102, Nick: "Dmitry"}, 3: {SaID: 103, Nick: "Ann"}, 9: {SaID: 109, Nick: "Team", Type: "group"}}
		s.Put("g", "Plan", 8, 1)
		s.Put("l", "Main", 7, 1)
		s.Link("g", "l")
		s.Put("mine", "Mine", 20, 1)
		s.Put("theirs", "Theirs", 20, 2)
		s.Grant("theirs", 1, simfake.Privs{View: true, Modify: true})
		s.Place("l", "mine")
		s.Place("l", "theirs")
	})
}

func TestGraphSharePlanTool(t *testing.T) {
	call, f := fakeConsole(t)
	seedShare(f)
	out, failed := call("graph_share_plan", `{"rootId":"g","userId":3,"privs":{"view":true}}`)
	var plan publicapi.GraphSharePlan
	if err := json.Unmarshal([]byte(out), &plan); failed || err != nil {
		t.Fatal(out, err)
	}
	// The run's credential names nobody here, so all four actors count as somebody else's; this
	// host has not opted in to shares that e-mail owners, so the plan says it would be refused.
	if plan.Root.Kind != "graph" || plan.NodeCount != 2 || plan.WouldChange != 4 || plan.OwnerEmails.Total != 4 || plan.CallerKnown || plan.ConfirmToken != "" || !strings.Contains(plan.Refusal, "SIMULATOR_AI_SHARE_EMAILS=ask") {
		t.Fatalf("plan: %s", out)
	}
	if n := f.Count("access_rule/actor/share"); n != 0 {
		t.Fatalf("the forecast wrote %d shares", n)
	}
	for args, want := range map[string]string{
		`{"rootId":"g","userId":3,"privs":{"view":true,"sign":true}}`: "",
		`{"rootId":"g","userId":3}`:                                   "",
		`{"rootId":"g","userId":3,"privs":{"view":true},"confirm":1}`: "",
		`{"rootId":"g","userId":3,"privs":{}}`:                        "grants nothing",
		`{"rootId":"mine","userId":3,"privs":{"view":true}}`:          "neither a Graphs actor nor a layer",
	} {
		if out, failed := call("graph_share_plan", args); !failed || !strings.Contains(out, want) {
			t.Errorf("%s: %s", args, out)
		}
	}
	if out, failed = call("graph_share_plan", `{"rootId":"g","userId":9,"privs":{"view":true}}`); failed || !strings.Contains(out, "is a group") || strings.Contains(out, "confirmToken") {
		t.Fatalf("group: %s", out)
	}
}

// The forecast is a read-only tool of console-full and of the relay's people group; the plain
// console catalog has no room for it.
func TestGraphShareCatalog(t *testing.T) {
	full := consoleTools(t, "console-full").ListTools()
	plan := full["graph_share_plan"]
	if plan == nil || consoleTools(t, "console").ListTools()["graph_share_plan"] != nil {
		t.Fatal("graph_share_plan belongs to console-full only")
	}
	if a := plan.Tool.Annotations; a.ReadOnlyHint == nil || !*a.ReadOnlyHint || a.DestructiveHint == nil || *a.DestructiveHint {
		t.Fatalf("annotations: %+v", a)
	}
	if groups := fmt.Sprint(plan.Tool.Meta.AdditionalFields[groupsMeta]); groups != "[people]" {
		t.Fatalf("groups: %s", groups)
	}
	schema, _ := json.Marshal(plan.Tool)
	for _, field := range []string{`"rootId"`, `"userId"`, `"allowGroup"`, `"ownerEmails"`, `"notCovered"`, `"confirmToken"`, `"refusal"`} {
		if !strings.Contains(string(schema), field) {
			t.Errorf("schema lacks %s", field)
		}
	}
	for _, profile := range []string{"read", "graph-read", "graph-create", "smart-forms"} {
		c, err := publicapi.New(publicapi.Config{Origin: "http://127.0.0.1:1", Workspace: "ws", Profile: profile, APIKey: "k"})
		if err != nil {
			t.Fatal(profile, err)
		}
		if New(c).ListTools()["graph_share_plan"] != nil {
			t.Errorf("%s has graph_share_plan", profile)
		}
	}
}
