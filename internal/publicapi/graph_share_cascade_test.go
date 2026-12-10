package publicapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/internal/simfake"
)

// shareDirectly makes the share the plan forecasts, as access_rules_save would, and returns the
// owner e-mails the backend sent.
func shareDirectly(t *testing.T, c *Client, f *simfake.Server, in GraphShareInput) map[int64]int {
	t.Helper()
	privs, _ := json.Marshal(in.Privs)
	if _, err := c.SaveAccessRules(context.Background(), AccessRulesSaveInput{AccessObject: AccessObject{ObjType: "actor", ObjID: in.RootID},
		Rules: []AccessRule{{UserID: in.UserID, Privs: privs}}}); err != nil {
		t.Fatal(err)
	}
	return f.Mailed()
}

// dmitrysLayer seeds graph g and layer l1 with n actors of Dmitry's on it; the caller holds rule
// on each of them, the grantee view.
func dmitrysLayer(n int, rule simfake.Privs) func(*simfake.Server) {
	return func(s *simfake.Server) {
		s.Put("l1", "Main", shareLayersForm, shareDmitry)
		s.Grant("l1", shareMe, rule)
		s.Grant("l1", shareAnn, shareView)
		s.Link("g", "l1")
		for i := range n {
			id := fmt.Sprintf("d%d", i)
			s.Put(id, "Dmitry's", sharePlain, shareDmitry)
			s.Grant(id, shareMe, rule)
			s.Grant(id, shareAnn, shareView)
			s.Place("l1", id)
		}
	}
}

// A grantee who owns the root, or created an ownerless one, keeps everything there, and sim-api
// cascades that rule, not the request: a view share rewrites every view rule below.
func TestGraphSharePlanGranteeKeepsRoot(t *testing.T) {
	for name, root := range map[string]func(*simfake.Server){
		"owner": func(s *simfake.Server) { s.Put("g", "Ann's", shareGraphs, shareAnn) },
		"creator": func(s *simfake.Server) {
			s.Put("g", "Ann's", shareGraphs, 0)
			s.ACL.Creators["g"] = shareAnn
			s.Grant("g", shareAnn, simfake.Full)
		},
	} {
		c, f := shareWorld(t, true, func(s *simfake.Server) {
			root(s)
			s.Grant("g", shareMe, simfake.Full)
			dmitrysLayer(4, simfake.Full)(s)
		})
		in := shareOf("g", shareAnn, SharePrivs{View: true})
		plan := mustPlan(t, c, in)
		if !plan.GranteeOwnsRoot || plan.CascadePrivs != fullShare || plan.Privs != (SharePrivs{View: true}) || !strings.Contains(plan.Next, "The grantee owns the root") {
			t.Fatalf("%s: %+v", name, plan)
		}
		if plan.WouldChange != 5 || plan.AlreadyShared != 1 || plan.OwnerEmails.Total != 5 || plan.OwnerEmails.ByOwner[0].OwnerID != shareDmitry || len(plan.Reduces) != 0 {
			t.Fatalf("%s: change %d, e-mails %+v", name, plan.WouldChange, plan.OwnerEmails)
		}
		if mailed := shareDirectly(t, c, f, in); mailed[shareDmitry] != plan.OwnerEmails.Total {
			t.Fatalf("%s: forecast %d e-mails, sent %v", name, plan.OwnerEmails.Total, mailed)
		}
	}
	// The same graph kept by somebody else: the view rules stay as they are, nobody is mailed.
	c, f := shareWorld(t, true, func(s *simfake.Server) {
		s.Put("g", "Mine", shareGraphs, shareMe)
		s.Grant("g", shareAnn, shareView)
		dmitrysLayer(4, simfake.Full)(s)
	})
	in := shareOf("g", shareAnn, SharePrivs{View: true})
	if plan := mustPlan(t, c, in); plan.GranteeOwnsRoot || plan.WouldChange != 0 || plan.OwnerEmails.Total != 0 || len(shareDirectly(t, c, f, in)) != 0 {
		t.Fatalf("not the keeper: %+v, sent %v", plan, f.Mailed())
	}
}

