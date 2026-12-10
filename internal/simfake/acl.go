package simfake

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
)

// The access model of sim-api, as far as a graph share goes: explicit rules per actor, an owner
// per actor, access_rule/actor/share writing the named actor at once and queueing the cascade the
// control-tasks worker runs later (a Graphs actor's layers, a layer's placed actors), and the
// owner's "Access changed" e-mail per changed actor somebody else owns. Reads leave out what the
// caller may not view: a denied placement or neighbour is a stub. It is on when Server.ACL is set.

// Privs are an access rule's privileges.
type Privs struct{ View, Modify, Remove, Sign, Ds, Execute bool }

// Full is what an owner holds.
var Full = Privs{View: true, Modify: true, Remove: true}

func (p Privs) json() map[string]bool {
	out := map[string]bool{} // sim-api sends only the true ones
	for name, on := range map[string]bool{"view": p.View, "modify": p.Modify, "remove": p.Remove, "sign": p.Sign, "ds": p.Ds, "execute": p.Execute} {
		if on {
			out[name] = true
		}
	}
	return out
}

func (p Privs) none() bool { return p == Privs{} }

// Member is a subject of access rules: a user, a group or an API user.
type Member struct {
	SaID  int64
	Nick  string
	Type  string // user (default), group or api
	Roles []string
}

// Mail is one "Access changed" e-mail to an actor's owner.
type Mail struct {
	Owner int64
	Actor string
}

// Share is one access_rule/actor/share request as received.
type Share struct {
	Actor     string
	User      int64
	Privs     Privs
	Notify    bool
	Recursive bool
}

type cascade struct {
	root   string
	user   int64
	privs  Privs
	delete bool
	wait   int
}

// ACL is the access state. Caller is the userId the credential stands for.
type ACL struct {
	Caller int64
	// WorkspaceOwner lets the caller view and modify every actor and makes its cascade unclipped.
	WorkspaceOwner bool
	Members        map[int64]Member
	Owners         map[string]int64 // actor id -> owner; absent: no owner
	// Creators are the users who created an actor: with no owner set, the creator keeps every
	// privilege as an owner does, but is not mailed.
	Creators map[string]int64
	Rules    map[string]map[int64]Privs // actor id -> userId -> privileges
	// Deleted actors are soft-deleted: no read returns them, their placements stay, and the
	// cascade still walks those rows (control-tasks reads layer_to_actors without the actors).
	Deleted map[string]bool
	// Public actors are viewable by everybody without a rule (sim-api is_public).
	Public map[string]bool
	// NoWith answers reads without the related data asked for, as a backend that does not know
	// with: [owner, privs, access] would.
	NoWith bool
	// Lag is how many further requests a queued cascade waits before it runs; negative: never.
	Lag int
	// Unreadable layers fail their placements read with a server error.
	Unreadable map[string]bool
	Mails      []Mail
	Shares     []Share
	pending    []cascade
}

// NewACL is an empty access state for caller.
func NewACL(caller int64) *ACL {
	return &ACL{Caller: caller, Members: map[int64]Member{}, Owners: map[string]int64{}, Creators: map[string]int64{}, Deleted: map[string]bool{}, Public: map[string]bool{}, Rules: map[string]map[int64]Privs{}, Unreadable: map[string]bool{}}
}

// Put stores an actor with its owner (0: none), who holds every privilege on it. Call it, Place,
// Link and Grant inside Set.
func (s *Server) Put(id, title string, formID, owner int64) {
	s.Actors[id] = &Actor{ID: id, Title: title, FormID: formID}
	if owner > 0 {
		s.ACL.Owners[id] = owner
		s.Grant(id, owner, Full)
	}
}

// Place puts an actor on a layer.
func (s *Server) Place(layer, actor string) {
	s.Seq++
	s.Nodes = append(s.Nodes, Node{LaID: s.Seq, Layer: layer, Actor: actor})
}

