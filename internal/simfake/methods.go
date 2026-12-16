package simfake

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

type point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func (s *Server) id(prefix string) string {
	s.Seq++
	return fmt.Sprintf("%s-%06d", prefix, s.Seq)
}

func (s *Server) run(method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "batch":
		return s.batch(params)
	case "actor/create":
		return s.actorCreate(params)
	case "actor/by-ref/get":
		var p struct {
			FormID int64  `json:"formId"`
			Ref    string `json:"ref"`
		}
		_ = json.Unmarshal(params, &p)
		a := s.Actors[s.Refs[fmt.Sprintf("%d|%s", p.FormID, p.Ref)]]
		if a == nil {
			return nil, fail("notFound", "actor not found")
		}
		return actorJSON(a), nil
	case "actor/get":
		var p struct {
			ActorID string `json:"actorId"`
		}
		_ = json.Unmarshal(params, &p)
		out := map[string]any{"id": p.ActorID, "data": map[string]any{"anisotropy": false}}
		if a := s.Actors[p.ActorID]; a != nil {
			out["color"], out["formId"], out["title"], out["description"] = a.Color, a.FormID, a.Title, a.Description
			if slices.Contains(slices.Collect(maps.Values(s.KB.Twins)), a.ID) {
				out["systemObjType"] = "user"
			}
			if a.Data != nil {
				out["data"] = a.Data
			}
		} else if s.KB.Strict {
			return nil, fail("notFound", "actor not found")
		}
		return out, nil
	case "actor/delete":
		return s.actorDelete(params)
	case "form/system/get":
		var p struct {
			Title string `json:"title"`
		}
		_ = json.Unmarshal(params, &p)
		if id, ok := s.KB.SystemForms[p.Title]; ok {
			return map[string]any{"id": id, "title": p.Title, "type": "system", "form": map[string]any{}}, nil
		}
		return map[string]any{"id": 7, "title": "Layers", "type": "system", "form": map[string]any{}}, nil
	case "form/flowchart-block/search":
		return json.RawMessage(s.Blocks), nil
	case "edge_type/get":
		var p struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(params, &p)
		switch p.Name {
		case "hierarchy":
			return map[string]any{"id": 3, "name": p.Name}, nil
		case "flow":
			return map[string]any{"id": 4, "name": p.Name}, nil
		case "directedInteraction":
			return map[string]any{"id": 5, "name": p.Name}, nil
		case "interaction":
			return map[string]any{"id": 6, "name": p.Name}, nil
		}
		return nil, fail("notFound", "edge type not found")
	case "edge/create":
		return s.edgeCreate(params)
	case "graph/layer/actors/manage":
		return s.manage(params)
	case "graph/layer/actors/list":
		return s.nodesList(params)
	case "graph/layer/edges/list":
		return s.edgesList(params)
	case "graph/layer/actors/positions/update":
		return s.positions(params)
	case "graph/layer/stats/get":
		var p struct {
			ActorID string `json:"actorId"`
		}
		_ = json.Unmarshal(params, &p)
		nodes, edges := 0, 0
		for _, n := range s.Nodes {
			if n.Layer == p.ActorID {
				nodes++
			}
		}
		for _, e := range s.Placements {
			if e.Layer == p.ActorID {
				edges++
			}
		}
		return map[string]any{"nodes": nodes, "edges": edges}, nil
	}
	if run, ok := kbMethods[method]; ok {
		return run(s, params)
	}
	if run, ok := appMethods[method]; ok {
		return run(s, params)
	}
	return nil, fail("methodNotFound", method)
}

func actorJSON(a *Actor) map[string]any {
	return map[string]any{"id": a.ID, "title": a.Title, "formId": a.FormID, "ref": a.Ref, "color": a.Color}
}

