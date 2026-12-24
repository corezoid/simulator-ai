package flowcheck

import (
	"encoding/json"
	"slices"
	"strings"
)

// The bounds of a suggestion's texts, in characters: what is longer is cut.
const (
	maxTitle       = 200
	maxWhy         = 600
	maxDescription = 1000
	// maxReworkSteps: past this a person cannot check one change on the canvas.
	maxReworkSteps = 16
)

// suggestion is a change somebody proposes: what it does, by Kind, and the words it is shown with.
//
//	merge     Keep, Drops, Title, Description?
//	rename    Actor, Title, Description?
//	remove    Actor
//	retype    Actor, Role
//	redirect  From, To, NewTo
//	insert    From, To, Title, Role
//	rework    Steps: several of reworkOrder's operations, made all or none
type suggestion struct {
	ID               string   `json:"id"`
	Kind             string   `json:"kind"`
	Headline         string   `json:"headline"`
	Why              string   `json:"why"`
	ChangesBehaviour bool     `json:"changesBehaviour"`
	Keep             string   `json:"keep"`
	Drops            []string `json:"drops"`
	Actor            string   `json:"actor"`
	From             string   `json:"from"`
	To               string   `json:"to"`
	NewTo            string   `json:"newTo"`
	Title            string   `json:"title"`
	Role             string   `json:"role"`
	Description      string   `json:"description"`
	Steps            []change `json:"steps"`
}

