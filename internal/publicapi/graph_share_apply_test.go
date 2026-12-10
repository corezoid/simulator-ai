package publicapi

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/corezoid/simulator-ai/internal/simfake"
)

// asker answers every confirmation with answer and keeps the prompts; then runs before it answers.
type asker struct {
	answer  ShareAnswer
	prompts []string
	then    func()
}

func (a *asker) ask(_ context.Context, prompt string) ShareAnswer {
	a.prompts = append(a.prompts, prompt)
	if a.then != nil {
		a.then()
	}
	return a.answer
}

func fastShareWait(t *testing.T, wait time.Duration) {
	t.Helper()
	oldWait, oldPoll := shareWait, sharePoll
	shareWait, sharePoll = wait, time.Millisecond
	t.Cleanup(func() { shareWait, sharePoll = oldWait, oldPoll })
}

// apply plans the share and applies it with the plan's token.
func apply(t *testing.T, c *Client, in GraphShareInput, a *asker) GraphShareApplied {
	t.Helper()
	plan := mustPlan(t, c, in)
	out, err := c.ApplyGraphShare(context.Background(), GraphShareApplyInput{GraphShareInput: in, ConfirmToken: plan.ConfirmToken}, a.ask)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// foreignGraph is the caller's graph with two of the caller's actors and three of Dmitry's the
// caller may modify.
func foreignGraph(s *simfake.Server) {
	ownGraph(2)(s)
	for i := range 3 {
		id := fmt.Sprintf("d%d", i)
		s.Put(id, "Dmitry's", sharePlain, shareDmitry)
		s.Grant(id, shareMe, shareEdit)
		s.Place("l1", id)
	}
}

func TestGraphShareApplyWithoutEmails(t *testing.T) {
	fastShareWait(t, time.Second)
	c, f := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(3)(s)
		s.Grant("g", shareAnn, simfake.Privs{View: true, Sign: true}) // an approver of the graph actor
	})
	a := &asker{}
	out := apply(t, c, shareOf("g", shareAnn, SharePrivs{Modify: true}), a)
	if !out.Applied || out.Refusal != "" || out.HumanConfirmation != "" || len(a.prompts) != 0 || out.Plan.ConfirmToken != "" {
		t.Fatalf("apply: %+v", out)
	}
	shares := f.Shared()
	want := simfake.Share{Actor: "g", User: shareAnn, Privs: simfake.Privs{View: true, Modify: true, Sign: true}, Recursive: true}
	if len(shares) != 1 || shares[0] != want {
		t.Fatalf("shares: %+v", shares)
	}
	if cov := out.Coverage; cov == nil || cov.Objects != 5 || cov.Covered != 5 || cov.TimedOut || cov.NotCoveredCount != 0 {
		t.Fatalf("coverage: %+v", out.Coverage)
	}
	if got, _ := f.Rule("a2", shareAnn); got != (simfake.Privs{View: true, Modify: true}) || len(f.Mailed()) != 0 {
		t.Fatalf("cascade: %+v, mails %v", got, f.Mailed())
	}
	// Shared as asked already: a second apply writes the root again and changes nothing.
	if out = apply(t, c, shareOf("g", shareAnn, SharePrivs{Modify: true}), a); !out.Applied || out.Plan.WouldChange != 0 || len(f.Mailed()) != 0 {
		t.Fatalf("repeat: %+v", out)
	}
}

