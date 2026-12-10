package publicapi

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/corezoid/simulator-ai/internal/simfake"
)

func mustPlan(t *testing.T, c *Client, in GraphShareInput) GraphSharePlan {
	t.Helper()
	plan, err := c.PlanGraphShare(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestGraphSharePlanOwnGraph(t *testing.T) {
	c, f := shareWorld(t, true, ownGraph(3))
	plan := mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{Modify: true}))
	if plan.Root.Kind != "graph" || plan.Root.Title != "Plan" || len(plan.Layers) != 1 || plan.Layers[0].Nodes != 3 || plan.NodeCount != 3 || plan.ObjectCount != 5 {
		t.Fatalf("shape: %+v", plan)
	}
	if plan.WouldChange != 5 || plan.AlreadyShared != 0 || plan.OwnerEmails.Total != 0 || len(plan.OwnerEmails.ByOwner) != 0 || !plan.CallerKnown {
		t.Fatalf("forecast: %+v", plan)
	}
	if plan.Grantee.Kind != "user" || plan.Grantee.Nick != "Ann" || !plan.Privs.View || plan.CascadePrivs != (SharePrivs{View: true, Modify: true}) || plan.GranteeOwnsRoot || plan.Refusal != "" || plan.ConfirmToken == "" || plan.ConfirmTokenExpiresIn != 600 {
		t.Fatalf("grantee or token: %+v", plan)
	}
	if len(plan.NeverCovered) == 0 || plan.NotCoveredCount != 0 || !strings.HasPrefix(plan.Next, "Nothing was changed. No owner") {
		t.Fatalf("notes: %+v", plan)
	}
	if n := f.Count("access_rule/actor/share"); n != 0 || len(f.Shared()) != 0 {
		t.Fatalf("a plan wrote %d shares", n)
	}
	// What is already shared as asked is not counted again.
	f.Set(func(s *simfake.Server) {
		for _, id := range []string{"g", "l1", "a0", "a1"} {
			s.Grant(id, shareAnn, shareEdit)
		}
	})
	if plan = mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{Modify: true})); plan.WouldChange != 1 || plan.AlreadyShared != 4 {
		t.Fatalf("after a partial share: change %d, shared %d", plan.WouldChange, plan.AlreadyShared)
	}
}

func TestGraphSharePlanCountsForeignOwners(t *testing.T) {
	seed := func(s *simfake.Server) {
		ownGraph(2)(s)
		for i := range 3 {
			id := fmt.Sprintf("d%d", i)
			s.Put(id, "Dmitry's", sharePlain, shareDmitry)
			s.Grant(id, shareMe, shareEdit)
			s.Place("l1", id)
		}
		s.Put("orphan", "No owner", sharePlain, 0)
		s.Grant("orphan", shareMe, shareEdit)
		s.Place("l1", "orphan")
		s.Place("l1", "d0") // placed twice: one object, one e-mail
	}
	c, _ := shareWorld(t, true, seed)
	plan := mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{View: true}))
	// The actor without an owner changes too, and sim-api mails nobody for it.
	want := []ShareOwnerMails{{OwnerID: shareDmitry, Nick: "Dmitry", Count: 3}}
	if plan.OwnerEmails.Total != 3 || fmt.Sprint(plan.OwnerEmails.ByOwner) != fmt.Sprint(want) || plan.NodeCount != 6 || plan.WouldChange != 8 {
		t.Fatalf("e-mails %+v, nodes %d, change %d", plan.OwnerEmails, plan.NodeCount, plan.WouldChange)
	}
	if !strings.Contains(plan.Next, "3 \"Access changed\" e-mail(s)") {
		t.Fatalf("next: %s", plan.Next)
	}
	// A rule the caller cannot be shown to cover is a change, even when it equals the request.
	c, f := shareWorld(t, true, seed)
	f.Set(func(s *simfake.Server) {
		s.Grant("d1", shareAnn, shareEdit)
		s.Grant("d1", shareMe, shareView)
		s.Grant("d2", shareAnn, shareView)
	})
	plan = mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{Modify: true}))
	if plan.OwnerEmails.Total != 3 || plan.AlreadyShared != 0 {
		t.Fatalf("clipped share: e-mails %d, already shared %d", plan.OwnerEmails.Total, plan.AlreadyShared)
	}
	// On d1 the grantee holds modify and the caller only view: the cascade would write view there.
	if len(plan.Reduces) != 1 || plan.Reduces[0].ID != "d1" || !strings.Contains(plan.Refusal, "more than you may do there") || plan.ConfirmToken != "" {
		t.Fatalf("clipped share is a reduction: %+v, %q", plan.Reduces, plan.Refusal)
	}
	// An API key names nobody: the caller's own actors count as somebody else's.
	c, _ = shareWorld(t, false, seed)
	if plan = mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{View: true})); plan.CallerKnown || plan.OwnerEmails.Total != 7 {
		t.Fatalf("unknown caller: known %v, e-mails %d", plan.CallerKnown, plan.OwnerEmails.Total)
	}
}