// change is one step of a rework, as it is suggested: title is the new one.
type change struct {
	Op          string `json:"op"`
	Actor       string `json:"actor"`
	From        string `json:"from"`
	To          string `json:"to"`
	Label       string `json:"label"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// line is a text on one line, cut to its limit.
func line(text *string, limit int) {
	cut := []rune(strings.Join(strings.Fields(*text), " "))
	*text = string(cut[:min(len(cut), limit)])
}

// readSuggestion reads one suggestion; false — of an unknown kind or with a field missing. A
// suggestion half understood would change the wrong thing.
func readSuggestion(raw json.RawMessage) (suggestion, bool) {
	var s suggestion
	if json.Unmarshal(raw, &s) != nil {
		// The id is still worth telling.
		var named struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(raw, &named) // or there is no id either
		line(&named.ID, maxTitle)
		return suggestion{ID: named.ID}, false
	}
	for _, text := range []*string{&s.ID, &s.Headline, &s.Keep, &s.Actor, &s.From, &s.To, &s.NewTo, &s.Title} {
		line(text, maxTitle)
	}
	line(&s.Why, maxWhy)
	line(&s.Description, maxDescription)
	for i := range s.Drops {
		line(&s.Drops[i], maxTitle)
	}
	for i := range s.Steps {
		c := &s.Steps[i]
		for _, text := range []*string{&c.Actor, &c.From, &c.To, &c.Label, &c.Title} {
			line(text, maxTitle)
		}
		line(&c.Description, maxDescription)
	}
	return s, s.Headline != "" && s.complete()
}

func (s suggestion) complete() bool {
	has := func(values ...string) bool { return !slices.Contains(values, "") }
	isRole := stepRoles[s.Role].blockID != ""
	switch s.Kind {
	case "merge":
		return has(s.Keep, s.Title) && len(s.Drops) > 0 && has(s.Drops...)
	case opRename:
		return has(s.Actor, s.Title)
	case opRemove:
		return has(s.Actor)
	case opRetype:
		return has(s.Actor) && isRole
	case "redirect":
		return has(s.From, s.To, s.NewTo)
	case "insert":
		return has(s.From, s.To, s.Title) && isRole
	case "rework":
		return len(s.Steps) > 0 && len(s.Steps) <= maxReworkSteps && !slices.ContainsFunc(s.Steps, func(c change) bool { return !c.complete() })
	}
	return false
}

func (c change) complete() bool {
	switch c.Op {
	case opLink, opUnlink:
		return c.From != "" && c.To != ""
	case opLabel:
		return c.From != "" && c.To != "" && c.Label != ""
	case opRename:
		return c.Actor != "" && c.Title != ""
	case opRemove:
		return c.Actor != ""
	}
	return false
}

// plan is what a suggestion does on this layer: the blocks it concerns and its steps.
type plan struct {
	blocks []Block
	steps  []Step
}

// planFor is the suggestion's plan; false when it does not fit what the layer has.
func (p *plane) planFor(s suggestion) (plan, bool) {
	block := func(actor string) Block { return p.byActor[actor] }
	switch s.Kind {
	case "merge":
		return p.merge(s)
	case "rework":
		return p.rework(s.Steps)
	case opRemove:
		return p.removal(block(s.Actor))
	case opRename:
		b := block(s.Actor)
		return plan{[]Block{b}, []Step{renameStep(b, s.Title, s.Description)}}, b.ID != 0 && (b.Title != s.Title || s.Description != "")
	case opRetype:
		b := block(s.Actor)
		return plan{[]Block{b}, []Step{{Op: opRetype, Actor: b.ActorID, Title: b.Title, Role: s.Role}}}, b.ID != 0 && b.takes(s.Role)
	}
	from, to := block(s.From), block(s.To)
	between := p.between(from, to)
	if from.ID == 0 || to.ID == 0 || len(between) != 1 {
		return plan{}, false
	}
	label := between[0].Label
	if s.Kind == "insert" {
		return plan{[]Block{from, to}, []Step{
			{Op: opCreate, Key: newKey, Role: s.Role, Near: s.From, Purpose: s.Title, Title: s.Title},
			linkStep(s.From, newKey, label), linkStep(newKey, s.To, ""), unlinkStep(s.From, s.To),
		}}, true
	}
	next := block(s.NewTo)
	if next.ID == 0 || next.ID == from.ID || next.ID == to.ID || len(p.between(from, next)) > 0 {
		return plan{}, false
	}
	return plan{[]Block{from, to, next}, []Step{linkStep(s.From, s.NewTo, label), unlinkStep(s.From, s.To)}}, true
}

// removal: a step goes and the ones before it lead straight on; a block with several ways out has no
// such detour. A block that calls a flowchart stays: nothing would tell that the call is gone with it.
func (p *plane) removal(b Block) (plan, bool) {
	out := p.out[b.ID]
	if b.ID == 0 || b.Calls || b.role() == terminal || len(out) != 1 || out[0].Target == b.ID {
		return plan{}, false
	}
	detours, ok := p.rejoin(p.in[b.ID], out[0].Target)
	return plan{[]Block{b}, append(detours, removeStep(b))}, ok
}

// merge: the first block stays under the new title and takes over the links of the others, which go.
func (p *plane) merge(s suggestion) (plan, bool) {
	var members []Block
	inside := idSet{}
	for n, actor := range append([]string{s.Keep}, s.Drops...) {
		b := p.byActor[actor]
		// Two decisions, or a Start with a step, do not make one block, and a call goes with the block that
		// makes it.
		if b.ID == 0 || n > 0 && b.Calls || inside[b.ID] || b.role() == terminal || b.role() == decision {
			return plan{}, false
		}
		inside[b.ID] = true
		members = append(members, b)
	}
	keep := members[0]
	var incoming []Link
	var onward *Link
	leads := idSet{}
	for _, k := range p.layer.flow() {
		switch {
		case inside[k.Target] && !inside[k.Source] && k.Target != keep.ID:
			incoming = append(incoming, k)
		case inside[k.Source] && !inside[k.Target]:
			leads[k.Target] = true
			if onward == nil || k.Source == keep.ID && onward.Source != keep.ID {
				onward = &k
			}
		}
	}
	joined, ok := p.rejoin(incoming, keep.ID)
	// One step leads to one next step.
	if !ok || len(leads) > 1 {
		return plan{}, false
	}
	var steps []Step
	if keep.Title != s.Title || s.Description != "" {
		steps = append(steps, renameStep(keep, s.Title, s.Description))
	}
	steps = append(steps, joined...)
	if onward != nil && onward.Source != keep.ID {
		next := p.byActor[p.blocks[onward.Target].ActorID]
		if next.ID == 0 {
			return plan{}, false
		}
		steps = append(steps, linkStep(keep.ActorID, next.ActorID, onward.Label))
	}
	for _, b := range members[1:] {
		steps = append(steps, removeStep(b))
	}
	return plan{members, steps}, true
}

// rejoin is the links that lead to target in place of these; a link already there is not made twice.
// false when two answers of one decision would then lead to the same block, or a link would lead to
// its own block, or an end of one cannot be named.
func (p *plane) rejoin(links []Link, target int64) ([]Step, bool) {
	to := p.byActor[p.blocks[target].ActorID]
	if to.ID == 0 {
		return nil, false
	}
	joined := map[int64]string{}
	for _, k := range p.in[target] {
		joined[k.Source] = k.Label
	}
	var steps []Step
	for _, k := range links {
		from := p.byActor[p.blocks[k.Source].ActorID]
		label, there := joined[k.Source]
		if from.ID == 0 || k.Source == target || there && label != k.Label {
			return nil, false
		}
		if !there {
			joined[k.Source] = k.Label
			steps = append(steps, linkStep(from.ActorID, to.ActorID, k.Label))
		}
	}
	return steps, true
}

// reworkOrder is what each change is applied after: a new link before the one it replaces goes, a
// block last.
var reworkOrder = []string{opLink, opLabel, opRename, opUnlink, opRemove}

// rework is a simplification that takes several changes at once — a check asked twice, branches that
// do the same — or false when any of them does not fit the layer: half a rework is another algorithm.
// It makes no new block and changes no type; insert and retype are for those.
func (p *plane) rework(changes []change) (plan, bool) {
	gone, named := map[string]bool{}, map[string]bool{}
	for _, c := range changes {
		gone[c.Actor] = gone[c.Actor] || c.Op == opRemove
	}
	var done plan
	changed := func(b Block) {
		if !slices.ContainsFunc(done.blocks, func(known Block) bool { return known.ID == b.ID }) {
			done.blocks = append(done.blocks, b)
		}
	}
	for _, c := range changes {
		name := c.Actor + "\n" + c.From + "\n" + c.To
		if named[name] {
			return plan{}, false
		}
		named[name] = true
		var step *Step
		var subject Block
		var ok bool
		if c.Op == opRename || c.Op == opRemove {
			subject = p.byActor[c.Actor]
			step, ok = p.changeBlock(c, subject)
		} else {
			subject = p.byActor[c.From]
			step, ok = p.changeLink(c, gone[c.From] || gone[c.To])
		}
		if !ok {
			return plan{}, false
		}
		if step != nil {
			changed(subject)
			done.steps = append(done.steps, *step)
		}
	}
	slices.SortStableFunc(done.steps, func(a, b Step) int {
		return slices.Index(reworkOrder, a.Op) - slices.Index(reworkOrder, b.Op)
	})
	return done, len(done.steps) > 0 && !p.forks(done.steps)
}

// changeBlock is the step of a change to a block; none when nothing would change.
func (p *plane) changeBlock(c change, b Block) (*Step, bool) {
	switch {
	case b.ID == 0:
		return nil, false
	case c.Op == opRemove:
		step := removeStep(b)
		// A Start stays; an End goes when nothing leads to it any more; a block that calls a flowchart stays.
		return &step, !b.Calls && (b.role() != terminal || len(p.out[b.ID]) == 0)
	case b.Title == c.Title && c.Description == "":
		return nil, true
	}
	step := renameStep(b, c.Title, c.Description)
	return &step, true
}

// changeLink is the step of a change to a link; none when nothing would change or the link goes with
// its block (leaves).
func (p *plane) changeLink(c change, leaves bool) (*Step, bool) {
	from, to := p.byActor[c.From], p.byActor[c.To]
	if from.ID == 0 || to.ID == 0 || from.ID == to.ID {
		return nil, false
	}
	there := p.between(from, to)
	if c.Op == opLink {
		step := linkStep(c.From, c.To, c.Label)
		return &step, !leaves && len(there) == 0 && p.keys[from.ID] == p.keys[to.ID]
	}
	if len(there) != 1 || c.Op == opLabel && leaves {
		return nil, false
	}
	was := strings.TrimSpace(there[0].Label)
	switch {
	case c.Op == opUnlink && leaves, c.Op == opLabel && was == c.Label:
		return nil, true
	case c.Op == opUnlink:
		step := unlinkStep(c.From, c.To)
		return &step, true
	}
	return &Step{Op: opLabel, From: c.From, To: c.To, Label: c.Label, Was: was}, true
}

// forks: a plain step gets a second way out, which no rule would notice.
func (p *plane) forks(steps []Step) bool {
	after := p.partOf([][]Step{steps}).layer.apply(steps)
	leads := after.leads()
	return slices.ContainsFunc(after.Blocks, func(b Block) bool {
		return b.role() != decision && len(leads[b.ID]) > max(1, len(p.leads[b.ID]))
	})
}