func TestGraphShareApplyRefusesWithoutWriting(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	shareNow = func() time.Time { return now }
	t.Cleanup(func() { shareNow = time.Now })
	c, f := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(2)(s)
		s.Put("l2", "Broken", shareLayersForm, shareMe)
		s.Put("theirs", "Their graph", shareGraphs, shareDmitry)
		s.Grant("theirs", shareMe, shareView)
	})
	ctx := context.Background()
	in := shareOf("g", shareAnn, SharePrivs{View: true})
	token := mustPlan(t, c, in).ConfirmToken
	a := &asker{answer: ShareAccepted}
	refused := func(name string, in GraphShareApplyInput, want string) GraphShareApplied {
		t.Helper()
		out, err := c.ApplyGraphShare(ctx, in, a.ask)
		if err != nil || out.Applied || !strings.Contains(out.Refusal, want) || !strings.HasPrefix(out.Next, "Nothing was changed.") || out.Coverage != nil {
			t.Fatalf("%s: %+v, %v", name, out, err)
		}
		if n := f.Count("access_rule/actor/share"); n != 0 || len(a.prompts) != 0 {
			t.Fatalf("%s: %d writes, %d prompts", name, n, len(a.prompts))
		}
		return out
	}
	if out := refused("no token", GraphShareApplyInput{GraphShareInput: in}, "confirmToken required"); out.Plan.ConfirmToken == "" {
		t.Fatal("a token refusal returns a fresh plan with its token")
	}
	refused("foreign token", GraphShareApplyInput{GraphShareInput: in, ConfirmToken: "1." + strings.Repeat("a", 64)}, "expired")
	refused("other privileges", GraphShareApplyInput{GraphShareInput: shareOf("g", shareAnn, SharePrivs{Remove: true}), ConfirmToken: token}, "does not match")
	refused("other grantee", GraphShareApplyInput{GraphShareInput: shareOf("g", shareDmitry, SharePrivs{View: true}), ConfirmToken: token}, "does not match")
	group := shareOf("g", shareTeam, SharePrivs{View: true})
	if out := refused("group", GraphShareApplyInput{GraphShareInput: group, ConfirmToken: token}, "is a group"); out.Plan.ConfirmToken != "" {
		t.Fatal("a refused plan carries no token")
	}
	refused("view-only root", GraphShareApplyInput{GraphShareInput: shareOf("theirs", shareAnn, SharePrivs{View: true}), ConfirmToken: token}, "may not modify the root")
	// The graph changes after the plan: its token no longer matches.
	f.Set(func(s *simfake.Server) {
		s.Put("new", "New", sharePlain, shareMe)
		s.Place("l1", "new")
	})
	refused("changed graph", GraphShareApplyInput{GraphShareInput: in, ConfirmToken: token}, "does not match")
	token = mustPlan(t, c, in).ConfirmToken
	f.Set(func(s *simfake.Server) { s.Grant("a0", shareAnn, shareEdit) })
	refused("reduction", GraphShareApplyInput{GraphShareInput: in, ConfirmToken: token}, "already holds more")
	f.Set(func(s *simfake.Server) {
		s.Grant("a0", shareAnn, simfake.Privs{})
		s.Link("g", "l2")
		s.ACL.Unreadable["l2"] = true
	})
	refused("incomplete", GraphShareApplyInput{GraphShareInput: in, ConfirmToken: token}, "could not be read")
	f.Set(func(s *simfake.Server) { delete(s.ACL.Unreadable, "l2") })
	token = mustPlan(t, c, in).ConfirmToken
	now = now.Add(shareTokenTTL + time.Second)
	refused("expired", GraphShareApplyInput{GraphShareInput: in, ConfirmToken: token}, "expired")
	if _, err := c.ApplyGraphShare(ctx, GraphShareApplyInput{GraphShareInput: shareOf("g", shareAnn, SharePrivs{}), ConfirmToken: token}, a.ask); err == nil || f.Count("access_rule/actor/share") != 0 {
		t.Fatalf("no privileges: %v", err)
	}
}

