package publicapi

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/corezoid/simulator-ai/internal/simfake"
)

// A token holds in another process of the same host session: the AI Console relay starts a fresh
// process for every tool call.
func TestGraphShareApplyInAnotherProcess(t *testing.T) {
	fastShareWait(t, time.Second)
	c, f := shareWorld(t, true, ownGraph(2))
	in := shareOf("g", shareAnn, SharePrivs{View: true})
	token := mustPlan(t, c, in).ConfirmToken
	second, err := New(Config{Origin: f.URL, Workspace: "ws", Profile: "console-full", Authorization: c.config.Authorization})
	if err != nil {
		t.Fatal(err)
	}
	out, err := second.ApplyGraphShare(context.Background(), GraphShareApplyInput{GraphShareInput: in, ConfirmToken: token}, NoShareAsk)
	if err != nil || !out.Applied || f.Count("access_rule/actor/share") != 1 {
		t.Fatalf("second process: %+v, %v", out, err)
	}
	// Another credential on the same graph is not let in by it.
	c, f = shareWorld(t, true, ownGraph(2))
	token = mustPlan(t, c, in).ConfirmToken
	other, err := New(Config{Origin: f.URL, Workspace: "ws", Profile: "console-full", Authorization: "Simulator other-run", ShareEmails: "ask"})
	if err != nil {
		t.Fatal(err)
	}
	out, err = other.ApplyGraphShare(context.Background(), GraphShareApplyInput{GraphShareInput: in, ConfirmToken: token}, NoShareAsk)
	if err != nil || out.Applied || !strings.Contains(out.Refusal, "does not match") || f.Count("access_rule/actor/share") != 0 {
		t.Fatalf("another credential: %+v, %v", out, err)
	}
}

func TestGraphShareApplyGroupAndOwnerOfRoot(t *testing.T) {
	fastShareWait(t, time.Second)
	c, f := shareWorld(t, true, ownGraph(2))
	in := shareOf("g", shareTeam, SharePrivs{View: true})
	in.AllowGroup = true
	out := apply(t, c, in, &asker{})
	if shares := f.Shared(); !out.Applied || len(shares) != 1 || shares[0].User != shareTeam || out.Plan.Grantee.Kind != "group" || out.Coverage.Covered != 4 {
		t.Fatalf("group share: %+v / %+v", out, f.Shared())
	}
	// The grantee owns the root: everything is carried below, the owners are asked about that,
	// and the root is written whole.
	c, f = shareWorld(t, true, func(s *simfake.Server) {
		s.Put("g", "Ann's", shareGraphs, shareAnn)
		s.Grant("g", shareMe, simfake.Full)
		dmitrysLayer(3, simfake.Full)(s)
	})
	a := &asker{answer: ShareAccepted}
	out = apply(t, c, shareOf("g", shareAnn, SharePrivs{View: true}), a)
	shares := f.Shared()
	if !out.Applied || len(a.prompts) != 1 || len(shares) != 1 || shares[0].Privs != simfake.Full || f.Mailed()[shareDmitry] != 4 || out.Plan.OwnerEmails.Total != 4 {
		t.Fatalf("owner of the root: %+v / %+v / %v", out, shares, f.Mailed())
	}
	if p := a.prompts[0]; !strings.Contains(p, "with Ann (user 3): view + modify + remove?") || !strings.Contains(p, "view was asked for, but they own this graph") {
		t.Fatalf("prompt:\n%s", p)
	}
	if got, _ := f.Rule("d0", shareAnn); got != simfake.Full || out.Coverage.Covered != 5 || out.Coverage.PartialCount != 0 {
		t.Fatalf("cascade: %+v, coverage %+v", got, out.Coverage)
	}
}

// With an API key nobody is the caller, so even the caller's own graph needs the person's yes;
// a workspace owner's share of somebody else's graph is forecast as it lands.
func TestGraphShareApplyUnknownCallerAndWorkspaceOwner(t *testing.T) {
	fastShareWait(t, time.Second)
	in := shareOf("g", shareAnn, SharePrivs{View: true})
	c, f := shareWorld(t, false, ownGraph(2))
	a := &asker{}
	out := apply(t, c, in, a)
	if out.Applied || len(a.prompts) != 1 || !strings.Contains(out.Refusal, "4 \"Access changed\" e-mail(s): 4 to Me (user 1)") || f.Count("access_rule/actor/share") != 0 {
		t.Fatalf("API key, cannot ask: %+v", out)
	}
	a = &asker{answer: ShareAccepted}
	if out = apply(t, c, in, a); !out.Applied || out.HumanConfirmation != "accepted" || f.Count("access_rule/actor/share") != 1 || len(f.Mailed()) != 0 {
		t.Fatalf("API key, accepted: %+v", out)
	}
	c, f = shareWorld(t, true, func(s *simfake.Server) {
		s.ACL.WorkspaceOwner = true
		s.Put("g", "Dmitry's graph", shareGraphs, shareDmitry)
		s.Put("l1", "Main", shareLayersForm, shareDmitry)
		s.Link("g", "l1")
		for i := range 3 {
			id := fmt.Sprintf("d%d", i)
			s.Put(id, "Dmitry's", sharePlain, shareDmitry)
			s.Place("l1", id)
		}
	})
	a = &asker{answer: ShareAccepted}
	out = apply(t, c, in, a)
	if !out.Applied || out.Plan.OwnerEmails.Total != 5 || f.Mailed()[shareDmitry] != 5 || out.Coverage.Covered != 5 || out.Coverage.TimedOut {
		t.Fatalf("workspace owner: %+v, sent %v", out, f.Mailed())
	}
}

