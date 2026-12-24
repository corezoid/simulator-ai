// Package flowcheck checks the flowcharts of a layer against the rules of flowcharts, plans the fix of
// each broken rule and of each change somebody suggests, and tells which of them do not go together. It
// is pure: a layer's blocks and links in, findings out — no client, no model, no kind of task — so the
// same layer always gives the same answer. The layer must be WHOLE: a block that is not in it does not
// exist for the rules.
package flowcheck

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"strings"
)

// Aside says why no rule can judge a block.
type Aside string

const (
	// Unseen: closed to the caller, or a reference to another page — the algorithm may begin, end or go
	// on behind it.
	Unseen Aside = "unseen"
	// Foreign: no step at all — a picture, a note, a hole, a sign of the actor graph.
	Foreign Aside = "foreign"
)

// Block is one placement of an actor on the layer. ID is its laId; a block a step would create has a
// negative one, and 0 is no block.
type Block struct {
	ID      int64
	ActorID string
	Title   string
	// BlockID is layerSettings.blockId (startStop, decision, …); "" for a plain actor. Kind is that
	// id's title in the workspace's catalog: an administrator may add blocks with ids of their own.
	BlockID string
	Kind    string
	Aside   Aside
	// Closed: the caller may not see the block (Aside is then Unseen).
	Closed bool
	// Repeated: its actor is on the layer more than once. A step names a block by its actor, and which
	// one is meant would be a guess, so no step names it.
	Repeated bool
	// Linked: some link of the layer joins it, even one no flow goes along or whose other end is not
	// checked. Calls: one of them is «calls».
	Linked, Calls bool
	// Opens and Closes: it stands where a Start or an End would (Layer.placed).
	Opens, Closes bool
}

// Link is one edge placement; its ends are blocks' IDs.
type Link struct {
	ID     int64
	Source int64
	Target int64
	Label  string
}

// Layer is what is checked.
type Layer struct {
	Blocks []Block
	Links  []Link
}

// index is what stands under each id, in the order given.
type index map[int64][]int64

type direction int

const (
	onward direction = iota
	back
	both
)

// ways are the blocks next to each block: where its links lead, where they come from, or both.
func ways(links []Link, to direction) index {
	next := index{}
	for _, l := range links {
		if to != back {
			next[l.Source] = append(next[l.Source], l.Target)
		}
		if to != onward {
			next[l.Target] = append(next[l.Target], l.Source)
		}
	}
	return next
}

type idSet map[int64]bool

func setOf(ids []int64) idSet {
	set := make(idSet, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

// reach is every block reached from these, themselves included.
func reach(from []int64, next index) idSet {
	seen := idSet{}
	queue := make([]int64, 0, len(from))
	add := func(ids []int64) {
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				queue = append(queue, id)
			}
		}
	}
	add(from)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		add(next[id])
	}
	return seen
}

// farthestFirst puts every block before the ones its ways lead to, loops aside: the depth-first walk,
// last finished first. It keeps its own stack: a flowchart may be thousands of blocks deep.
func farthestFirst(order []int64, next index) []int64 {
	type step struct {
		id   int64
		next int
	}
	seen := idSet{}
	var finished []int64
	for _, root := range order {
		if seen[root] {
			continue
		}
		seen[root] = true
		path := []step{{id: root}}
		for len(path) > 0 {
			top := &path[len(path)-1]
			if top.next == len(next[top.id]) {
				finished = append(finished, top.id)
				path = path[:len(path)-1]
				continue
			}
			id := next[top.id][top.next]
			top.next++
			if !seen[id] {
				seen[id] = true
				path = append(path, step{id: id})
			}
		}
	}
	slices.Reverse(finished)
	return finished
}

// part is the piece of the layer these blocks and the links between them are.
func (l Layer) part(kept func(id int64) bool) Layer {
	var p Layer
	for _, b := range l.Blocks {
		if kept(b.ID) {
			p.Blocks = append(p.Blocks, b)
		}
	}
	for _, k := range l.Links {
		if kept(k.Source) && kept(k.Target) {
			p.Links = append(p.Links, k)
		}
	}
	return p
}

// callsLabels are the labels of the link the platform draws from a call block to the flowchart it
// calls: no flow edge.
var callsLabels = []string{"calls", "викликає"}

// isFlow reports a link the algorithm goes along: every one but «calls».
func (l Link) isFlow() bool {
	return !slices.Contains(callsLabels, strings.ToLower(strings.TrimSpace(l.Label)))
}

func (l Layer) flow() []Link {
	flow := make([]Link, 0, len(l.Links))
	for _, k := range l.Links {
		if k.isFlow() {
			flow = append(flow, k)
		}
	}
	return flow
}