func (s *Server) actorCreate(params json.RawMessage) (any, *rpcError) {
	var p struct {
		FormID      int64           `json:"formId"`
		Title       string          `json:"title"`
		Ref         string          `json:"ref"`
		Color       string          `json:"color"`
		Data        json.RawMessage `json:"data"`
		Description string          `json:"description"`
		AddToRecent *bool           `json:"addToRecent"`
	}
	_ = json.Unmarshal(params, &p)
	if p.FormID < 1 || len(p.Data) == 0 || p.FormID == s.BadForm {
		return nil, fail("invalidParams", "data")
	}
	key := fmt.Sprintf("%d|%s", p.FormID, p.Ref)
	if _, taken := s.Refs[key]; p.Ref != "" && taken {
		return nil, fail("invalidParams", "duplicate params - ref, formId")
	}
	a := &Actor{ID: s.id("actor"), Title: p.Title, Ref: p.Ref, Color: p.Color, FormID: p.FormID, Recent: p.AddToRecent == nil || *p.AddToRecent, Description: p.Description}
	_ = json.Unmarshal(p.Data, &a.Data)
	s.Actors[a.ID] = a
	if p.Ref != "" {
		s.Refs[key] = a.ID
	}
	for _, b := range s.KB.FormAccounts[p.FormID] { // a template opens its accounts on a new actor
		s.Ledger.Accounts = append(s.Ledger.Accounts, Account{ActorID: a.ID, NameID: b.NameID, CurrencyID: b.CurrencyID, Type: b.Type, Credit: s.id("credit"), Debit: s.id("debit")})
	}
	return actorJSON(a), nil
}

func (s *Server) actorDelete(params json.RawMessage) (any, *rpcError) {
	var p struct {
		ActorID string `json:"actorId"`
	}
	_ = json.Unmarshal(params, &p)
	a := s.Actors[p.ActorID]
	if a == nil {
		return nil, fail("notFound", "actor not found")
	}
	// sim-api's pg_actor.Delete sets ref = NULL: the trash does not hold the (template, ref) pair.
	if a.Ref != "" {
		delete(s.Refs, fmt.Sprintf("%d|%s", a.FormID, a.Ref))
	}
	delete(s.Actors, p.ActorID)
	gone := map[int64]bool{}
	nodes := s.Nodes[:0:0]
	for _, n := range s.Nodes {
		if n.Actor == p.ActorID {
			gone[n.LaID] = true
			continue
		}
		nodes = append(nodes, n)
	}
	placements := s.Placements[:0:0]
	for _, e := range s.Placements {
		if !gone[e.Src] && !gone[e.Dst] {
			placements = append(placements, e)
		}
	}
	s.Nodes, s.Placements = nodes, placements
	for key, e := range s.EdgeKeys {
		if edge := s.Edges[e]; edge.Source == p.ActorID || edge.Target == p.ActorID {
			delete(s.Edges, e)
			delete(s.EdgeKeys, key)
		}
	}
	return map[string]any{}, nil
}

func (s *Server) edgeCreate(params json.RawMessage) (any, *rpcError) {
	var p struct {
		Source, Target, Name string
		EdgeTypeID           int64 `json:"edgeTypeId"`
	}
	_ = json.Unmarshal(params, &p)
	if s.Actors[p.Source] == nil || s.Actors[p.Target] == nil {
		return nil, fail("notFound", "edge end not found")
	}
	key := fmt.Sprintf("%s>%s|%d", p.Source, p.Target, p.EdgeTypeID)
	e := s.Edges[s.EdgeKeys[key]]
	if e == nil { // the natural key: an existing edge is returned unchanged
		e = &Edge{ID: s.id("edge"), Source: p.Source, Target: p.Target, Name: p.Name, TypeID: p.EdgeTypeID}
		s.Edges[e.ID], s.EdgeKeys[key] = e, e.ID
	}
	return map[string]any{"id": e.ID, "edgeTypeId": e.TypeID, "source": e.Source, "target": e.Target, "name": e.Name}, nil
}

// manageItem is one graph/layer/actors/manage item.
type manageItem struct {
	Action string `json:"action"`
	Data   struct {
		ID            string          `json:"id"`
		Type          string          `json:"type"`
		LaID          *int64          `json:"laId"`
		Position      *point          `json:"position"`
		LaIDSource    *int64          `json:"laIdSource"`
		LaIDTarget    *int64          `json:"laIdTarget"`
		LayerSettings json.RawMessage `json:"layerSettings"`
		AreaPicture   json.RawMessage `json:"areaPicture"`
	} `json:"data"`
}