// Link draws a hierarchy edge.
func (s *Server) Link(source, target string) {
	id := s.id("edge")
	s.Edges[id] = &Edge{ID: id, Source: source, Target: target, TypeID: 3}
}

// Grant sets one subject's rule on an actor; no privileges removes it.
func (s *Server) Grant(actor string, user int64, p Privs) {
	if p.none() {
		delete(s.ACL.Rules[actor], user)
		return
	}
	if s.ACL.Rules[actor] == nil {
		s.ACL.Rules[actor] = map[int64]Privs{}
	}
	s.ACL.Rules[actor][user] = p
}

// Rule is a subject's rule on an actor.
func (s *Server) Rule(actor string, user int64) (Privs, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.ACL.Rules[actor][user]
	return p, ok
}

// keeper is who keeps every privilege on an actor: its owner, else its creator.
func (a *ACL) keeper(actor string) int64 {
	if owner, ok := a.Owners[actor]; ok {
		return owner
	}
	return a.Creators[actor]
}

// can is the caller's effective privileges on an actor.
func (a *ACL) can(actor string) Privs {
	p := a.Rules[actor][a.Caller]
	p.View = p.View || a.Public[actor]
	if a.WorkspaceOwner {
		p.View, p.Modify = true, true
	}
	return p
}

var aclMethods = map[string]func(*Server, json.RawMessage) (any, *rpcError){
	"actor/get":                (*Server).aclActor,
	"graph/get":                (*Server).aclGraph,
	"graph/layer/actors/list":  (*Server).aclNodes,
	"graph/layer/skeleton/get": (*Server).aclSkeleton,
	"access_rule/actor/list":   (*Server).aclRules,
	"access_rule/actor/share":  (*Server).aclShare,
	"user/get":                 (*Server).aclUser,
}

// aclRun answers an access-aware method; a queued cascade runs once its lag has passed.
func (s *Server) aclRun(method string, params json.RawMessage) (any, *rpcError, bool) {
	run, ok := aclMethods[method]
	if s.ACL == nil || !ok {
		return nil, nil, false
	}
	var left []cascade
	for _, c := range s.ACL.pending {
		if c.wait == 0 {
			s.runCascade(c)
			continue
		}
		if c.wait > 0 {
			c.wait--
		}
		left = append(left, c)
	}
	s.ACL.pending = left
	out, err := run(s, params)
	return out, err, true
}

type aclRead struct {
	ActorID     string   `json:"actorId"`
	With        []string `json:"with"`
	EdgeTypeIDs []int64  `json:"edgeTypeIds"`
	Limit       int      `json:"limit"`
	Offset      int      `json:"offset"`
}

func (s *Server) rules(actor string) []any {
	list := []any{}
	for _, user := range slices.Sorted(maps.Keys(s.ACL.Rules[actor])) {
		m := s.ACL.Members[user]
		list = append(list, map[string]any{"userId": user, "saId": m.SaID, "userType": memberType(m), "name": m.Nick, "status": "active", "privs": s.ACL.Rules[actor][user].json()})
	}
	return list
}

func memberType(m Member) string {
	if m.Type == "" {
		return "user"
	}
	return m.Type
}

// actorOut is an actor as a read returns it, with the related data asked for.
func (s *Server) actorOut(a *Actor, with []string) map[string]any {
	out := map[string]any{"id": a.ID, "title": a.Title, "formId": a.FormID}
	if creator, ok := s.ACL.Creators[a.ID]; ok {
		out["userId"] = creator
	}
	if s.ACL.NoWith {
		with = nil
	}
	for _, w := range with {
		switch w {
		case "owner":
			if owner, ok := s.ACL.Owners[a.ID]; ok {
				m := s.ACL.Members[owner]
				out["ownerId"], out["owner"] = owner, map[string]any{"id": owner, "saId": m.SaID, "nick": m.Nick, "type": memberType(m)}
			}
		case "privs":
			out["privs"] = s.ACL.can(a.ID).json()
		case "access", "access:compact":
			if rows := s.rules(a.ID); len(rows) > 0 { // omitempty in sim-api
				out["access"] = rows
			}
		}
	}
	return out
}