func TestGraphSharePlanNotCovered(t *testing.T) {
	c, _ := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(1)(s)
		s.Put("secret", "Hidden", sharePlain, shareDmitry)
		s.Place("l1", "secret")
		s.Put("inner", "Inner layer", shareLayersForm, shareMe)
		s.Put("deep", "Deep", sharePlain, shareDmitry)
		s.Place("inner", "deep")
		s.Place("l1", "inner")
		s.Put("l2", "Private layer", shareLayersForm, shareDmitry)
		s.Link("l2", "g") // the cascade follows the edge either way
		s.Put("note", "A note", sharePlain, shareMe)
		s.Link("g", "note")
	})
	plan := mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{View: true}))
	reasons := map[string]string{}
	for _, r := range plan.NotCovered {
		reasons[r.ID] = r.Reason
	}
	if plan.NotCoveredCount != 3 || !strings.Contains(reasons["secret"], "may not view") || !strings.Contains(reasons["inner"], "placed as a node") || !strings.Contains(reasons["l2"], "not readable") {
		t.Fatalf("not covered: %+v", plan.NotCovered)
	}
	// The two unreadable objects count as changes owned by somebody unknown; the nested layer's
	// own actor is shared, the actor inside it is not read at all.
	if plan.OwnerEmails.Total != 2 || !plan.OwnerEmails.ByOwner[0].Unknown || plan.ObjectCount != 6 || len(plan.Layers) != 1 || plan.Refusal != "" {
		t.Fatalf("forecast: %+v", plan)
	}
}

func TestGraphSharePlanLayerRoot(t *testing.T) {
	c, f := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(2)(s)
		s.Put("l9", "Other layer", shareLayersForm, shareMe)
		s.Link("g", "l9")
		s.Put("x", "Elsewhere", sharePlain, shareMe)
		s.Place("l9", "x")
	})
	plan := mustPlan(t, c, shareOf("l1", shareAnn, SharePrivs{View: true}))
	if plan.Root.Kind != "layer" || plan.NodeCount != 2 || len(plan.ParentGraphs) != 1 || plan.ParentGraphs[0].ID != "g" || plan.ParentGraphs[0].GranteeView || !plan.ParentGraphs[0].Grant {
		t.Fatalf("layer plan: %+v", plan)
	}
	if plan.ObjectCount != 4 || plan.WouldChange != 4 { // the layer, two actors and the graph's view rule
		t.Fatalf("objects %d, change %d", plan.ObjectCount, plan.WouldChange)
	}
	f.Set(func(s *simfake.Server) { s.Grant("g", shareAnn, shareView) })
	if plan = mustPlan(t, c, shareOf("l1", shareAnn, SharePrivs{View: true})); !plan.ParentGraphs[0].GranteeView || plan.ParentGraphs[0].Grant || plan.ObjectCount != 3 {
		t.Fatalf("graph already viewable: %+v", plan.ParentGraphs)
	}
	// A graph somebody else owns and the caller may only view cannot be opened for the grantee.
	c, _ = shareWorld(t, true, func(s *simfake.Server) {
		s.Put("g", "Theirs", shareGraphs, shareDmitry)
		s.Grant("g", shareMe, shareView)
		s.Put("l1", "Mine", shareLayersForm, shareMe)
		s.Link("g", "l1")
	})
	if plan = mustPlan(t, c, shareOf("l1", shareAnn, SharePrivs{View: true})); plan.ParentGraphs[0].Grant || plan.ParentGraphs[0].Note == "" || plan.OwnerEmails.Total != 0 {
		t.Fatalf("view-only graph: %+v", plan)
	}
	c, _ = shareWorld(t, true, func(s *simfake.Server) {
		s.Put("g", "Hidden", shareGraphs, shareDmitry)
		s.Put("l1", "Mine", shareLayersForm, shareMe)
		s.Link("g", "l1")
	})
	if plan = mustPlan(t, c, shareOf("l1", shareAnn, SharePrivs{View: true})); len(plan.ParentGraphs) != 0 || !strings.Contains(plan.ParentGraphNote, "could not be read") {
		t.Fatalf("hidden graph: %+v", plan)
	}
}