// manage follows sim-api's ManageActorsLayer: deletes apply first, then node placements, then the
// edge placements, whose ends are settled on the layer as the request leaves it (anchorEdges). A
// refusal writes nothing. An edge placed again with the same pair of laIds answers the placement it
// has.
func (s *Server) manage(params json.RawMessage) (any, *rpcError) {
	var p struct {
		ActorID string       `json:"actorId"`
		Items   []manageItem `json:"items"`
	}
	_ = json.Unmarshal(params, &p)
	if len(p.Items) < 1 || len(p.Items) > MaxLayerItems {
		return nil, fail("invalidParams", "items: 1-500")
	}
	for _, it := range p.Items {
		d := it.Data
		switch {
		case it.Action != "create" && it.Action != "delete" || d.Type != "node" && d.Type != "edge" || d.ID == "":
			return nil, fail("invalidParams", "items: action create|delete, data.type node|edge and data.id required")
		case it.Action == "delete":
		case d.Type == "node":
			if s.Actors[d.ID] == nil || d.Position == nil {
				return nil, fail("notFound", "actor to place not found: "+d.ID)
			}
		case s.Edges[d.ID] == nil:
			return nil, fail("invalidParams", "Edge not found: "+d.ID)
		}
	}
	seq, oldNodes, oldPlacements := s.Seq, slices.Clone(s.Nodes), slices.Clone(s.Placements)
	for _, it := range p.Items {
		if it.Action == "delete" {
			s.unplace(p.ActorID, it)
		}
	}
	nodes, edges := []any{}, []any{}
	for _, it := range p.Items {
		d := it.Data
		if it.Action != "create" {
			continue
		}
		if d.Type == "node" {
			s.Seq++
			n := Node{LaID: s.Seq, Layer: p.ActorID, Actor: d.ID, X: d.Position.X, Y: d.Position.Y, LayerSettings: d.LayerSettings, AreaPicture: d.AreaPicture}
			if len(d.AreaPicture) == 0 { // a grid placement snaps to its cell; a graphic one keeps its place
				n.X, n.Y = cellOf(n.X), cellOf(n.Y)
			}
			s.Nodes = append(s.Nodes, n)
			nodes = append(nodes, map[string]any{"laId": n.LaID, "actorId": n.Actor, "position": point{n.X, n.Y}})
		}
	}
	if err := s.anchorEdges(p.ActorID, p.Items); err != nil {
		s.Seq, s.Nodes, s.Placements = seq, oldNodes, oldPlacements
		return nil, err
	}
	for _, it := range p.Items {
		d := it.Data
		if it.Action != "create" || d.Type != "edge" {
			continue
		}
		row := Placement{Layer: p.ActorID, Edge: d.ID, Src: *d.LaIDSource, Dst: *d.LaIDTarget}
		for _, e := range s.Placements {
			if e.Layer == row.Layer && e.Edge == row.Edge && e.Src == row.Src && e.Dst == row.Dst {
				row.LaID = e.LaID
			}
		}
		if row.LaID == 0 {
			s.Seq++
			row.LaID = s.Seq
			s.Placements = append(s.Placements, row)
		}
		edges = append(edges, placementJSON(row, "edgeId"))
	}
	return map[string]any{"nodes": nodes, "edges": edges}, nil
}

