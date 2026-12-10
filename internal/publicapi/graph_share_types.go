package publicapi

import "encoding/json"

// Sharing a graph with what is inside it. access_rule/actor/share on a Graphs actor or a layer
// writes that actor at once and queues a cascade onto the graph's layers and the actors placed on
// them (sim-api rpc_access_rule/graph_cascade.go, control-tasks task_access_rules/upgrade.go). Each
// actor whose rules change and whose owner is not the sharer makes sim-api e-mail that owner
// ("Access changed"), and the share's isNotify does not gate it (service_access_complete/email.go).
// The plan reads the graph first and counts those e-mails; nothing here writes.

// SharePrivs are the privileges a graph share carries; sign, ds and execute never cascade.
type SharePrivs struct {
	View   bool `json:"view"`
	Modify bool `json:"modify"`
	Remove bool `json:"remove"`
}

var fullShare = SharePrivs{View: true, Modify: true, Remove: true}

func (p SharePrivs) and(o SharePrivs) SharePrivs {
	return SharePrivs{View: p.View && o.View, Modify: p.Modify && o.Modify, Remove: p.Remove && o.Remove}
}

// exceeds reports a privilege p holds and o lacks.
func (p SharePrivs) exceeds(o SharePrivs) bool {
	return p.View && !o.View || p.Modify && !o.Modify || p.Remove && !o.Remove
}

func sharePrivsOf(m map[string]bool) SharePrivs {
	return SharePrivs{View: m["view"], Modify: m["modify"], Remove: m["remove"]}
}

// GraphShareInput names the share: a Graphs actor or a layer, the grantee and the privileges.
type GraphShareInput struct {
	RootID     string     `json:"rootId"`
	UserID     int64      `json:"userId"`
	Privs      SharePrivs `json:"privs"`
	AllowGroup bool       `json:"allowGroup,omitempty"`
}