func TestGraphShareApplyAsksBeforeEmails(t *testing.T) {
	fastShareWait(t, time.Second)
	in := shareOf("g", shareAnn, SharePrivs{View: true})
	for name, answer := range map[string]ShareAnswer{"cannot ask": ShareUnasked, "declined": ShareDeclined} {
		c, f := shareWorld(t, true, foreignGraph)
		a := &asker{answer: answer}
		out := apply(t, c, in, a)
		if out.Applied || len(a.prompts) != 1 || f.Count("access_rule/actor/share") != 0 || len(f.Mailed()) != 0 || out.Plan.OwnerEmails.Total != 3 {
			t.Fatalf("%s: %+v", name, out)
		}
		want := "did not accept"
		if answer == ShareUnasked {
			want = "3 \"Access changed\" e-mail(s): 3 to Dmitry (user 2), and this client cannot ask the user to confirm"
		}
		if !strings.Contains(out.Refusal, want) {
			t.Fatalf("%s: %s", name, out.Refusal)
		}
	}
	c, f := shareWorld(t, true, foreignGraph)
	a := &asker{answer: ShareAccepted}
	out := apply(t, c, in, a)
	if !out.Applied || out.HumanConfirmation != "accepted" || len(a.prompts) != 1 || f.Count("access_rule/actor/share") != 1 {
		t.Fatalf("accepted: %+v", out)
	}
	prompt := a.prompts[0]
	for _, part := range []string{`Share the graph "Plan" (g) and what is inside it with Ann (user 3): view?`, `up to 3 "Access changed" e-mail(s)`, "cannot be switched off", "- Dmitry (user 2): 3 e-mail(s)", "7 object(s) change in all", "decline or cancel and nothing is changed"} {
		if !strings.Contains(prompt, part) {
			t.Errorf("prompt lacks %q:\n%s", part, prompt)
		}
	}
	// The forecast held: exactly the e-mails the person approved were sent.
	if mailed := f.Mailed(); len(mailed) != 1 || mailed[shareDmitry] != out.Plan.OwnerEmails.Total || out.Coverage.Covered != 7 {
		t.Fatalf("mails %v, forecast %d, coverage %+v", mailed, out.Plan.OwnerEmails.Total, out.Coverage)
	}
	// An actor of Dmitry's lands on the layer while the person reads the prompt: no write.
	c, f = shareWorld(t, true, foreignGraph)
	a = &asker{answer: ShareAccepted, then: func() {
		f.Set(func(s *simfake.Server) {
			s.Put("late", "Late", sharePlain, shareDmitry)
			s.Grant("late", shareMe, shareEdit)
			s.Place("l1", "late")
		})
	}}
	out = apply(t, c, in, a)
	if out.Applied || !strings.Contains(out.Refusal, "changed while the user was confirming") || f.Count("access_rule/actor/share") != 0 || out.Plan.OwnerEmails.Total != 4 || out.Plan.ConfirmToken == "" {
		t.Fatalf("changed during the prompt: %+v", out)
	}
}

func TestGraphShareApplyLayerRoot(t *testing.T) {
	fastShareWait(t, time.Second)
	c, f := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(2)(s)
		s.Put("l9", "Other layer", shareLayersForm, shareMe)
		s.Link("g", "l9")
		s.Put("x", "Elsewhere", sharePlain, shareMe)
		s.Place("l9", "x")
		s.Grant("g", shareAnn, simfake.Privs{Sign: true})
	})
	out := apply(t, c, shareOf("l1", shareAnn, SharePrivs{Modify: true}), &asker{})
	shares := f.Shared()
	want := []simfake.Share{{Actor: "l1", User: shareAnn, Privs: shareEdit, Recursive: true}, {Actor: "g", User: shareAnn, Privs: simfake.Privs{View: true, Sign: true}}}
	if !out.Applied || fmt.Sprint(shares) != fmt.Sprint(want) || fmt.Sprint(out.ParentGraphsShared) != "[g]" || out.Coverage.Covered != 3 {
		t.Fatalf("layer share: %+v\n%+v", shares, out)
	}
	// The graph's view rule did not cascade: the other layer and its actor stay closed.
	if _, ok := f.Rule("l9", shareAnn); ok {
		t.Fatal("the graph's view rule cascaded")
	}
	if _, ok := f.Rule("x", shareAnn); ok {
		t.Fatal("the graph's view rule cascaded")
	}
}

func TestGraphShareApplyReadBack(t *testing.T) {
	fastShareWait(t, 150*time.Millisecond)
	seed := func(lag int) func(*simfake.Server) {
		return func(s *simfake.Server) {
			ownGraph(2)(s)
			s.Put("d", "Dmitry's", sharePlain, shareDmitry)
			s.Grant("d", shareMe, shareView) // view only: a modify share is limited to view there
			s.Place("l1", "d")
			s.ACL.Lag = lag
		}
	}
	in := shareOf("g", shareAnn, SharePrivs{Modify: true})
	// The cascade lands a few requests later: the read-back waits for it.
	c, f := shareWorld(t, true, seed(12))
	out := apply(t, c, in, &asker{answer: ShareAccepted})
	if cov := out.Coverage; !out.Applied || cov.TimedOut || cov.Covered != 4 || cov.PartialCount != 1 || cov.Partial[0].ID != "d" || !strings.Contains(out.Next, "less than asked") {
		t.Fatalf("late cascade: %+v / %+v", out, out.Coverage)
	}
	if f.Count("access_rule/actor/share") != 1 {
		t.Fatal("the share was sent more than once")
	}
	// The cascade never lands: the wait ends, the share is reported as made and not repeated.
	c, f = shareWorld(t, true, seed(-1))
	out = apply(t, c, in, &asker{answer: ShareAccepted})
	if cov := out.Coverage; !out.Applied || !cov.TimedOut || cov.Covered != 1 || cov.NotCoveredCount != 4 || !strings.Contains(out.Next, "Do not send it again") {
		t.Fatalf("stuck cascade: %+v / %+v", out, out.Coverage)
	}
	if f.Count("access_rule/actor/share") != 1 {
		t.Fatal("the share was sent more than once")
	}
}

