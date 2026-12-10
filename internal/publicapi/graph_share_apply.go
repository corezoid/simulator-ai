package publicapi

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Applying a planned graph share. The one share call on the root is what makes sim-api e-mail the
// owners of the actors inside, so it is written only for the forecast a plan showed: with no
// e-mail expected it runs, with any it is put to the person at the client and runs on their yes.
// No argument stands in for that answer; a client that cannot ask gets a refusal.

// ShareAnswer is what the person at the client said to the confirmation.
type ShareAnswer int

const (
	// ShareUnasked: the client cannot be asked (no elicitation, or the request failed).
	ShareUnasked ShareAnswer = iota
	ShareDeclined
	ShareAccepted
	// ShareTimedOut: the person was asked and did not answer in time.
	ShareTimedOut
)

// ShareAsk puts the confirmation to the person at the client.
type ShareAsk func(ctx context.Context, prompt string) ShareAnswer

// GraphShareApplyInput is a planned share and the token its plan returned.
type GraphShareApplyInput struct {
	GraphShareInput
	ConfirmToken string `json:"confirmToken,omitempty"`
}

// ShareCoverage is the grantee's access as read back after the write.
type ShareCoverage struct {
	Objects int `json:"objects"`
	Covered int `json:"covered"`
	// Partial hold view but less than asked: the cascade limits a share to the sharer's own
	// privileges on each object. NotCovered hold no view rule for the grantee.
	Partial         []ShareRef `json:"partial"`
	PartialCount    int        `json:"partialCount"`
	NotCovered      []ShareRef `json:"notCovered"`
	NotCoveredCount int        `json:"notCoveredCount"`
	// TimedOut: the wait ended with objects still not covered; the cascade may still be running.
	TimedOut bool `json:"timedOut"`
}

// GraphShareApplied is the outcome: Applied false means nothing was written and Refusal says why.
type GraphShareApplied struct {
	Applied bool   `json:"applied"`
	Refusal string `json:"refusal,omitempty"`
	// HumanConfirmation is accepted when the person confirmed the e-mails.
	HumanConfirmation string `json:"humanConfirmation,omitempty"`
	// Plan is the forecast the write was made for, or a fresh one after a refusal.
	Plan GraphSharePlan `json:"plan"`
	// ParentGraphsShared are the graphs of a layer root that got the grantee's view rule;
	// ParentGraphsFailed the ones whose write failed.
	ParentGraphsShared []string       `json:"parentGraphsShared,omitempty"`
	ParentGraphsFailed []ShareRef     `json:"parentGraphsFailed,omitempty"`
	Coverage           *ShareCoverage `json:"coverage,omitempty"`
	Next               string         `json:"next"`
}

// The read-back wait stays under the tool-call timeout of common MCP clients; tests shorten it.
var (
	shareWait = 20 * time.Second
	sharePoll = 2 * time.Second
	// shareCall is what one apply may take in all, the person's answer included: under the 60 s
	// tool-call timeout of common MCP clients. The read-back gets what is left of it, at least
	// shareMinWait for one reading.
	shareCall    = 55 * time.Second
	shareMinWait = 3 * time.Second
)

// promptOwnerCap bounds the owners a confirmation lists.
const promptOwnerCap = 15

func privsLabel(p SharePrivs) string {
	names := []string{"view"}
	if p.Modify {
		names = append(names, "modify")
	}
	if p.Remove {
		names = append(names, "remove")
	}
	return strings.Join(names, " + ")
}