func TestGraphSharePlanRefusals(t *testing.T) {
	c, f := shareWorld(t, true, ownGraph(2))
	ctx := context.Background()
	plan := mustPlan(t, c, shareOf("g", shareTeam, SharePrivs{View: true}))
	if plan.Grantee.Kind != "group" || !strings.Contains(plan.Refusal, "is a group") || plan.ConfirmToken != "" || !strings.Contains(plan.Next, "should not be made") {
		t.Fatalf("group: %+v", plan)
	}
	in := shareOf("g", shareTeam, SharePrivs{View: true})
	in.AllowGroup = true
	if plan = mustPlan(t, c, in); plan.Refusal != "" || plan.ConfirmToken == "" {
		t.Fatalf("allowed group: %+v", plan)
	}
	// A member who may not read the member list cannot tell a person from a group.
	f.Set(func(s *simfake.Server) { s.KB.NoViewUsers = true })
	if plan = mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{View: true})); plan.Grantee.Kind != "unknown" || !strings.Contains(plan.Refusal, "person or a group") {
		t.Fatalf("unknown kind: %+v", plan)
	}
	f.Set(func(s *simfake.Server) { s.Grant("a0", shareAnn, shareEdit) }) // a rule names the kind
	if plan = mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{Modify: true})); plan.Grantee.Kind != "user" || plan.Refusal != "" {
		t.Fatalf("kind from a rule: %+v", plan)
	}
	if plan = mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{View: true})); len(plan.Reduces) != 1 || plan.Reduces[0].ID != "a0" || !strings.Contains(plan.Refusal, "already holds more") {
		t.Fatalf("reduction: %+v", plan)
	}
	f.Set(func(s *simfake.Server) { s.KB.NoViewUsers = false })
	for name, in := range map[string]GraphShareInput{
		"no privileges": shareOf("g", shareAnn, SharePrivs{}),
		"no grantee":    shareOf("g", 0, SharePrivs{View: true}),
		"no root":       shareOf(" ", shareAnn, SharePrivs{View: true}),
		"plain actor":   shareOf("a0", shareAnn, SharePrivs{View: true}),
		"unknown user":  shareOf("g", 77, SharePrivs{View: true}),
		"unknown root":  shareOf("nope", shareAnn, SharePrivs{View: true}),
	} {
		if _, err := c.PlanGraphShare(ctx, in); err == nil {
			t.Errorf("%s: planned", name)
		}
	}
	// Somebody else's graph the caller may only view: sim-api would refuse the share.
	c, _ = shareWorld(t, true, func(s *simfake.Server) {
		s.Put("g", "Theirs", shareGraphs, shareDmitry)
		s.Grant("g", shareMe, shareView)
	})
	if plan = mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{View: true})); !strings.Contains(plan.Refusal, "may not modify the root") {
		t.Fatalf("view-only root: %+v", plan)
	}
	// A root the caller may not view at all is a failed read, and other profiles have no plan.
	c, _ = shareWorld(t, true, func(s *simfake.Server) { s.Put("g", "Hidden", shareGraphs, shareDmitry) })
	if _, err := c.PlanGraphShare(ctx, shareOf("g", shareAnn, SharePrivs{View: true})); err == nil || !strings.Contains(err.Error(), "accessDenied") {
		t.Fatalf("hidden root: %v", err)
	}
	read, err := New(Config{Origin: f.URL, Workspace: "ws", Profile: "read", APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := read.PlanGraphShare(ctx, shareOf("g", shareAnn, SharePrivs{View: true})); err == nil || f.Count("access_rule/actor/share") != 0 {
		t.Fatalf("read profile: %v", err)
	}
}

func TestGraphSharePlanIncompleteAndBounds(t *testing.T) {
	c, f := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(1200)(s) // three pages of 500
		s.Put("l2", "Broken", shareLayersForm, shareMe)
		s.Link("g", "l2")
		s.ACL.Unreadable["l2"] = true
	})
	plan := mustPlan(t, c, shareOf("g", shareAnn, SharePrivs{View: true}))
	if len(plan.Incomplete) != 1 || plan.Incomplete[0].ID != "l2" || !strings.Contains(plan.Refusal, "could not be read") || plan.ConfirmToken != "" {
		t.Fatalf("incomplete: %+v", plan.Incomplete)
	}
	if plan.NodeCount != 1200 || plan.Layers[0].Nodes != 1200 || f.Count("graph/layer/actors/list") != 3 || f.Count("graph/layer/skeleton/get") != 2 {
		t.Fatalf("paging: %d nodes, %d reads", plan.NodeCount, f.Count("graph/layer/actors/list"))
	}
	c, _ = shareWorld(t, true, ownGraph(maxShareObjects+1))
	if _, err := c.PlanGraphShare(context.Background(), shareOf("g", shareAnn, SharePrivs{View: true})); err == nil || !strings.Contains(err.Error(), "too many to forecast") {
		t.Fatalf("oversized graph: %v", err)
	}
}

