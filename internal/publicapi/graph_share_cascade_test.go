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

// What the worker would write is known when the caller's own rule and effective privileges agree:
// a share limited to the caller's privileges settles, and the grantee's own actors, which the
// worker keeps whole, are not counted again.
func TestGraphSharePlanConverges(t *testing.T) {
	c, f := shareWorld(t, true, func(s *simfake.Server) {
		s.Put("g", "Mine", shareGraphs, shareMe)
		s.Put("l1", "Main", shareLayersForm, shareMe)
		s.Link("g", "l1")
		for i := range 3 {
			id := fmt.Sprintf("d%d", i)
			s.Put(id, "Dmitry's", sharePlain, shareDmitry)
			s.Grant(id, shareMe, shareView) // view only: a modify share lands as view there
			s.Place("l1", id)
		}
		for i := range 5 {
			id := fmt.Sprintf("ann%d", i)
			s.Put(id, "Ann's", sharePlain, shareAnn)
			s.Grant(id, shareMe, shareEdit)
			s.Place("l1", id)
		}
	})
	in := shareOf("g", shareAnn, SharePrivs{Modify: true})
	plan := mustPlan(t, c, in)
	// The grantee's own five actors are whole already: nothing is written there, nobody mailed.
	if plan.WouldChange != 5 || plan.AlreadyShared != 5 || plan.OwnerEmails.Total != 3 || plan.OwnerEmails.ByOwner[0].OwnerID != shareDmitry {
		t.Fatalf("first plan: %+v", plan)
	}
	if mailed := shareDirectly(t, c, f, in); len(mailed) != 1 || mailed[shareDmitry] != 3 {
		t.Fatalf("sent %v", mailed)
	}
	if plan = mustPlan(t, c, in); plan.WouldChange != 0 || plan.OwnerEmails.Total != 0 || plan.Refusal != "" {
		t.Fatalf("the plan after the share does not settle: %+v", plan)
	}
	if mailed := shareDirectly(t, c, f, in); mailed[shareDmitry] != 3 {
		t.Fatalf("the repeated share mailed again: %v", mailed)
	}
}

// A backend that does not answer the related data asked for leaves every owner unknown: counted.
func TestGraphSharePlanWithoutRelatedData(t *testing.T) {
	c, _ := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(2)(s)
		s.Put("orphan", "No owner", sharePlain, 0)
		s.Grant("orphan", shareMe, shareEdit)
		s.Place("l1", "orphan")
		s.ACL.NoWith = true
	})
	plan := mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{View: true}))
	if plan.WouldChange != 5 || plan.OwnerEmails.Total != 5 || !plan.OwnerEmails.ByOwner[0].Unknown || !strings.Contains(plan.Refusal, "may not modify the root") {
		t.Fatalf("no related data: %+v", plan)
	}
}

// The grantee's sign on the root: the plan warns that a share by other means would clear it.
func TestGraphSharePlanSignOnRoot(t *testing.T) {
	c, _ := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(1)(s)
		s.Grant("g", shareAnn, simfake.Privs{View: true, Sign: true})
	})
	if plan := mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{View: true})); !strings.Contains(plan.Next, "holds sign, ds or execute on the root") || plan.AlreadyShared != 1 {
		t.Fatalf("sign on the root: %+v", plan)
	}
	c, _ = shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(1)(s)
		for i := range maxShareLayers {
			id := fmt.Sprintf("layer%d", i)
			s.Put(id, "Layer", shareLayersForm, shareMe)
			s.Link("g", id)
		}
	})
	if _, err := c.PlanGraphShare(context.Background(), shareOf("g", shareAnn, SharePrivs{View: true})); err == nil || !strings.Contains(err.Error(), "layers: too many") {
		t.Fatalf("too many layers: %v", err)
	}
}