// anchorEdges settles both ends of every edge create as sim-api's resolveEdgeAnchors does: a sent
// laId must be a placement of the layer (not necessarily of the edge's own end); one left out is
// taken from the end's actor when it has exactly one placement. Every refusal is named, once.
func (s *Server) anchorEdges(layer string, items []manageItem) *rpcError {
	onLayer, byActor, added := map[int64]bool{}, map[string][]int64{}, map[string]bool{}
	for _, n := range s.Nodes {
		if n.Layer == layer {
			onLayer[n.LaID] = true
			byActor[n.Actor] = append(byActor[n.Actor], n.LaID)
		}
	}
	for _, it := range items {
		if it.Action == "create" && it.Data.Type == "node" {
			added[it.Data.ID] = true
		}
	}
	var msgs []string
	anchor := func(laID **int64, edge, actor, end string) {
		msg, placed, param := "", byActor[actor], "laId"+end
		who := fmt.Sprintf("Wrong edge %s: its %s actor %s is", edge, strings.ToLower(end), actor)
		switch {
		case *laID != nil && onLayer[**laID]:
			return
		case *laID != nil:
			msg = fmt.Sprintf("Wrong edge %s: %s %d is not on the layer.", edge, param, **laID)
		case len(placed) == 1:
			*laID = &placed[0]
			return
		case len(placed) == 0:
			msg = who + " not on the layer, place it first."
		case added[actor]:
			msg = fmt.Sprintf("%s placed on the layer %d times, counting the node this request adds: place that node in an earlier call, then send %s (the laId of one placement).", who, len(placed), param)
		default:
			msg = fmt.Sprintf("%s placed on the layer %d times, send %s (the laId of one placement).", who, len(placed), param)
		}
		if !slices.Contains(msgs, msg) {
			msgs = append(msgs, msg)
		}
	}
	for i := range items {
		if d := &items[i].Data; items[i].Action == "create" && d.Type == "edge" {
			anchor(&d.LaIDSource, d.ID, s.Edges[d.ID].Source, "Source")
			anchor(&d.LaIDTarget, d.ID, s.Edges[d.ID].Target, "Target")
		}
	}
	if len(msgs) > 0 {
		return fail("invalidParams", strings.Join(msgs, " "))
	}
	return nil
}

// placementJSON is an edge placement as sim-api writes it: an anchor it lacks (an older
// or legacy row) is left out.
func placementJSON(e Placement, idKey string) map[string]any {
	row := map[string]any{"laId": e.LaID, idKey: e.Edge}
	if e.Src != 0 {
		row["laIdSource"] = e.Src
	}
	if e.Dst != 0 {
		row["laIdTarget"] = e.Dst
	}
	return row
}

// unplace applies a delete item: one placement by its laId, or every placement of the actor or edge.
// Edge placements anchored to a removed node placement go with it (the foreign key cascades).
func (s *Server) unplace(layer string, it manageItem) {
	d := it.Data
	gone := map[int64]bool{}
	if d.Type == "node" {
		nodes := s.Nodes[:0:0]
		for _, n := range s.Nodes {
			if n.Layer == layer && (d.LaID != nil && n.LaID == *d.LaID || d.LaID == nil && n.Actor == d.ID) {
				gone[n.LaID] = true
				continue
			}
			nodes = append(nodes, n)
		}
		s.Nodes = nodes
	}
	placements := s.Placements[:0:0]
	for _, e := range s.Placements {
		edge := d.Type == "edge" && e.Layer == layer && (d.LaID != nil && e.LaID == *d.LaID || d.LaID == nil && e.Edge == d.ID)
		if !edge && !gone[e.Src] && !gone[e.Dst] {
			placements = append(placements, e)
		}
	}
	s.Placements = placements
}

type page struct {
	ActorID string `json:"actorId"`
	Limit   int    `json:"limit"`
	Offset  int    `json:"offset"`
	Cursor  string `json:"cursor"`
}

// cut is one page of a layer list as sim-api cuts it: keys are the rows' laIds newest first; a
// cursor (bound to its list and layer, refused beside an offset) continues after the last key read,
// offset is the legacy skip. hasMore says rows follow; next is the cursor of the following page.
func (p page) cut(list string, keys []int64) (from, to int, next string, err *rpcError) {
	if p.Limit < 1 || p.Limit > 1000 {
		return 0, 0, "", fail("invalidParams", "limit: 1-1000")
	}
	from = min(p.Offset, len(keys))
	if p.Cursor != "" {
		var after int64
		var l, layer string
		if p.Offset > 0 {
			return 0, 0, "", fail("invalidParams", "cursor cannot be combined with offset")
		}
		if n, _ := fmt.Sscanf(p.Cursor, "%1s:%d:%s", &l, &after, &layer); n != 3 || l != list || layer != p.ActorID {
			return 0, 0, "", fail("invalidParams", "malformed cursor")
		}
		from = len(keys)
		if i := slices.IndexFunc(keys, func(k int64) bool { return k < after }); i >= 0 {
			from = i
		}
	}
	to = min(from+p.Limit, len(keys))
	if to < len(keys) {
		next = fmt.Sprintf("%s:%d:%s", list, keys[to-1], p.ActorID)
	}
	return from, to, next, nil
}