// graph/layer/actors/list cuts a page on placement rows and then drops those of deleted actors:
// an empty first page is not the end. The rows the cascade walks are still counted.
func TestGraphSharePlanDeletedPlacements(t *testing.T) {
	c, f := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(3)(s)
		s.Put("d", "Dmitry's", sharePlain, shareDmitry)
		s.Grant("d", shareMe, shareEdit)
		s.Place("l1", "d")
		for i := range sharePage + 20 { // placed last, so they fill the newest page
			id := fmt.Sprintf("gone%d", i)
			s.Put(id, "Deleted", sharePlain, shareDmitry)
			s.Grant(id, shareMe, shareEdit)
			s.ACL.Deleted[id] = true
			s.Place("l1", id)
		}
	})
	in := shareOf("g", shareAnn, SharePrivs{View: true})
	plan := mustPlan(t, c, in)
	if plan.NodeCount != sharePage+24 || plan.Layers[0].Nodes != sharePage+24 || plan.NotCoveredCount != sharePage+20 || !strings.Contains(plan.NotCovered[0].Reason, "not returned by its read") {
		t.Fatalf("nodes %d, not covered %d: %+v", plan.NodeCount, plan.NotCoveredCount, plan.NotCovered[:1])
	}
	// The live actors behind the empty page are read; the unread rows count as somebody's change.
	want := []ShareOwnerMails{{Unknown: true, Count: sharePage + 20}, {OwnerID: shareDmitry, Nick: "Dmitry", Count: 1}}
	if fmt.Sprint(plan.OwnerEmails.ByOwner) != fmt.Sprint(want) || plan.WouldChange != sharePage+26 {
		t.Fatalf("e-mails %+v, change %d", plan.OwnerEmails, plan.WouldChange)
	}
	if mailed := shareDirectly(t, c, f, in); mailed[shareDmitry] > plan.OwnerEmails.Total {
		t.Fatalf("forecast %d e-mails, sent %v", plan.OwnerEmails.Total, mailed)
	}
}

// A workspace owner sees every actor and its cascade is not limited to rules of its own; no public
// read says so, and the forecast counts every change without relying on it.
func TestGraphSharePlanWorkspaceOwner(t *testing.T) {
	seed := func(s *simfake.Server) {
		s.ACL.WorkspaceOwner = true
		s.Put("g", "Dmitry's graph", shareGraphs, shareDmitry)
		s.Put("l1", "Main", shareLayersForm, shareDmitry)
		s.Link("g", "l1")
		for i := range 3 {
			id := fmt.Sprintf("d%d", i)
			s.Put(id, "Dmitry's", sharePlain, shareDmitry)
			s.Place("l1", id)
		}
	}
	c, f := shareWorld(t, true, seed)
	in := shareOf("g", shareAnn, SharePrivs{Modify: true})
	plan := mustPlan(t, c, in)
	if plan.WouldChange != 5 || plan.OwnerEmails.Total != 5 || plan.NotCoveredCount != 0 || plan.Refusal != "" {
		t.Fatalf("plan: %+v", plan)
	}
	if mailed := shareDirectly(t, c, f, in); mailed[shareDmitry] != 5 {
		t.Fatalf("sent %v", mailed)
	}
	// Shared now, but through no rule of the caller's own: still counted, never under-counted.
	if plan = mustPlan(t, c, in); plan.WouldChange != 4 || plan.AlreadyShared != 1 || plan.OwnerEmails.Total != 4 {
		t.Fatalf("after the share: %+v", plan)
	}
	// With an API key the caller is nobody: the same graph, every changed object an e-mail.
	c, _ = shareWorld(t, false, seed)
	if plan = mustPlan(t, c, in); plan.CallerKnown || plan.OwnerEmails.Total != 5 || plan.OwnerEmails.ByOwner[0].OwnerID != shareDmitry {
		t.Fatalf("API key: %+v", plan)
	}
}