// seen is the actor when the caller may view it.
func (s *Server) seen(id string) (*Actor, *rpcError) {
	a := s.Actors[id]
	if a == nil || s.ACL.Deleted[id] {
		return nil, fail("notFound", "actor not found")
	}
	if !s.ACL.can(id).View {
		return nil, fail("accessDenied", "access denied: actor")
	}
	return a, nil
}

func (s *Server) aclActor(params json.RawMessage) (any, *rpcError) {
	var p aclRead
	_ = json.Unmarshal(params, &p)
	a, err := s.seen(p.ActorID)
	if err != nil {
		return nil, err
	}
	return s.actorOut(a, p.With), nil
}

// aclGraph is graph/get: a page of the edges touching the anchor, oldest first, and the actors at
// their ends; one the caller may not view is {id, accessDenied}.
func (s *Server) aclGraph(params json.RawMessage) (any, *rpcError) {
	var p aclRead
	_ = json.Unmarshal(params, &p)
	anchor, err := s.seen(p.ActorID)
	if err != nil {
		return nil, err
	}
	if p.Limit == 0 {
		p.Limit = 200
	}
	var touching []*Edge
	for _, id := range slices.Sorted(maps.Keys(s.Edges)) {
		e := s.Edges[id]
		if (e.Source == p.ActorID || e.Target == p.ActorID) && (len(p.EdgeTypeIDs) == 0 || slices.Contains(p.EdgeTypeIDs, e.TypeID)) {
			touching = append(touching, e)
		}
	}
	nodes, edges, listed := []any{s.actorOut(anchor, p.With)}, []any{}, map[string]bool{p.ActorID: true}
	for i := p.Offset; i < len(touching) && i < p.Offset+p.Limit; i++ {
		e := touching[i]
		edges = append(edges, map[string]any{"id": e.ID, "edgeTypeId": e.TypeID, "source": e.Source, "target": e.Target})
		other := e.Source
		if other == p.ActorID {
			other = e.Target
		}
		if listed[other] || s.Actors[other] == nil || s.ACL.Deleted[other] {
			continue
		}
		listed[other] = true
		if s.ACL.can(other).View {
			nodes = append(nodes, s.actorOut(s.Actors[other], p.With))
		} else {
			nodes = append(nodes, map[string]any{"id": other, "accessDenied": true})
		}
	}
	return map[string]any{"nodes": nodes, "edges": edges}, nil
}

// aclSkeleton is graph/layer/skeleton/get of a whole layer: every placement row, also of an actor
// deleted since, as the cascade walks them.
func (s *Server) aclSkeleton(params json.RawMessage) (any, *rpcError) {
	var p aclRead
	_ = json.Unmarshal(params, &p)
	if _, err := s.seen(p.ActorID); err != nil {
		return nil, err
	}
	if s.ACL.Unreadable[p.ActorID] {
		return nil, &rpcError{Code: -32603, Message: "internal error"}
	}
	nodes := []any{}
	for _, n := range s.Nodes {
		if n.Layer == p.ActorID {
			nodes = append(nodes, map[string]any{"laId": n.LaID, "id": n.Actor, "position": point{n.X, n.Y}})
		}
	}
	return map[string]any{"nodes": nodes, "edges": []any{}}, nil
}