func TestGraphShareApplyRecovery(t *testing.T) {
	fastShareWait(t, time.Second)
	ctx := context.Background()
	in := shareOf("g", shareAnn, SharePrivs{View: true})
	// The answer to the one write is lost: an error that says so, no retry; the write landed, and
	// a new plan shows it as already shared.
	c, f := shareWorld(t, true, ownGraph(2))
	token := mustPlan(t, c, in).ConfirmToken
	f.Set(func(s *simfake.Server) {
		s.Hook = func(_ int, method string) simfake.Fault {
			if method == "access_rule/actor/share" {
				return simfake.Lose
			}
			return simfake.Answer
		}
	})
	_, err := c.ApplyGraphShare(ctx, GraphShareApplyInput{GraphShareInput: in, ConfirmToken: token}, NoShareAsk)
	if err == nil || !strings.Contains(err.Error(), "sent once and is not retried") || f.Count("access_rule/actor/share") != 1 {
		t.Fatalf("lost answer: %v, %d writes", err, f.Count("access_rule/actor/share"))
	}
	f.Set(func(s *simfake.Server) { s.Hook = nil })
	if plan := mustPlan(t, c, in); plan.WouldChange != 0 || plan.AlreadyShared != 4 {
		t.Fatalf("after the lost answer: %+v", plan)
	}
	// sim-api refuses the write (the caller lost modify between the plan and the write).
	c, f = shareWorld(t, true, ownGraph(2))
	token = mustPlan(t, c, in).ConfirmToken
	f.Set(func(s *simfake.Server) {
		s.Hook = func(_ int, method string) simfake.Fault {
			if method == "access_rule/actor/share" {
				s.Grant("g", shareMe, shareView)
			}
			return simfake.Answer
		}
	})
	if _, err = c.ApplyGraphShare(ctx, GraphShareApplyInput{GraphShareInput: in, ConfirmToken: token}, NoShareAsk); err == nil || !strings.Contains(err.Error(), "accessDenied") {
		t.Fatalf("denied write: %v", err)
	}
	if _, ok := f.Rule("a0", shareAnn); ok || len(f.Shared()) != 0 {
		t.Fatal("a refused write changed access")
	}
	// A layer's graph the caller may modify no more: the layer is shared, the failure is reported.
	c, f = shareWorld(t, true, ownGraph(1))
	layer := shareOf("l1", shareAnn, SharePrivs{View: true})
	token = mustPlan(t, c, layer).ConfirmToken
	f.Set(func(s *simfake.Server) {
		s.Hook = func(n int, method string) simfake.Fault {
			if method == "access_rule/actor/share" && len(s.ACL.Shares) == 1 {
				s.Grant("g", shareMe, shareView)
			}
			return simfake.Answer
		}
	})
	out, err := c.ApplyGraphShare(ctx, GraphShareApplyInput{GraphShareInput: layer, ConfirmToken: token}, NoShareAsk)
	if err != nil || !out.Applied || len(out.ParentGraphsFailed) != 1 || out.ParentGraphsFailed[0].ID != "g" || !strings.Contains(out.Next, "parentGraphsFailed") {
		t.Fatalf("parent graph failure: %+v, %v", out, err)
	}
	// A read-only profile has no apply.
	read, err := New(Config{Origin: f.URL, Workspace: "ws", Profile: "read", APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = read.ApplyGraphShare(ctx, GraphShareApplyInput{GraphShareInput: in, ConfirmToken: token}, NoShareAsk); err == nil || len(f.Shared()) != 1 {
		t.Fatalf("read profile: %v", err)
	}
}
