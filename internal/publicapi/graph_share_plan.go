package publicapi

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// shareCaller is whose credential plans the share: the SuperAdmin id a Simulator JWT names. The
// server authenticates every call with the same token, so the owner it reports with that id is the
// caller; with any other credential nobody is.
type shareCaller struct {
	SAID  int64
	Known bool
}

func (who shareCaller) is(saID int64, kind string) bool {
	return who.Known && saID > 0 && saID == who.SAID && (kind == "" || kind == "user")
}

// shareForecast is a plan with the snapshot it was made from and the fingerprint the confirm token
// signs.
type shareForecast struct {
	Plan        GraphSharePlan
	Snap        *shareSnapshot
	Fingerprint string
	// Key signs the confirm token; it is derived from the credential and never returned.
	Key []byte
}

func normalizeShare(in GraphShareInput) (GraphShareInput, error) {
	if !validID(in.RootID) || in.UserID < 1 {
		return in, errors.New("rootId (a Graphs actor or a layer) and userId (from users_search) required")
	}
	if in.Privs == (SharePrivs{}) {
		return in, errors.New("privs grants nothing: a graph share only grants view, modify or remove")
	}
	in.Privs.View = true // implied by any other privilege
	return in, nil
}

// shareGrantee reads who the grantee is. A member who may not read the member list gets kind
// unknown, which is treated as a group; the access rules read later may still name the kind.
func (c *Client) shareGrantee(ctx context.Context, userID int64) (ShareGrantee, error) {
	g := ShareGrantee{UserID: userID, Kind: "unknown"}
	u, err := call[map[string]any, struct {
		Nick string `json:"nick"`
		Type string `json:"type"`
	}](ctx, c, "user/get", map[string]any{"accId": c.workspace(), "userId": userID})
	var api *APIError
	if errors.As(err, &api) && api.Reason == "accessDenied" {
		return g, nil
	}
	if err != nil {
		return g, fmt.Errorf("userId %d could not be read (use the id users_search returns): %w", userID, err)
	}
	g.Nick = u.Nick
	if u.Type == "user" || u.Type == "group" || u.Type == "api" {
		g.Kind = u.Type
	}
	return g, nil
}

// shareVerdict is the forecast for one object.
type shareVerdict struct {
	// Changes: the grantee's rule is, or may be, rewritten, which is what e-mails the owner.
	Changes bool
	// Reduces: the grantee holds a privilege here the share does not ask for.
	Reduces bool
}

// forecastObject says what the share does to the grantee's rule on one object; carried is what the
// cascade carries (the request, or everything when the grantee keeps the root). The root is written
// as sent. Below it the worker (control-tasks task_access_rules) limits view/modify/remove to the
// rules the sharer holds on the object, keeps the object's keeper whole and leaves sign/ds/execute
// as stored; an upsert equal to the stored row rewrites nothing and mails nobody.
//
// What the worker writes lies between carried limited to the caller's own rule (other rules of
// the caller's, through a group or the template, can only add) and carried limited to the caller's
// effective privileges (which no rule exceeds). A rule counts as unchanged only when both bounds
// equal it. A workspace owner is not limited at all, and no public read says who is one: such a
// caller holds view and modify everywhere but remove only by a rule, so when remove is carried
// and the caller lacks it the upper bound proves nothing and the object counts as a change.
//
// A reduction is flagged when the grantee holds more than the upper bound; for a workspace owner
// that can name an object that would not be lowered.
//
// group: the grantee is a group, or of unknown kind. sim-api stores an empty reaction order for a
// group's rule and the worker writes none, so the worker rewrites a group's existing rule below
// the root even when its privileges stay; sim-api's own completion then mails nobody, a
// completion through pong would. Such a rule counts as a change.
func forecastObject(o *shareObject, userID int64, carried SharePrivs, who shareCaller, root, group bool) shareVerdict {
	if o.Denied {
		return shareVerdict{Changes: true}
	}
	have, _, ok := o.rule(userID)
	if o.keeper() == userID {
		// The grantee keeps the object: the worker writes everything or passes it over.
		return shareVerdict{Changes: !ok || have != fullShare}
	}
	if group && ok && !root {
		return shareVerdict{Changes: true, Reduces: have.exceeds(carried.and(o.Caller))}
	}
	if root {
		return shareVerdict{Changes: !ok || have != carried, Reduces: ok && have.exceeds(carried)}
	}
	most, least := carried.and(o.Caller), SharePrivs{}
	for _, r := range o.Rules {
		if who.is(r.SaID, r.UserType) {
			least = carried.and(sharePrivsOf(r.Privs))
		}
	}
	settled := least == most && !(carried.Remove && !o.Caller.Remove)
	return shareVerdict{Changes: !ok || !settled || have != most, Reduces: ok && have.exceeds(most)}
}