// ShareRef is an object of the plan.
type ShareRef struct {
	ID      string `json:"id"`
	Title   string `json:"title,omitempty"`
	Kind    string `json:"kind,omitempty"` // graph, layer, node or parentGraph
	LayerID string `json:"layerId,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// ShareLayer is a layer the share reaches, with its placed actors counted once per layer.
type ShareLayer struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
	Nodes int    `json:"nodes"`
}

// ShareGrantee is who gets access; Kind unknown when the member cannot be read.
type ShareGrantee struct {
	UserID int64  `json:"userId"`
	Kind   string `json:"kind"` // user, group, api or unknown
	Nick   string `json:"nick,omitempty"`
}

// ShareOwnerMails is how many "Access changed" e-mails one owner is expected to get.
type ShareOwnerMails struct {
	OwnerID int64  `json:"ownerId,omitempty"`
	Nick    string `json:"nick,omitempty"`
	Unknown bool   `json:"unknown,omitempty"` // the owner could not be read: counted as somebody else
	Count   int    `json:"count"`
}

// ShareMails is the owner e-mail forecast: an upper bound, never an under-count.
type ShareMails struct {
	Total   int               `json:"total"`
	ByOwner []ShareOwnerMails `json:"byOwner"`
}

// ShareParent is a Graphs actor above a layer root: the grantee needs view on it to open the layer.
type ShareParent struct {
	ID          string `json:"id"`
	Title       string `json:"title,omitempty"`
	GranteeView bool   `json:"granteeView"`
	// Grant: the apply also gives the grantee view on it, without a cascade.
	Grant bool   `json:"grant"`
	Note  string `json:"note,omitempty"`
}

// GraphSharePlan is the forecast of one share. Nothing was changed.
type GraphSharePlan struct {
	Root    ShareRef     `json:"root"`
	Grantee ShareGrantee `json:"grantee"`
	Privs   SharePrivs   `json:"privs"`
	// CascadePrivs is what the layers and placed actors are given: the request, or everything
	// when the grantee owns (or, with no owner set, created) the root, because sim-api then keeps
	// the grantee's rule on the root whole and cascades that rule. GranteeOwnsRoot says so.
	CascadePrivs    SharePrivs `json:"cascadePrivs"`
	GranteeOwnsRoot bool       `json:"granteeOwnsRoot,omitempty"`
	// CallerKnown is false when the credential names no person (an API key): then no actor can be
	// told to be the caller's own, and every changed actor counts as an e-mail.
	CallerKnown   bool         `json:"callerKnown"`
	Layers        []ShareLayer `json:"layers"`
	NodeCount     int          `json:"nodeCount"`
	ObjectCount   int          `json:"objectCount"`
	WouldChange   int          `json:"wouldChange"`
	AlreadyShared int          `json:"alreadyShared"`
	OwnerEmails   ShareMails   `json:"ownerEmails"`
	// NotCovered are objects in the graph the share will not reach, at most shareListCap of
	// NotCoveredCount; NeverCovered is what no graph share reaches.
	NotCovered      []ShareRef    `json:"notCovered"`
	NotCoveredCount int           `json:"notCoveredCount"`
	NeverCovered    []string      `json:"neverCovered"`
	ParentGraphs    []ShareParent `json:"parentGraphs,omitempty"`
	ParentGraphNote string        `json:"parentGraphNote,omitempty"`
	// Reduces are objects where the grantee holds more than the share would leave: more than
	// asked, or more than the caller may do there, which the cascade limits a share to.
	Reduces []ShareRef `json:"reduces,omitempty"`
	// Incomplete is what could not be read; the counts above do not include it.
	Incomplete []ShareRef `json:"incomplete,omitempty"`
	// Refusal is why graph_share_apply would not write this share; empty when it would.
	Refusal               string `json:"refusal,omitempty"`
	ConfirmToken          string `json:"confirmToken,omitempty"`
	ConfirmTokenExpiresIn int    `json:"confirmTokenExpiresInSeconds,omitempty"`
	Next                  string `json:"next"`
}

// Bounds of one plan: page sizes, objects in all, layers read at once, entries per result list.
const (
	sharePage       = 500
	shareEdgePage   = 200
	maxShareEdges   = 2000
	maxShareObjects = 2000
	maxShareLayers  = 200
	shareWorkers    = 4
	shareListCap    = 50
)

// shareNeverCovered is what a share of a graph or a layer leaves as it is, whatever is placed where.
var shareNeverCovered = []string{
	"accounts and their transactions: share an account with access_rules_save objType account",
	"actors placed later: only actors of the default template that the placer may modify are shared on placement, with view, to subjects holding a view rule on the layer; plan again after adding actors",
	"what is inside a layer or graph placed as a node",
	"sign, ds and execute: granted per actor with access_rules_save",
}

type shareRuleWire struct {
	UserID   int64           `json:"userId"`
	SaID     int64           `json:"saId"`
	UserType string          `json:"userType"`
	Name     string          `json:"name"`
	Privs    map[string]bool `json:"privs"`
}

type shareOwnerWire struct {
	ID   int64  `json:"id"`
	SaID int64  `json:"saId"`
	Nick string `json:"nick"`
	Type string `json:"type"`
}

// shareActorWire is an actor as actor/get, graph/get and graph/layer/actors/list return it with
// owner, privs and access asked for; a denied one carries its id only.
type shareActorWire struct {
	ID           string          `json:"id"`
	Title        string          `json:"title"`
	FormID       int64           `json:"formId"`
	UserID       int64           `json:"userId"`
	AccessDenied bool            `json:"accessDenied"`
	Owner        *shareOwnerWire `json:"owner"`
	Privs        map[string]bool `json:"privs"`
	Access       []shareRuleWire `json:"access"`
}

type sharePlacementWire struct {
	ID           string          `json:"id"`
	AccessDenied bool            `json:"accessDenied"`
	Actor        *shareActorWire `json:"actor"`
}

type shareGraphWire struct {
	Nodes []shareActorWire  `json:"nodes"`
	Edges []json.RawMessage `json:"edges"`
}

type shareReadRequest struct {
	AccID       string   `json:"accId"`
	ActorID     string   `json:"actorId"`
	EdgeTypeIDs []int64  `json:"edgeTypeIds,omitempty"`
	Limit       int      `json:"limit,omitempty"`
	Offset      int      `json:"offset,omitempty"`
	Fields      []string `json:"fields"`
	With        []string `json:"with"`
}

// shareFields and shareWith are what the plan reads of every actor: who owns it, what the caller
// may do with it and its access rules.
var (
	shareFields = []string{"id", "title", "formId", "userId"}
	shareWith   = []string{"owner", "privs", "access:compact"}
)

// shareObject is one actor of the graph as read.
type shareObject struct {
	ShareRef
	FormID int64
	// Denied: the caller may not view it, so its owner and rules are unknown. Unread: a placement
	// row no read returned an actor for.
	Denied, Unread bool
	// Answered: the read returned the caller's privileges on it, so the related data asked for
	// (owner, privs, access) was served and an absent owner means the actor has none.
	Answered bool
	// Creator made the actor; with no owner set it keeps every privilege as an owner does.
	Creator int64
	Owner   *shareOwnerWire
	Caller  SharePrivs
	Rules   []shareRuleWire
}

func (o *shareObject) rule(userID int64) (SharePrivs, map[string]bool, bool) {
	for _, r := range o.Rules {
		if r.UserID == userID {
			return sharePrivsOf(r.Privs), r.Privs, true
		}
	}
	return SharePrivs{}, nil, false
}

// keeper is who keeps view, modify and remove on the object whatever a share says: its owner, else
// its creator (sim-api e_actor OwnerUserID, control-tasks getOwnerId).
func (o *shareObject) keeper() int64 {
	if o.Owner != nil && o.Owner.ID > 0 {
		return o.Owner.ID
	}
	return o.Creator
}

func shareObjectOf(a shareActorWire, kind, layerID string) shareObject {
	return shareObject{ShareRef: ShareRef{ID: a.ID, Title: a.Title, Kind: kind, LayerID: layerID}, FormID: a.FormID, Denied: a.AccessDenied, Creator: a.UserID, Answered: a.Privs != nil && !a.AccessDenied,
		Owner: a.Owner, Caller: sharePrivsOf(a.Privs), Rules: a.Access}
}