// sharePrompt is the question shown to the person: what is shared with whom, who gets how many
// e-mails because of it, and what accepting does.
func sharePrompt(plan *GraphSharePlan) string {
	who := fmt.Sprintf("user %d", plan.Grantee.UserID)
	if plan.Grantee.Nick != "" {
		who = fmt.Sprintf("%s (%s %d)", plan.Grantee.Nick, plan.Grantee.Kind, plan.Grantee.UserID)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Share the %s %q (%s) and what is inside it with %s: %s?\n\n", plan.Root.Kind, plan.Root.Title, plan.Root.ID, who, privsLabel(plan.CascadePrivs))
	if plan.GranteeOwnsRoot && plan.CascadePrivs != plan.Privs {
		fmt.Fprintf(&b, "%s was asked for, but they own this %s, so Simulator gives them %s on everything in it.\n\n", privsLabel(plan.Privs), plan.Root.Kind, privsLabel(plan.CascadePrivs))
	}
	fmt.Fprintf(&b, "Simulator will send up to %d \"Access changed\" e-mail(s) to the owners of the objects in it. These e-mails cannot be switched off for this share:\n", plan.OwnerEmails.Total)
	for i, m := range plan.OwnerEmails.ByOwner {
		if i == promptOwnerCap {
			fmt.Fprintf(&b, "- and %d more owner(s)\n", len(plan.OwnerEmails.ByOwner)-promptOwnerCap)
			break
		}
		owner := fmt.Sprintf("user %d", m.OwnerID)
		switch {
		case m.Unknown:
			owner = "owner not determined"
		case m.Nick != "":
			owner = fmt.Sprintf("%s (user %d)", m.Nick, m.OwnerID)
		}
		fmt.Fprintf(&b, "- %s: %d e-mail(s)\n", owner, m.Count)
	}
	fmt.Fprintf(&b, "\n%d object(s) change in all. Tick the box and accept to share and send the e-mails; decline or cancel and nothing is changed.", plan.WouldChange)
	return b.String()
}

func shareNumbers(plan *GraphSharePlan) string {
	var parts []string
	for i, m := range plan.OwnerEmails.ByOwner {
		if i == promptOwnerCap {
			parts = append(parts, "…")
			break
		}
		switch {
		case m.Unknown:
			parts = append(parts, fmt.Sprintf("%d to owners not determined", m.Count))
		case m.Nick != "":
			parts = append(parts, fmt.Sprintf("%d to %s (user %d)", m.Count, m.Nick, m.OwnerID))
		default:
			parts = append(parts, fmt.Sprintf("%d to user %d", m.Count, m.OwnerID))
		}
	}
	return fmt.Sprintf("%d \"Access changed\" e-mail(s): %s", plan.OwnerEmails.Total, strings.Join(parts, ", "))
}

func shareRefused(f *shareForecast, why string) GraphShareApplied {
	plan := f.Plan
	plan.Next = shareNext(&plan)
	return GraphShareApplied{Refusal: why, Plan: plan, Next: "Nothing was changed. " + why}
}

// ApplyGraphShare makes a planned share: one access_rule/actor/share on the root, quiet and
// recursive, and for a layer root a view rule on its graph without a cascade. It plans again
// first and writes only for the forecast the token was issued for.
func (c *Client) ApplyGraphShare(ctx context.Context, in GraphShareApplyInput, ask ShareAsk) (GraphShareApplied, error) {
	started := time.Now()
	f, err := c.planShare(ctx, in.GraphShareInput)
	if err != nil {
		return GraphShareApplied{}, err
	}
	if f.Plan.Refusal != "" {
		return shareRefused(f, f.Plan.Refusal), nil
	}
	if why := checkShareToken(f.Key, in.ConfirmToken, f.Fingerprint); why != "" {
		return shareRefused(f, why+". This is a fresh plan: show it to the user, then apply with its confirmToken"), nil
	}
	out := GraphShareApplied{}
	if f.Plan.OwnerEmails.Total > 0 {
		answer := ask(ctx, sharePrompt(&f.Plan))
		if err := ctx.Err(); err != nil {
			// The call was cancelled or timed out while the person was asked: whatever they
			// answer afterwards, nothing is written.
			return GraphShareApplied{}, fmt.Errorf("the call ended while the user was being asked, nothing was changed: %w", err)
		}
		switch answer {
		case ShareAccepted:
		case ShareTimedOut:
			return shareRefused(f, "the user was asked to confirm the e-mails and did not answer in time. Tell the user the numbers and plan again when they are ready"), nil
		case ShareDeclined:
			return shareRefused(f, "the user was asked to confirm the e-mails and did not accept. Do not ask again or share by other means unless the user brings it up"), nil
		default:
			return shareRefused(f, "this share would send "+shareNumbers(&f.Plan)+", and this client cannot ask the user to confirm (no MCP elicitation). No argument replaces that confirmation: tell the user the numbers; the share has to be made by a person in the Simulator UI, or from a client that can confirm. access_rules_save on this root sends the same e-mails"), nil
		}
		// The person may have taken minutes. What they approved is the forecast in the prompt:
		// read the graph again and write only if it is still that forecast.
		again, err := c.planShare(ctx, in.GraphShareInput)
		if err != nil {
			return GraphShareApplied{}, fmt.Errorf("the graph could not be read again after the confirmation, nothing was changed: %w", err)
		}
		if again.Fingerprint != f.Fingerprint || again.Plan.Refusal != "" {
			return shareRefused(again, "the graph changed while the user was confirming, so the e-mails they approved are no longer the ones this share would send. This is a fresh plan: show it to the user, then apply with its confirmToken"), nil
		}
		f, out.HumanConfirmation = again, "accepted"
	}
	share := func(actorID string, privs map[string]bool, recursive bool) error {
		_, err := call[map[string]any, struct{}](ctx, c, "access_rule/actor/share", map[string]any{"accId": c.workspace(), "actorId": actorID, "isNotify": false, "isRecursive": recursive,
			"actions": []map[string]any{{"action": "create", "userId": in.UserID, "privs": privs}}})
		return err
	}
	// Sent once and never retried: a second request would queue a second cascade.
	root := &f.Snap.Objects[0]
	rootPrivs := withShareRule(root, in.UserID, f.Plan.CascadePrivs)
	if err := share(in.RootID, rootPrivs, true); err != nil {
		return GraphShareApplied{}, fmt.Errorf("the share of the root failed; it was sent once and is not retried, so read the root with access_rules_get before trying again: %w", err)
	}
	out.Applied, out.Plan = true, f.Plan
	out.Plan.ConfirmToken, out.Plan.ConfirmTokenExpiresIn, out.Plan.Next = "", 0, ""
	for i := range f.Snap.Objects {
		g := &f.Snap.Objects[i]
		if g.Kind != "parentGraph" {
			continue
		}
		// As the Simulator UI does after a layer share: what the grantee holds there, plus view.
		_, stored, _ := g.rule(in.UserID)
		privs := map[string]bool{"view": true}
		for name, on := range stored {
			if on {
				privs[name] = true
			}
		}
		if err := share(g.ID, privs, false); err != nil {
			out.ParentGraphsFailed = append(out.ParentGraphsFailed, ShareRef{ID: g.ID, Kind: "parentGraph", Reason: err.Error()})
			continue
		}
		out.ParentGraphsShared = append(out.ParentGraphsShared, g.ID)
	}
	wait := min(shareWait, max(shareMinWait, shareCall-time.Since(started)))
	out.Coverage, err = c.shareCoverage(ctx, in.GraphShareInput, f.Plan.CascadePrivs, wait)
	switch {
	case err != nil:
		out.Next = "The share was made (one call on the root), but reading it back failed: " + err.Error() + ". Do not send it again; graph_share_plan later shows alreadyShared."
	case out.Coverage.TimedOut:
		out.Next = "The share was made. The wait ended with objects still not covered: the cascade runs in the background and passes over actors you hold no access rule on. Do not send it again; graph_share_plan later shows how far it got (alreadyShared)."
	case out.Coverage.NotCoveredCount > 0:
		out.Next = "The share was made. The objects in coverage.notCovered hold no rule for the grantee at this reading: the cascade passes over what you may not view or hold no access rule of your own on, unless you own the workspace, in which case it may still be on its way. Do not send it again; tell the user, and graph_share_plan later shows what is shared (alreadyShared)."
	case out.Coverage.PartialCount > 0:
		out.Next = "The share was made. Objects in partial got less than asked: the cascade limits a share to your own privileges on each object."
	default:
		out.Next = "The share was made and every object read back is covered. Tell the user what plan.notCovered and plan.neverCovered leave out."
	}
	if len(out.ParentGraphsFailed) > 0 {
		out.Next += " The view rule on the layer's graph was not written (parentGraphsFailed): the grantee may not be able to open it."
	}
	return out, nil
}

// withShareRule is the privileges written for the grantee on the root: what the cascade carries,
// plus the sign/ds/execute already stored there, which a share would otherwise clear.
func withShareRule(o *shareObject, userID int64, want SharePrivs) map[string]bool {
	_, stored, _ := o.rule(userID)
	out := map[string]bool{"view": true}
	for name, on := range map[string]bool{"modify": want.Modify, "remove": want.Remove, "sign": stored["sign"], "ds": stored["ds"], "execute": stored["execute"]} {
		if on {
			out[name] = true
		}
	}
	return out
}

// readCoverage classifies one read of the graph by the grantee's rules; want is what the cascade
// carries.
func readCoverage(snap *shareSnapshot, userID int64, want SharePrivs) *ShareCoverage {
	cov := &ShareCoverage{Objects: len(snap.Objects), Partial: []ShareRef{}, NotCovered: []ShareRef{}}
	for i := range snap.Objects {
		o := &snap.Objects[i]
		ref := o.ShareRef
		have, _, ok := o.rule(userID)
		switch {
		case o.Denied:
			ref.Reason = "not readable by you: the cascade passes over it"
			cov.NotCovered = append(cov.NotCovered, ref)
		case !ok || !have.View:
			ref.Reason = "no view rule for the grantee: passed over (you hold no access rule on it), or not reached yet"
			cov.NotCovered = append(cov.NotCovered, ref)
		case want.exceeds(have):
			ref.Reason = "holds " + privsLabel(have) + ", less than asked"
			cov.Partial = append(cov.Partial, ref)
		default:
			cov.Covered++
		}
	}
	cov.NotCovered = append(cov.NotCovered, snap.Incomplete...)
	cov.PartialCount, cov.NotCoveredCount = len(cov.Partial), len(cov.NotCovered)
	if cov.PartialCount > shareListCap {
		cov.Partial = cov.Partial[:shareListCap]
	}
	if cov.NotCoveredCount > shareListCap {
		cov.NotCovered = cov.NotCovered[:shareListCap]
	}
	return cov
}

// shareCoverage reads the grantee's access back until every object the cascade can still reach
// holds a view rule, or the wait is over. Not waited for, because the cascade passes over them for
// good: an object the caller may not view, and one a known caller holds no rule of its own on (it
// is seen as public or through a group; a group's rule may still bring the share later). The
// cascade runs in the background and cannot be polled. The wait is a hard budget; on its end the
// last whole reading is returned with TimedOut.
func (c *Client) shareCoverage(ctx context.Context, in GraphShareInput, want SharePrivs, wait time.Duration) (*ShareCoverage, error) {
	readCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	last := &ShareCoverage{Partial: []ShareRef{}, NotCovered: []ShareRef{}, TimedOut: true}
	who := shareCaller{}
	if user, ok := c.credentialUser(); ok {
		who = shareCaller{SAID: user.SAID, Known: true}
	}
	reachable := func(o *shareObject) bool {
		if o.Denied {
			return false
		}
		for _, r := range o.Rules {
			if who.is(r.SaID, r.UserType) {
				return true
			}
		}
		return !who.Known
	}
	for {
		snap, err := c.collectShare(readCtx, in.RootID)
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case readCtx.Err() != nil:
			last.TimedOut = true
			return last, nil
		case err != nil:
			return nil, err
		}
		last = readCoverage(snap, in.UserID, want)
		waiting := len(snap.Incomplete)
		for i := range snap.Objects {
			o := &snap.Objects[i]
			if have, _, ok := o.rule(in.UserID); reachable(o) && (!ok || !have.View) {
				waiting++
			}
		}
		if waiting == 0 {
			return last, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-readCtx.Done():
			last.TimedOut = true
			return last, nil
		case <-time.After(sharePoll):
		}
	}
}

// NoShareAsk is the answer of a host that cannot put a question to a person.
func NoShareAsk(context.Context, string) ShareAnswer { return ShareUnasked }