// aclNodes is graph/layer/actors/list, newest first; a denied placement is a stub, and the
// placement of a deleted actor is dropped after the page is cut, so a page can be short or empty
// with more to come.
func (s *Server) aclNodes(params json.RawMessage) (any, *rpcError) {
	var p aclRead
	_ = json.Unmarshal(params, &p)
	if _, err := s.seen(p.ActorID); err != nil {
		return nil, err
	}
	if s.ACL.Unreadable[p.ActorID] {
		return nil, &rpcError{Code: -32603, Message: "internal error"}
	}
	if p.Limit == 0 {
		p.Limit = 50
	}
	var rows []Node
	for _, n := range s.Nodes {
		if n.Layer == p.ActorID {
			rows = append(rows, n)
		}
	}
	slices.Reverse(rows)
	list := []any{}
	for i := p.Offset; i < len(rows) && i < p.Offset+p.Limit; i++ {
		n := rows[i]
		row := map[string]any{"laId": n.LaID, "id": n.Actor, "position": point{n.X, n.Y}}
		a := s.Actors[n.Actor]
		if a == nil || s.ACL.Deleted[n.Actor] {
			continue
		}
		if s.ACL.can(n.Actor).View {
			row["actor"] = s.actorOut(a, p.With)
		} else {
			row["accessDenied"] = true
		}
		list = append(list, row)
	}
	return map[string]any{"list": list}, nil
}

func (s *Server) aclRules(params json.RawMessage) (any, *rpcError) {
	var p aclRead
	_ = json.Unmarshal(params, &p)
	if _, err := s.seen(p.ActorID); err != nil {
		return nil, err
	}
	return map[string]any{"list": s.rules(p.ActorID)}, nil
}

func (s *Server) aclUser(params json.RawMessage) (any, *rpcError) {
	var p struct {
		UserID int64 `json:"userId"`
	}
	_ = json.Unmarshal(params, &p)
	if s.KB.NoViewUsers {
		return nil, fail("accessDenied", "viewUsers required")
	}
	m, ok := s.ACL.Members[p.UserID]
	if !ok {
		return nil, fail("notFound", "user not found")
	}
	roles := []any{}
	for i, name := range m.Roles {
		roles = append(roles, map[string]any{"id": i + 1, "name": name})
	}
	return map[string]any{"id": p.UserID, "saId": m.SaID, "nick": m.Nick, "type": memberType(m), "status": "active", "roles": roles}, nil
}

// aclShare is access_rule/actor/share: the named actor's rules are written as sent (its owner
// keeps everything), its owner is mailed when somebody else changed them, and a Graphs or Layers
// actor queues the cascade unless isRecursive is false.
func (s *Server) aclShare(params json.RawMessage) (any, *rpcError) {
	var p struct {
		ActorID     string `json:"actorId"`
		IsNotify    bool   `json:"isNotify"`
		IsRecursive *bool  `json:"isRecursive"`
		Filter      bool   `json:"filterIncorrect"`
		Actions     []struct {
			Action string          `json:"action"`
			UserID int64           `json:"userId"`
			Privs  map[string]bool `json:"privs"`
		} `json:"actions"`
	}
	_ = json.Unmarshal(params, &p)
	a := s.Actors[p.ActorID]
	if a == nil {
		return nil, fail("notFound", "actor not found")
	}
	if !s.ACL.can(p.ActorID).Modify {
		return nil, fail("accessDenied", "access denied: actor")
	}
	recursive := p.IsRecursive == nil || *p.IsRecursive
	owner, keeper := s.ACL.Owners[p.ActorID], s.ACL.keeper(p.ActorID)
	changed := false
	var queued []cascade
	for _, act := range p.Actions {
		if _, ok := s.ACL.Members[act.UserID]; !ok {
			if p.Filter {
				continue
			}
			return nil, fail("invalidParams", "userId "+strconv.FormatInt(act.UserID, 10)+" is no user, group or API user here")
		}
		privs := Privs{View: act.Privs["view"], Modify: act.Privs["modify"], Remove: act.Privs["remove"], Sign: act.Privs["sign"], Ds: act.Privs["ds"], Execute: act.Privs["execute"]}
		if act.Action == "delete" {
			privs = Privs{}
		}
		if act.UserID == keeper {
			if privs.none() {
				continue
			}
			privs.View, privs.Modify, privs.Remove = true, true, true
		}
		s.ACL.Shares = append(s.ACL.Shares, Share{Actor: p.ActorID, User: act.UserID, Privs: privs, Notify: p.IsNotify, Recursive: recursive})
		if before, had := s.ACL.Rules[p.ActorID][act.UserID]; had != !privs.none() || before != privs {
			changed = true
		}
		s.Grant(p.ActorID, act.UserID, privs)
		queued = append(queued, cascade{root: p.ActorID, user: act.UserID, privs: privs, delete: privs.none(), wait: s.ACL.Lag})
	}
	if changed && owner != 0 && owner != s.ACL.Caller {
		s.ACL.Mails = append(s.ACL.Mails, Mail{Owner: owner, Actor: p.ActorID})
	}
	if container := a.FormID == s.KB.SystemForms["Graphs"] || a.FormID == s.KB.SystemForms["Layers"]; recursive && container {
		for _, c := range queued {
			if c.wait == 0 {
				s.runCascade(c)
			} else {
				s.ACL.pending = append(s.ACL.pending, c)
			}
		}
	}
	return map[string]any{"list": s.rules(p.ActorID)}, nil
}