// pageAnswer is a layer list page: hasMore always, nextCursor only before the last page.
func pageAnswer(list []any, next string) map[string]any {
	out := map[string]any{"list": list, "hasMore": next != ""}
	if next != "" {
		out["nextCursor"] = next
	}
	return out
}

// ghostKey keys the i-th ghost above every laId: ghosts are the newest rows and lead the first pages.
func ghostKey(i int) int64 { return math.MaxInt64 - int64(i) }

func (s *Server) nodesList(params json.RawMessage) (any, *rpcError) {
	var p page
	_ = json.Unmarshal(params, &p)
	var rows []Node
	for _, n := range s.Nodes {
		if n.Layer == p.ActorID {
			rows = append(rows, n)
		}
	}
	slices.Reverse(rows) // sim-api pages newest first (created_at DESC)
	keys := make([]int64, 0, s.Ghosts+len(rows))
	for i := range s.Ghosts {
		keys = append(keys, ghostKey(i))
	}
	for _, n := range rows {
		keys = append(keys, n.LaID)
	}
	from, to, next, err := p.cut("a", keys)
	if err != nil {
		return nil, err
	}
	list := []any{}
	for i := from; i < to; i++ {
		if i < s.Ghosts {
			continue // paged over, then dropped
		}
		n := rows[i-s.Ghosts]
		row := map[string]any{"laId": n.LaID, "id": n.Actor, "position": point{n.X, n.Y}}
		if len(n.LayerSettings) > 0 {
			row["layerSettings"] = n.LayerSettings
		}
		if len(n.AreaPicture) > 0 {
			row["areaPicture"] = n.AreaPicture
		}
		if a := s.Actors[n.Actor]; a != nil {
			row["actor"] = actorJSON(a)
		}
		list = append(list, row)
	}
	return pageAnswer(list, next), nil
}

func (s *Server) edgesList(params json.RawMessage) (any, *rpcError) {
	var p page
	_ = json.Unmarshal(params, &p)
	var rows []Placement
	for _, e := range s.Placements {
		if e.Layer == p.ActorID {
			rows = append(rows, e)
		}
	}
	slices.Reverse(rows) // newest first, as sim-api
	keys := make([]int64, len(rows))
	for i, e := range rows {
		keys[i] = e.LaID
	}
	from, to, next, err := p.cut("e", keys)
	if err != nil {
		return nil, err
	}
	list := []any{}
	for _, e := range rows[from:to] {
		row := placementJSON(e, "id")
		if edge := s.Edges[e.Edge]; edge != nil {
			row["edge"] = map[string]any{"source": edge.Source, "target": edge.Target, "name": edge.Name}
		}
		list = append(list, row)
	}
	return pageAnswer(list, next), nil
}

// positions moves placements together; a target cell another placement keeps is refused.
func (s *Server) positions(params json.RawMessage) (any, *rpcError) {
	var p struct {
		ActorID string `json:"actorId"`
		Items   []struct {
			LaActorID int64 `json:"laActorId"`
			Position  point `json:"position"`
		} `json:"items"`
	}
	_ = json.Unmarshal(params, &p)
	if len(p.Items) < 1 || len(p.Items) > MaxLayerItems {
		return nil, fail("invalidParams", "items: 1-500")
	}
	target := map[int64]point{}
	for _, it := range p.Items {
		if _, twice := target[it.LaActorID]; twice {
			return nil, fail("invalidParams", "a placement twice in one call")
		}
		target[it.LaActorID] = point{cellOf(it.Position.X), cellOf(it.Position.Y)}
	}
	held := map[point]bool{}
	for _, n := range s.Nodes {
		if _, moving := target[n.LaID]; n.Layer == p.ActorID && !moving {
			held[point{cellOf(n.X), cellOf(n.Y)}] = true
		}
	}
	for _, t := range target {
		if held[t] {
			return nil, fail("invalidParams", "cell occupied")
		}
		held[t] = true
	}
	for i, n := range s.Nodes {
		if t, ok := target[n.LaID]; ok && n.Layer == p.ActorID {
			s.Nodes[i].X, s.Nodes[i].Y = t.X, t.Y
		}
	}
	return map[string]any{}, nil
}