// A group's rule below the root is rewritten by the worker even when its privileges stay, so it
// counts as a change; and an actor without an owner is left out only when the read shows owners.
func TestGraphSharePlanGroupAndOwnerProof(t *testing.T) {
	c, _ := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(1)(s)
		s.Put("d", "Dmitry's", sharePlain, shareDmitry)
		s.Grant("d", shareMe, shareEdit)
		s.Place("l1", "d")
		for _, id := range []string{"g", "l1", "a0", "d"} {
			s.Grant(id, shareTeam, shareView)
			s.Grant(id, shareAnn, shareView)
		}
	})
	in := shareOf("g", shareTeam, SharePrivs{View: true})
	in.AllowGroup = true
	if plan := mustPlan(t, c, in); plan.WouldChange != 3 || plan.AlreadyShared != 1 || plan.OwnerEmails.Total != 1 || plan.OwnerEmails.ByOwner[0].OwnerID != shareDmitry {
		t.Fatalf("group: %+v", plan)
	}
	if plan := mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{View: true})); plan.WouldChange != 0 || plan.OwnerEmails.Total != 0 {
		t.Fatalf("a person with the same rules: %+v", plan)
	}
	// No actor of the read has an owner: nothing shows the owner data was served.
	c, _ = shareWorld(t, false, func(s *simfake.Server) {
		for _, a := range []struct {
			id   string
			form int64
		}{{"g", shareGraphs}, {"l1", shareLayersForm}, {"a", sharePlain}} {
			s.Put(a.id, a.id, a.form, 0)
			s.Grant(a.id, shareMe, shareEdit)
		}
		s.Link("g", "l1")
		s.Place("l1", "a")
	})
	if plan := mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{View: true})); plan.OwnerEmails.Total != 3 || !plan.OwnerEmails.ByOwner[0].Unknown {
		t.Fatalf("no owner in the whole read: %+v", plan.OwnerEmails)
	}
}

// By default a share that would e-mail other owners is refused in the plan already, with the
// numbers; only SIMULATOR_AI_SHARE_EMAILS=ask leaves it to the person. A share that e-mails nobody
// is planned either way.
func TestGraphSharePlanEmailsDefault(t *testing.T) {
	c, f := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(1)(s)
		s.Put("d", "Dmitry's", sharePlain, shareDmitry)
		s.Grant("d", shareMe, shareEdit)
		s.Place("l1", "d")
	})
	in := shareOf("g", shareAnn, SharePrivs{View: true})
	for setting, asks := range map[string]bool{"": false, "refuse": false, "yes": false, "true": false, "ASK ": true, "ask": true} {
		host, err := New(Config{Origin: f.URL, Workspace: "ws", Profile: "console-full", Authorization: c.config.Authorization, ShareEmails: setting})
		if err != nil {
			t.Fatal(err)
		}
		plan := mustPlan(t, host, in)
		if plan.OwnerEmails.Total != 1 || (plan.ConfirmToken != "") != asks {
			t.Fatalf("%q: %+v", setting, plan)
		}
		if !asks && (!strings.Contains(plan.Refusal, "1 \"Access changed\" e-mail(s): 1 to Dmitry (user 2). This server does not send such e-mails") || !strings.Contains(plan.Refusal, "SIMULATOR_AI_SHARE_EMAILS=ask") || !strings.Contains(plan.Next, plan.Refusal)) {
			t.Fatalf("%q: refusal %q, next %q", setting, plan.Refusal, plan.Next)
		}
	}
	// A share that e-mails nobody is planned, with its token, under the default too.
	own, f := shareWorld(t, true, ownGraph(2))
	host, err := New(Config{Origin: f.URL, Workspace: "ws", Profile: "console-full", Authorization: own.config.Authorization})
	if err != nil {
		t.Fatal(err)
	}
	if plan := mustPlan(t, host, in); plan.OwnerEmails.Total != 0 || plan.Refusal != "" || plan.ConfirmToken == "" {
		t.Fatalf("no e-mails, default: %+v", plan)
	}
	env := map[string]string{"SIMULATOR_AI_ORIGIN": f.URL, "SIMULATOR_AI_WORKSPACE": "ws", "SIMULATOR_AI_API_KEY": "k", "SIMULATOR_AI_SHARE_EMAILS": "ask"}
	if cfg, err := LoadConfig(func(k string) string { return env[k] }); err != nil || cfg.ShareEmails != "ask" {
		t.Fatalf("setting not read from the environment: %v", err)
	}
}