// notes are the foreign blocks the flow does not pass through: a picture between two steps is a step of
// the way, one that only points at blocks or is pointed at is none.
func (l Layer) notes(flow []Link) idSet {
	var steps []int64
	notes := idSet{}
	for _, b := range l.Blocks {
		if b.aside() == Foreign {
			notes[b.ID] = true
		} else {
			steps = append(steps, b.ID)
		}
	}
	if len(notes) == 0 {
		return notes
	}
	after, before := reach(steps, ways(flow, onward)), reach(steps, ways(flow, back))
	maps.DeleteFunc(notes, func(id int64, _ bool) bool { return after[id] && before[id] })
	return notes
}

// leads is the ways on from each block: flow links, but for the ones to a note.
func (l Layer) leads() map[int64][]Link {
	flow := l.flow()
	notes := l.notes(flow)
	leads := map[int64][]Link{}
	for _, k := range flow {
		if !notes[k.Target] {
			leads[k.Source] = append(leads[k.Source], k)
		}
	}
	return leads
}

// without is the links but for the ones that are out.
func without(links []Link, out func(Link) bool) []Link {
	return slices.DeleteFunc(slices.Clone(links), out)
}

// flowcharts tells which flowchart each block belongs to: blocks joined by flow links in any direction
// share a key. A layer may hold several — a copy stands right beside its original, and one note may
// point at both. The notes are told too.
func (l Layer) flowcharts() (keys map[int64]int64, notes idSet) {
	flow := l.flow()
	notes = l.notes(flow)
	near := ways(without(flow, func(k Link) bool { return notes[k.Source] || notes[k.Target] }), both)
	keys = make(map[int64]int64, len(l.Blocks))
	for _, b := range l.Blocks {
		if _, known := keys[b.ID]; known {
			continue
		}
		for id := range reach([]int64{b.ID}, near) {
			keys[id] = b.ID
		}
	}
	return keys, notes
}

// withNotes is the part these blocks and the notes linked to them are.
func (l Layer) withNotes(kept, notes idSet) Layer {
	beside := idSet{}
	for _, k := range l.Links {
		if notes[k.Source] && kept[k.Target] {
			beside[k.Source] = true
		}
		if notes[k.Target] && kept[k.Source] {
			beside[k.Target] = true
		}
	}
	return l.part(func(id int64) bool { return kept[id] || beside[id] })
}

// FlowchartsOnly is the layer without the plain actors that are no part of a flowchart. A Git import
// puts the repository's tree on the same layer, and «Algorithm» leads to the first Start: read as a
// step, it hides that Start and the whole flowchart looks unreachable. A plain actor the flow comes to
// is a step drawn by hand and stays, as does one titled Start or End with all it leads to, and the plain
// actors that lead to an End: a layer with neither has no flowchart. What no rule can judge stays only
// where a flowchart is linked to it: the way in may be behind a block closed to the caller.
func (l Layer) FlowchartsOnly() Layer {
	l = l.linkedAsides()
	var from, asides []int64
	for _, b := range l.Blocks {
		if b.isDrawn() || b.Aside == "" && b.role() == terminal {
			from = append(from, b.ID)
		}
		if b.aside() != "" {
			asides = append(asides, b.ID)
		}
	}
	flow := l.flow()
	ahead := reach(append(from, l.toEnds(flow)...), ways(flow, onward))
	aside := setOf(asides)
	before := ways(slices.DeleteFunc(slices.Clone(flow), func(k Link) bool { return !aside[k.Source] }), back)
	kept := reach(keysOf(ahead), before)
	return l.part(func(id int64) bool { return kept[id] })
}

// toEnds is the plain actors a flow leads from to an End: the Start may be missing. It goes back no
// further than any other flowchart block, a Start or a block nobody sees: what stands before those is no
// step, and a note at the End leads to it from nowhere.
func (l Layer) toEnds(flow []Link) []int64 {
	var ends []int64
	notes := l.notes(flow)
	first := idSet{}
	for _, b := range l.Blocks {
		isTerminal := b.aside() == "" && b.role() == terminal
		if isTerminal && b.saysEnd() && !b.saysStart() {
			ends = append(ends, b.ID)
			continue
		}
		first[b.ID] = b.isDrawn() || b.aside() == Unseen || isTerminal
	}
	return keysOf(reach(ends, ways(without(flow, func(k Link) bool { return first[k.Target] || notes[k.Source] }), back)))
}

// Scope is the part of a whole layer that is checked: its flowcharts, or only the ones these actors'
// blocks are of.
func (l Layer) Scope(actorIDs []string) (Layer, error) {
	l = l.marked().linkedAsides().placed().FlowchartsOnly()
	if len(actorIDs) == 0 {
		return l, nil
	}
	part, ok := l.around(actorIDs)
	if !ok {
		return Layer{}, errors.New("none of actorIds is a block of a flowchart on this layer")
	}
	return part, nil
}