// An answer that comes too late, or after the call itself ended, writes nothing.
func TestGraphShareApplyLateAnswer(t *testing.T) {
	fastShareWait(t, time.Second)
	in := shareOf("g", shareAnn, SharePrivs{View: true})
	c, f := shareWorld(t, true, foreignGraph)
	out := apply(t, c, in, &asker{answer: ShareTimedOut})
	if out.Applied || !strings.Contains(out.Refusal, "did not answer in time") || f.Count("access_rule/actor/share") != 0 {
		t.Fatalf("no answer: %+v", out)
	}
	token := mustPlan(t, c, in).ConfirmToken
	ctx, cancel := context.WithCancel(context.Background())
	a := &asker{answer: ShareAccepted, then: cancel} // the client gave up; the person accepts afterwards
	_, err := c.ApplyGraphShare(ctx, GraphShareApplyInput{GraphShareInput: in, ConfirmToken: token}, a.ask)
	if err == nil || !strings.Contains(err.Error(), "nothing was changed") || f.Count("access_rule/actor/share") != 0 || len(f.Mailed()) != 0 {
		t.Fatalf("accept after the call ended: %v, %d writes", err, f.Count("access_rule/actor/share"))
	}
}

// An actor the caller may not view is passed over for good: the read-back reports it and does not
// wait for it.
func TestGraphShareApplyDoesNotWaitForDenied(t *testing.T) {
	fastShareWait(t, 10*time.Second)
	c, f := shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(2)(s)
		s.Put("secret", "Hidden", sharePlain, shareDmitry)
		s.Place("l1", "secret")
	})
	started := time.Now()
	out := apply(t, c, shareOf("g", shareAnn, SharePrivs{View: true}), &asker{answer: ShareAccepted})
	cov := out.Coverage
	if !out.Applied || cov.TimedOut || cov.Covered != 4 || cov.NotCoveredCount != 1 || cov.NotCovered[0].ID != "secret" || !strings.Contains(out.Next, "coverage.notCovered") {
		t.Fatalf("denied node: %+v / %+v", out, cov)
	}
	if took := time.Since(started); took > 3*time.Second {
		t.Fatalf("the read-back waited %s for an actor that is never covered", took)
	}
	if _, ok := f.Rule("secret", shareAnn); ok || len(f.Mailed()) != 0 {
		t.Fatal("the hidden actor was shared or its owner mailed")
	}
	// Viewable by everybody, with no rule of the caller's: passed over too, and not waited for.
	c, _ = shareWorld(t, true, func(s *simfake.Server) {
		ownGraph(2)(s)
		s.Put("open", "Public", sharePlain, shareDmitry)
		s.ACL.Public["open"] = true
		s.Place("l1", "open")
	})
	started = time.Now()
	out = apply(t, c, shareOf("g", shareAnn, SharePrivs{View: true}), &asker{answer: ShareAccepted})
	if cov = out.Coverage; !out.Applied || cov.TimedOut || cov.Covered != 4 || cov.NotCoveredCount != 1 || cov.NotCovered[0].ID != "open" || time.Since(started) > 3*time.Second {
		t.Fatalf("public node: %+v / %+v after %s", out, cov, time.Since(started))
	}
}

// The person's answer and the read-back share one budget: after a slow answer the read-back is
// cut short and says so.
func TestGraphShareApplyReadBackBudget(t *testing.T) {
	fastShareWait(t, 10*time.Second)
	oldCall, oldMin := shareCall, shareMinWait
	shareCall, shareMinWait = 200*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { shareCall, shareMinWait = oldCall, oldMin })
	c, f := shareWorld(t, true, func(s *simfake.Server) {
		foreignGraph(s)
		s.ACL.Lag = -1 // the cascade does not land while the call lasts
	})
	a := &asker{answer: ShareAccepted, then: func() { time.Sleep(250 * time.Millisecond) }}
	started := time.Now()
	out := apply(t, c, shareOf("g", shareAnn, SharePrivs{View: true}), a)
	if !out.Applied || !out.Coverage.TimedOut || !strings.Contains(out.Next, "Do not send it again") || f.Count("access_rule/actor/share") != 1 {
		t.Fatalf("short read-back: %+v / %+v", out, out.Coverage)
	}
	if took := time.Since(started); took > 3*time.Second {
		t.Fatalf("the read-back took its whole wait after a slow answer: %s", took)
	}
}