// runCascade is the control-tasks accessRules task with CascadeOnly: a Graphs actor's layers (the
// Layers actors a hierarchy edge links to it, either way) and each layer's placed actors.
func (s *Server) runCascade(c cascade) {
	root := s.Actors[c.root]
	if root == nil {
		return
	}
	layers := []string{c.root}
	if root.FormID == s.KB.SystemForms["Graphs"] {
		layers = nil
		for _, id := range slices.Sorted(maps.Keys(s.Edges)) {
			e := s.Edges[id]
			other := e.Source
			if other == c.root {
				other = e.Target
			}
			if e.TypeID != 3 || (e.Source != c.root && e.Target != c.root) || s.Actors[other] == nil || s.Actors[other].FormID != s.KB.SystemForms["Layers"] {
				continue
			}
			if s.cascadeSave(other, c) { // a layer the sharer holds no rule on stops the walk there
				layers = append(layers, other)
			}
		}
	}
	for _, layer := range layers {
		for _, n := range s.Nodes {
			if n.Layer == layer {
				s.cascadeSave(n.Actor, c)
			}
		}
	}
}

// cascadeSave applies one cascaded rule to an actor as the worker does: passed over when the
// sharer holds no rule there (the workspace owner is never limited), view/modify/remove limited to
// the sharer's own, sign/ds/execute left as stored, the owner kept whole. It reports whether the
// actor was reached.
func (s *Server) cascadeSave(actor string, c cascade) bool {
	if s.Actors[actor] == nil {
		return false
	}
	privs := c.privs
	if !s.ACL.WorkspaceOwner {
		own, ok := s.ACL.Rules[actor][s.ACL.Caller]
		if !ok {
			return false
		}
		privs.View, privs.Modify, privs.Remove = privs.View && own.View, privs.Modify && own.Modify, privs.Remove && own.Remove
	}
	owner, keeper := s.ACL.Owners[actor], s.ACL.keeper(actor)
	before, had := s.ACL.Rules[actor][c.user]
	privs.Sign, privs.Ds, privs.Execute = before.Sign, before.Ds, before.Execute
	switch {
	case c.delete && c.user == keeper:
		return true
	case c.delete && (before.Sign || before.Ds || before.Execute):
		privs = Privs{View: true, Sign: before.Sign, Ds: before.Ds, Execute: before.Execute}
	case c.delete:
		privs = Privs{}
	case c.user == keeper:
		privs.View, privs.Modify, privs.Remove = true, true, true
	}
	if had == !privs.none() && before == privs {
		return true
	}
	s.Grant(actor, c.user, privs)
	if owner != 0 && owner != s.ACL.Caller {
		s.ACL.Mails = append(s.ACL.Mails, Mail{Owner: owner, Actor: actor})
	}
	return true
}

// Mailed is how many "Access changed" e-mails each owner got.
func (s *Server) Mailed() map[int64]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[int64]int{}
	for _, m := range s.ACL.Mails {
		out[m.Owner]++
	}
	return out
}

// Shared is every share request received.
func (s *Server) Shared() []Share {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Share(nil), s.ACL.Shares...)
}