func TestGraphShareToken(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	shareNow = func() time.Time { return now }
	t.Cleanup(func() { shareNow = time.Now })
	c, f := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(2)(s)
		s.Put("d", "Dmitry's", sharePlain, shareDmitry)
		s.Grant("d", shareMe, shareEdit)
		s.Place("l1", "d")
	})
	ctx := context.Background()
	in := shareOf("g", shareAnn, SharePrivs{View: true})
	first, err := c.planShare(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	token := first.Plan.ConfirmToken
	if exp, mac, ok := strings.Cut(token, "."); !ok || exp != "1800000600" || len(mac) != 64 || strings.Contains(token, "g") && strings.Contains(token, "Ann") {
		t.Fatalf("token %q", token)
	}
	again, _ := c.planShare(ctx, in)
	if again.Fingerprint != first.Fingerprint || checkShareToken(again.Key, token, again.Fingerprint) != "" {
		t.Fatalf("the same forecast refused its token: %s / %s", first.Fingerprint, again.Fingerprint)
	}
	for name, other := range map[string]GraphShareInput{
		"privs":   shareOf("g", shareAnn, SharePrivs{Modify: true}),
		"grantee": shareOf("g", shareDmitry, SharePrivs{View: true}),
		"root":    shareOf("l1", shareAnn, SharePrivs{View: true}),
	} {
		f2, err := c.planShare(ctx, other)
		if err != nil {
			t.Fatal(err)
		}
		if why := checkShareToken(f2.Key, token, f2.Fingerprint); !strings.Contains(why, "does not match") {
			t.Errorf("another %s accepted the token: %q", name, why)
		}
	}
	// One more actor of somebody else's on the layer: the forecast, and so the token, is stale.
	f.Set(func(s *simfake.Server) {
		s.Put("d2", "New", sharePlain, shareDmitry)
		s.Grant("d2", shareMe, shareEdit)
		s.Place("l1", "d2")
	})
	changed, _ := c.planShare(ctx, in)
	if why := checkShareToken(changed.Key, token, changed.Fingerprint); !strings.Contains(why, "does not match") {
		t.Fatalf("a changed graph accepted the token: %q", why)
	}
	// Another process of the same host and session (the AI Console relay starts one per tool
	// call) accepts the token; another credential, origin or workspace does not.
	same, err := New(Config{Origin: f.URL, Workspace: "ws", Profile: "console-full", Authorization: c.config.Authorization, ShareEmails: "ask"})
	if err != nil {
		t.Fatal(err)
	}
	if elsewhere, err := same.planShare(ctx, shareOf("g", shareAnn, SharePrivs{View: true})); err != nil || checkShareToken(elsewhere.Key, changed.Plan.ConfirmToken, elsewhere.Fingerprint) != "" || string(elsewhere.Key) != string(changed.Key) {
		t.Fatalf("a second process refused the token: %v", err)
	}
	for name, cfg := range map[string]Config{
		"credential": {Origin: f.URL, Workspace: "ws", Profile: "console-full", Authorization: c.config.Authorization + "x", ShareEmails: "ask"},
		"workspace":  {Origin: f.URL, Workspace: "other", Profile: "console-full", Authorization: c.config.Authorization, ShareEmails: "ask"},
		"origin":     {Origin: strings.Replace(f.URL, "127.0.0.1", "localhost", 1), Workspace: "ws", Profile: "console-full", Authorization: c.config.Authorization, ShareEmails: "ask"},
	} {
		other, err := New(cfg)
		if err != nil {
			t.Fatal(name, err)
		}
		key, err := other.shareKey(ctx)
		if err != nil || !strings.Contains(checkShareToken(key, changed.Plan.ConfirmToken, changed.Fingerprint), "does not match") {
			t.Errorf("another %s accepted the token (%v)", name, err)
		}
	}
	if strings.Contains(changed.Plan.ConfirmToken, c.config.Authorization) || strings.Contains(changed.Plan.ConfirmToken, string(changed.Key)) {
		t.Fatal("the token carries the credential or the key")
	}
	for bad, want := range map[string]string{"": "confirmToken required", "abc": "not one this server issued", "x.y": "not one this server issued", "1800000600." + strings.Repeat("0", 64): "does not match"} {
		if why := checkShareToken(first.Key, bad, first.Fingerprint); !strings.Contains(why, want) {
			t.Errorf("token %q: %q", bad, why)
		}
	}
	now = now.Add(shareTokenTTL + time.Second)
	if why := checkShareToken(first.Key, token, first.Fingerprint); !strings.Contains(why, "expired") {
		t.Fatalf("expired token: %q", why)
	}
}