// planParents decides, for a layer root, which Graphs actors above it get a view rule for the
// grantee, as the Simulator UI adds one after a layer share (without a cascade). Such a graph
// joins the objects that change.
func planParents(f *shareForecast, in GraphShareInput) {
	plan, snap := &f.Plan, f.Snap
	for i := range snap.Parents {
		p := &snap.Parents[i]
		have, _, _ := p.rule(in.UserID)
		parent := ShareParent{ID: p.ID, Title: p.Title, GranteeView: have.View}
		switch {
		case have.View:
		case !p.Caller.Modify:
			parent.Note = "the grantee has no view on this graph and you may not modify it: ask its owner to share it, or the grantee cannot open the layer from the graph"
		default:
			parent.Grant = true
			snap.Objects = append(snap.Objects, *p)
		}
		plan.ParentGraphs = append(plan.ParentGraphs, parent)
	}
	switch {
	case snap.Kind != "layer" || len(snap.Parents) > 0:
	case snap.DeniedAbove > 0:
		plan.ParentGraphNote = "the layer's graph could not be read (a hierarchy neighbour you may not view): whether the grantee can open it is unknown"
	default:
		plan.ParentGraphNote = "no Graphs actor is linked to this layer"
	}
}

// forecastShare turns one read of the graph into the plan: counts, owner e-mails, what the share
// misses and why an apply would refuse it.
func forecastShare(snap *shareSnapshot, in GraphShareInput, grantee ShareGrantee, who shareCaller) *shareForecast {
	f := &shareForecast{Snap: snap}
	plan := &f.Plan
	*plan = GraphSharePlan{Root: snap.Objects[0].ShareRef, Grantee: grantee, Privs: in.Privs, CallerKnown: who.Known, Layers: snap.Layers,
		NeverCovered: shareNeverCovered, Incomplete: snap.Incomplete, NotCoveredCount: len(snap.NotCovered), NotCovered: snap.NotCovered}
	if plan.Layers == nil {
		plan.Layers = []ShareLayer{}
	}
	// sim-api keeps the root's keeper whole and queues the cascade with that rule, not the request.
	plan.CascadePrivs = in.Privs
	if snap.Objects[0].keeper() == in.UserID {
		plan.CascadePrivs, plan.GranteeOwnsRoot = fullShare, true
	}
	planParents(f, in)
	byOwner, unknown := map[int64]*ShareOwnerMails{}, &ShareOwnerMails{Unknown: true}
	// ownersServed: some actor of this read came with an owner, so the owner data asked for is
	// served and an actor without one has none.
	ownersServed := false
	for i := range snap.Objects {
		o := &snap.Objects[i]
		ownersServed = ownersServed || o.Owner != nil
		// A grantee whose kind user/get did not give may be named by a rule on it.
		for _, r := range o.Rules {
			if plan.Grantee.Kind == "unknown" && r.UserID == in.UserID && (r.UserType == "user" || r.UserType == "group" || r.UserType == "api") {
				plan.Grantee.Kind, plan.Grantee.Nick = r.UserType, r.Name
			}
		}
	}
	group := plan.Grantee.Kind == "group" || plan.Grantee.Kind == "unknown"
	for i := range snap.Objects {
		o := &snap.Objects[i]
		if o.Kind == "node" {
			plan.NodeCount++
		}
		v := forecastObject(o, in.UserID, plan.CascadePrivs, who, i == 0, group)
		if o.Kind == "parentGraph" {
			v = shareVerdict{Changes: true} // listed only when a view rule is added
		}
		if v.Reduces {
			plan.Reduces = append(plan.Reduces, o.ShareRef)
		}
		if !v.Changes {
			plan.AlreadyShared++
			continue
		}
		plan.WouldChange++
		if o.Owner == nil && o.Answered && ownersServed {
			continue // read in full and without an owner: sim-api mails nobody (email.go ownerEmail)
		}
		bucket := unknown
		if o.Owner != nil && o.Owner.ID > 0 {
			if who.is(o.Owner.SaID, o.Owner.Type) {
				continue // the caller's own actor: sim-api mails no owner
			}
			if byOwner[o.Owner.ID] == nil {
				byOwner[o.Owner.ID] = &ShareOwnerMails{OwnerID: o.Owner.ID, Nick: o.Owner.Nick}
			}
			bucket = byOwner[o.Owner.ID]
		}
		bucket.Count++
	}
	plan.ObjectCount = len(snap.Objects)
	plan.OwnerEmails = ShareMails{ByOwner: []ShareOwnerMails{}}
	for _, m := range byOwner {
		plan.OwnerEmails.ByOwner = append(plan.OwnerEmails.ByOwner, *m)
	}
	if unknown.Count > 0 {
		plan.OwnerEmails.ByOwner = append(plan.OwnerEmails.ByOwner, *unknown)
	}
	sort.Slice(plan.OwnerEmails.ByOwner, func(i, j int) bool {
		a, b := plan.OwnerEmails.ByOwner[i], plan.OwnerEmails.ByOwner[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.OwnerID < b.OwnerID
	})
	for _, m := range plan.OwnerEmails.ByOwner {
		plan.OwnerEmails.Total += m.Count
	}
	plan.Refusal = shareRefusal(f, in)
	f.Fingerprint = shareFingerprint(f, in)
	if len(plan.NotCovered) > shareListCap {
		plan.NotCovered = plan.NotCovered[:shareListCap]
	}
	if plan.NotCovered == nil {
		plan.NotCovered = []ShareRef{}
	}
	if len(plan.Reduces) > shareListCap {
		plan.Reduces = plan.Reduces[:shareListCap]
	}
	return f
}

// shareMailNumbers names the forecast e-mails per owner, the first promptOwnerCap of them.
func shareMailNumbers(plan *GraphSharePlan) string {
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

// promptOwnerCap bounds the owners a message lists.
const promptOwnerCap = 15

// shareEmailsAsk is the host's opt-in (SIMULATOR_AI_SHARE_EMAILS=ask) to shares that e-mail other
// owners once a person confirmed them; by default, and for any other value, they are refused.
func (c *Client) shareEmailsAsk() bool {
	return strings.EqualFold(strings.TrimSpace(c.config.ShareEmails), "ask")
}

// shareEmailsRefusal is the default answer to a share that would e-mail other owners.
func shareEmailsRefusal(plan *GraphSharePlan) string {
	return "this share would send " + shareMailNumbers(plan) + ". This server does not send such e-mails. A person can make the share in the Simulator UI, or the operator can allow shares the user confirms with SIMULATOR_AI_SHARE_EMAILS=ask. access_rules_save on this root sends the same e-mails"
}

// shareRefusal is why an apply must not write this share, or "".
func shareRefusal(f *shareForecast, in GraphShareInput) string {
	plan, root := &f.Plan, &f.Snap.Objects[0]
	switch {
	case plan.Grantee.Kind == "group" && !in.AllowGroup:
		return fmt.Sprintf("userId %d is a group: every member gets access. Ask the user, then pass allowGroup true", in.UserID)
	case plan.Grantee.Kind == "unknown" && !in.AllowGroup:
		return fmt.Sprintf("whether userId %d is a person or a group could not be read (the member list is closed to you): a group gives every member access. Ask the user, then pass allowGroup true", in.UserID)
	case len(plan.Incomplete) > 0:
		return fmt.Sprintf("%d part(s) of the graph could not be read (incomplete; first: %s): the cascade may reach them, so the e-mails are not counted and nothing is shared", len(plan.Incomplete), plan.Incomplete[0].ID)
	case !root.Caller.Modify:
		return "you may not modify the root, so sim-api would refuse the share: ask its owner to share it"
	case len(plan.Reduces) > 0:
		return fmt.Sprintf("the grantee already holds more on %d object(s) than this share would leave there (reduces; first: %s): more than asked, or more than you may do there, which the cascade limits a share to. Ask for at least what they hold, or have someone with full access make the share", len(plan.Reduces), plan.Reduces[0].ID)
	}
	return ""
}

// shareFingerprint is the canonical text of a forecast: two plans share it exactly when they
// promise the same share with the same e-mails.
func shareFingerprint(f *shareForecast, in GraphShareInput) string {
	var b strings.Builder
	p := &f.Plan
	fmt.Fprintf(&b, "v2|%s|%s|u%d|%t%t%t|%t%t|g%t|o%d|c%d|n%d|i%d|m%d", p.Root.ID, p.Root.Kind, in.UserID, in.Privs.View, in.Privs.Modify, in.Privs.Remove,
		p.CascadePrivs.Modify, p.CascadePrivs.Remove, in.AllowGroup, p.ObjectCount, p.WouldChange, p.NotCoveredCount, len(p.Incomplete), p.OwnerEmails.Total)
	for _, m := range p.OwnerEmails.ByOwner {
		fmt.Fprintf(&b, "|%d:%t:%d", m.OwnerID, m.Unknown, m.Count)
	}
	for _, g := range p.ParentGraphs {
		if g.Grant {
			b.WriteString("|p" + g.ID)
		}
	}
	return b.String()
}

// planShare reads the graph and forecasts the share; it issues a confirm token unless an apply
// would refuse.
func (c *Client) planShare(ctx context.Context, in GraphShareInput) (*shareForecast, error) {
	if e := consoleOnly(c); e != nil {
		return nil, e
	}
	in, err := normalizeShare(in)
	if err != nil {
		return nil, err
	}
	grantee, err := c.shareGrantee(ctx, in.UserID)
	if err != nil {
		return nil, err
	}
	snap, err := c.collectShare(ctx, in.RootID)
	if err != nil {
		return nil, err
	}
	who := shareCaller{}
	if user, ok := c.credentialUser(); ok {
		who = shareCaller{SAID: user.SAID, Known: true}
	}
	f := forecastShare(snap, in, grantee, who)
	if f.Plan.Refusal == "" && f.Plan.OwnerEmails.Total > 0 && !c.shareEmailsAsk() {
		f.Plan.Refusal = shareEmailsRefusal(&f.Plan)
	}
	if f.Key, err = c.shareKey(ctx); err != nil {
		return nil, err
	}
	if f.Plan.Refusal == "" {
		f.Plan.ConfirmToken, f.Plan.ConfirmTokenExpiresIn = issueShareToken(f.Key, f.Fingerprint), int(shareTokenTTL.Seconds())
	}
	return f, nil
}

// PlanGraphShare forecasts sharing a Graphs actor or a layer with what is inside it. Read-only.
func (c *Client) PlanGraphShare(ctx context.Context, in GraphShareInput) (GraphSharePlan, error) {
	f, err := c.planShare(ctx, in)
	if err != nil {
		return GraphSharePlan{}, err
	}
	plan := f.Plan
	plan.Next = shareNext(&plan)
	if plan.GranteeOwnsRoot {
		plan.Next += ownsRootNote
	}
	if _, stored, _ := f.Snap.Objects[0].rule(in.UserID); stored["sign"] || stored["ds"] || stored["execute"] {
		plan.Next += signOnRootNote
	}
	return plan, nil
}

// shareNext tells the model what the forecast means for the user and how the share is made.
func shareNext(plan *GraphSharePlan) string {
	switch {
	case plan.Refusal != "":
		return "Nothing was changed. graph_share_apply would refuse this share: " + plan.Refusal
	case plan.OwnerEmails.Total > 0:
		return fmt.Sprintf("Nothing was changed. This share would send %d \"Access changed\" e-mail(s) to the owners in ownerEmails; they cannot be switched off. Tell the user the numbers. graph_share_apply with these arguments and confirmToken asks the user to confirm and writes only on their yes.", plan.OwnerEmails.Total)
	}
	return "Nothing was changed. No owner would be e-mailed. graph_share_apply with these arguments and confirmToken makes the share."
}

// signOnRootNote warns about the one difference a direct share of the root makes.
const signOnRootNote = " The grantee holds sign, ds or execute on the root: a share of the root that does not send them again (access_rules_save with only view, modify, remove) clears them, which changes the root's rule and e-mails its owner."

// ownsRootNote tells the model that the grantee gets everything, whatever was asked.
const ownsRootNote = " The grantee owns the root, so sim-api keeps their rule there whole and gives every layer and placed actor view, modify and remove (cascadePrivs), whatever privs asks."