// marked is the layer with what only the whole of it tells of a block: the actors placed twice and the
// links to what a scope leaves out.
func (l Layer) marked() Layer {
	placed, at := map[string]int{}, make(map[int64]int, len(l.Blocks))
	blocks := slices.Clone(l.Blocks)
	for i, b := range blocks {
		placed[b.ActorID]++
		at[b.ID] = i
	}
	for i := range blocks {
		blocks[i].Repeated = placed[blocks[i].ActorID] > 1
	}
	for _, k := range l.Links {
		i, hasSource := at[k.Source]
		j, hasTarget := at[k.Target]
		if !hasSource || !hasTarget {
			continue
		}
		source, target := &blocks[i], &blocks[j]
		source.Linked, target.Linked = true, true
		if !k.isFlow() {
			source.Calls, target.Calls = true, true
		}
	}
	return Layer{Blocks: blocks, Links: l.Links}
}

// placed is the layer with its plain actors told by their place. A title that only begins like a Start's
// or an End's is any actor's («End customer»), so it takes a flowchart around it, one with a flowchart
// block or a Start or an End named so: the flow of one comes to an End, and nothing leaves it; a Start
// leads to a step of one, and the flow of none comes to it. A step changes the place of others, so the
// layer it leaves is told anew.
func (l Layer) placed() Layer {
	l.Blocks = slices.Clone(l.Blocks)
	unsure := false
	for i := range l.Blocks {
		b := &l.Blocks[i]
		b.Opens, b.Closes = false, false
		unsure = unsure || b.soundsTerminal()
	}
	if !unsure {
		return l
	}
	leads, flow := l.leads(), l.flow()
	var sure, steps []int64
	starts := idSet{}
	for _, b := range l.Blocks {
		isTerminal := b.aside() == "" && b.role() == terminal
		if !b.isDrawn() && !isTerminal {
			continue
		}
		sure = append(sure, b.ID)
		if isTerminal && !b.saysEnd() && (b.saysStart() || len(leads[b.ID]) > 0) {
			starts[b.ID] = true
		} else {
			steps = append(steps, b.ID)
		}
	}
	entered := reach(sure, ways(flow, onward))
	// What leads to a Start is before the flowchart: the tree a Git import draws.
	before := reach(steps, ways(without(flow, func(k Link) bool { return starts[k.Target] }), back))
	for i := range l.Blocks {
		if b := &l.Blocks[i]; b.soundsTerminal() {
			b.Opens, b.Closes = before[b.ID] && !entered[b.ID], entered[b.ID] && len(leads[b.ID]) == 0
		}
	}
	return l
}

// linkedAsides drops a block no rule can judge unless a link joins it to something, and every link
// with an end that is not on the layer.
func (l Layer) linkedAsides() Layer {
	on := idSet{}
	for _, b := range l.Blocks {
		on[b.ID] = true
	}
	linked := idSet{}
	for _, k := range l.Links {
		if on[k.Source] && on[k.Target] {
			linked[k.Source], linked[k.Target] = true, true
		}
	}
	for _, b := range l.Blocks {
		if b.Aside != "" && !linked[b.ID] {
			on[b.ID] = false
		}
	}
	return l.part(func(id int64) bool { return on[id] })
}

// around is the part of the layer these actors' blocks and whatever is linked to them are: one actor
// of a flowchart is enough to name it, a note of it is not. ok is false when none of them is a block of
// one.
func (l Layer) around(actorIDs []string) (part Layer, ok bool) {
	notes := l.notes(l.flow())
	var from []int64
	for _, b := range l.Blocks {
		if slices.Contains(actorIDs, b.ActorID) && !notes[b.ID] {
			from = append(from, b.ID)
		}
	}
	if len(from) == 0 {
		return Layer{}, false
	}
	joins := without(l.Links, func(k Link) bool { return notes[k.Source] || notes[k.Target] })
	return l.withNotes(reach(from, ways(joins, both)), notes), true
}

// Closed reports whether the caller may not see some block of the layer.
func (l Layer) Closed() bool {
	return slices.ContainsFunc(l.Blocks, func(b Block) bool { return b.Closed })
}

// CallLinks are the links no flow goes along: a trace leaves them out.
func (l Layer) CallLinks() []int64 {
	ids := []int64{}
	for _, k := range l.Links {
		if !k.isFlow() {
			ids = append(ids, k.ID)
		}
	}
	return ids
}

func keysOf(set idSet) []int64 {
	ids := make([]int64, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// inReadingOrder is the blocks by title, then by placement: the order every walk starts from.
func (l Layer) inReadingOrder() []Block {
	return slices.SortedFunc(slices.Values(l.Blocks), func(a, b Block) int {
		return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.ID, b.ID))
	})
}
