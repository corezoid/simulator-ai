package flowcheck

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// The operations of a step.
const (
	opCreate = "createBlock"
	opLink   = "link"
	opLabel  = "label"
	opUnlink = "unlink"
	opRemove = "remove"
	opRename = "rename"
	opRetype = "retype"
)

// Step is one write of a fix. Blocks are named by actor id, a block the fix creates by its Key.
//
//	createBlock  Key, Role, Near (the block it stands next to), Purpose, Title?, Cell?
//	link         From, To, Label?
//	label        From, To, Label, Was? (the label it replaces; none: the link had none)
//	unlink       From, To
//	remove       Actor, Title: the placement goes with its links, the actor stays
//	rename       Actor, Title, To, Description?: the actor's own title, so on every layer it is on
//	retype       Actor, Title, Role: the same actor as another block
//
// Title beside an Actor is the title the check saw.
type Step struct {
	Op          string `json:"op"`
	Key         string `json:"key,omitempty"`
	Near        string `json:"near,omitempty"`
	Cell        string `json:"cell,omitempty"`
	Purpose     string `json:"purpose,omitempty"`
	Actor       string `json:"actor,omitempty"`
	Title       string `json:"title,omitempty"`
	Role        string `json:"role,omitempty"`
	From        string `json:"from,omitempty"`
	To          string `json:"to,omitempty"`
	Label       string `json:"label,omitempty"`
	Was         string `json:"was,omitempty"`
	Description string `json:"description,omitempty"`
}

// stepRole is a block's role as a step names it, and the platform's block id it stands for.
type stepRole struct {
	role    role
	blockID string
}

var stepRoles = map[string]stepRole{
	"process": {process, "process"}, "decision": {decision, "decision"}, "io": {data, "data"},
	"start": {terminal, "startStop"}, "call": {call, "predefinedProcess"},
}

func (s Step) valid() error {
	missing := func(values ...string) bool { return slices.Contains(values, "") }
	bad := false
	switch s.Op {
	case opCreate:
		bad = missing(s.Key, s.Near) || s.Purpose == "" && s.Title == "" || stepRoles[s.Role].blockID == ""
	case opLink, opUnlink:
		bad = missing(s.From, s.To)
	case opLabel:
		bad = missing(s.From, s.To, s.Label)
	case opRemove:
		bad = missing(s.Actor)
	case opRename:
		bad = missing(s.Actor, s.To)
	case opRetype:
		bad = missing(s.Actor) || stepRoles[s.Role].blockID == ""
	default:
		return fmt.Errorf("unknown op %q", s.Op)
	}
	if bad {
		return errors.New("a field of " + s.Op + " is missing or not one it takes")
	}
	return nil
}

func linkStep(from, to, label string) Step { return Step{Op: opLink, From: from, To: to, Label: label} }
func unlinkStep(from, to string) Step      { return Step{Op: opUnlink, From: from, To: to} }
func removeStep(b Block) Step              { return Step{Op: opRemove, Actor: b.ActorID, Title: b.Title} }
func renameStep(b Block, to, description string) Step {
	return Step{Op: opRename, Actor: b.ActorID, Title: b.Title, To: to, Description: description}
}

// apply is the layer as it would be after these steps, on paper only. A block to come gets a negative
// id, its key as its actor.
func (l Layer) apply(steps []Step) Layer {
	blocks, links := slices.Clone(l.Blocks), slices.Clone(l.Links)
	at := make(map[string]int, len(blocks))
	for i, b := range blocks {
		if _, known := at[b.ActorID]; !known {
			at[b.ActorID] = i
		}
	}
	idOf := func(actor string) int64 {
		if i, ok := at[actor]; ok {
			return blocks[i].ID
		}
		return 0
	}
	change := func(actor string, to func(*Block)) {
		if i, ok := at[actor]; ok {
			to(&blocks[i])
		}
	}
	gone := idSet{0: true}
	for n, s := range steps {
		source, target := idOf(s.From), idOf(s.To)
		between := func(k Link) bool { return k.isFlow() && k.Source == source && k.Target == target }
		switch s.Op {
		case opCreate:
			at[s.Key] = len(blocks)
			blocks = append(blocks, Block{ID: int64(-1 - n), ActorID: s.Key, Title: cmp.Or(s.Title, s.Purpose), BlockID: stepRoles[s.Role].blockID})
		case opRemove:
			gone[idOf(s.Actor)] = true
		case opRename:
			change(s.Actor, func(b *Block) { b.Title = s.To })
		case opRetype:
			change(s.Actor, func(b *Block) { *b = b.retyped(s.Role) })
		case opLink:
			links = append(links, Link{ID: int64(-1 - n), Source: source, Target: target, Label: s.Label})
		case opUnlink:
			links = slices.DeleteFunc(links, between)
		case opLabel:
			for i, k := range links {
				if between(k) && strings.TrimSpace(k.Label) == strings.TrimSpace(s.Was) {
					links[i].Label = s.Label
				}
			}
		}
	}
	return Layer{Blocks: blocks, Links: links}.part(func(id int64) bool { return !gone[id] }).placed()
}

// answers are the two answers of a yes-or-no question, in each language a flowchart was met in.
var answers = [][2]string{{"yes", "no"}, {"так", "ні"}, {"да", "нет"}, {"true", "false"}}

// otherAnswer is the other answer of a two-way decision, in the words of the one it has; "" — that
// one is no yes or no.
func otherAnswer(label string) string {
	said := strings.ToLower(label)
	for _, pair := range answers {
		for i, word := range pair {
			if word != said {
				continue
			}
			other := pair[1-i]
			if label == said {
				return other
			}
			first := []rune(other)
			return strings.ToUpper(string(first[:1])) + string(first[1:])
		}
	}
	return ""
}

// plane is a checked layer, looked up by block.
type plane struct {
	layer    Layer
	audit    *audit
	blocks   map[int64]Block
	byActor  map[string]Block // what a step may name: seen, and on the layer once
	out, in  map[int64][]Link // flow links
	leads    map[int64][]Link // of them, the ones that lead on: to no note
	notes    idSet
	keys     map[int64]int64
	endOf    map[int64]Block // the one End of a flowchart a dead end may be led to
	parts    map[string]*part
	joined   idSet // the flowcharts with a link of their own
	loose    idSet // of them, the ones a Start, an End or an unseen block stands apart in: it counts for every other
	all      idSet
	startsOf map[int64]bool // the flowcharts with a Start
	work     int            // blocks judged for pairs so far
}

func newPlane(l Layer, a *audit) *plane {
	p := &plane{layer: l, audit: a, blocks: map[int64]Block{}, byActor: map[string]Block{}, out: map[int64][]Link{}, in: map[int64][]Link{}, leads: l.leads(),
		endOf: map[int64]Block{}, parts: map[string]*part{}, joined: idSet{}, startsOf: map[int64]bool{}, loose: idSet{}, all: idSet{}}
	p.keys, p.notes = l.flowcharts()
	for _, b := range l.Blocks {
		p.blocks[b.ID] = b
		if b.Aside == "" && !b.Repeated {
			p.byActor[b.ActorID] = b
		}
	}
	for _, k := range l.flow() {
		p.out[k.Source] = append(p.out[k.Source], k)
		p.in[k.Target] = append(p.in[k.Target], k)
		if key := p.keys[k.Source]; key == p.keys[k.Target] {
			p.joined[key] = true
		}
	}
	for _, b := range l.Blocks {
		p.all[p.keys[b.ID]] = true
		if (b.role() == terminal || b.aside() == Unseen) && p.standsApart(b.ID) {
			p.loose[p.keys[b.ID]] = true
		}
	}
	for _, id := range a.starts {
		p.startsOf[p.keys[id]] = true
	}
	ends := map[int64]int{}
	for _, id := range a.ends {
		// An End that something still leaves would lead a dead end into whatever is wrong there.
		if b, named := p.byActor[p.blocks[id].ActorID]; named && len(p.leads[id]) == 0 {
			key := p.keys[id]
			ends[key]++
			p.endOf[key] = b
		}
	}
	// Which of several is meant would be a guess: one may be the End of an error.
	maps.DeleteFunc(p.endOf, func(key int64, _ Block) bool { return ends[key] > 1 })
	return p
}

// standsApart: the block is linked to nothing, or to notes only.
func (p *plane) standsApart(id int64) bool {
	return len(p.leads[id]) == 0 && !slices.ContainsFunc(p.in[id], func(k Link) bool { return !p.notes[k.Source] })
}

func (p *plane) between(from, to Block) []Link {
	return slices.DeleteFunc(slices.Clone(p.out[from.ID]), func(k Link) bool { return k.Target != to.ID })
}

// fix is the steps that mend a broken rule; none — the rule has no one structural fix here.
func (p *plane) fix(i issue) []Step {
	if len(i.blocks) == 0 {
		return nil
	}
	subject := p.blocks[i.blocks[0]]
	steps := p.fixOf(i.rule, subject)
	for _, s := range steps {
		for _, actor := range []string{s.Near, s.Actor, s.From, s.To} {
			// The text of a rename is in To, and no rule renames.
			if _, known := p.byActor[actor]; actor != "" && !known && actor != newKey {
				return nil
			}
		}
	}
	return steps
}

// newKey names the one block a fix creates.
const newKey = "n1"

func (p *plane) fixOf(rule string, subject Block) []Step {
	actor := subject.ActorID
	leaving := p.leads[subject.ID]
	// The End of the block's own flowchart: a link to another one's would join the two.
	end, hasEnd := p.endOf[p.keys[subject.ID]]
	switch rule {
	case DecisionOneBranch:
		label := otherAnswer(strings.TrimSpace(leaving[0].Label))
		if !hasEnd || label == "" {
			return nil
		}
		return []Step{
			{Op: opCreate, Key: newKey, Role: "process", Near: actor, Purpose: fmt.Sprintf("what the algorithm does on the «%s» branch of «%s»", label, subject.Title)},
			linkStep(actor, newKey, label), linkStep(newKey, end.ActorID, ""),
		}
	case DecisionUnlabelled:
		// Only the second answer of two is known for sure; any other label would be a guess.
		ways := slices.DeleteFunc(slices.Clone(leaving), func(k Link) bool { return p.blocks[k.Target].aside() == Foreign })
		if len(ways) != 2 {
			return nil
		}
		bare := slices.IndexFunc(ways, func(k Link) bool { return strings.TrimSpace(k.Label) == "" })
		label := otherAnswer(strings.TrimSpace(ways[1-bare].Label))
		if to := p.blocks[ways[bare].Target]; label != "" && to.Aside == "" {
			return []Step{{Op: opLabel, From: actor, To: to.ActorID, Label: label}}
		}
	case PathDeadEnd:
		// A decision needs two ways on, and which they are is not known.
		if hasEnd && p.audit.roles[subject.ID] != decision {
			return []Step{linkStep(actor, end.ActorID, "")}
		}
	case BlockIsolated:
		// The only End of the layer may be waiting for its links. A link to a note, or to the flowchart it
		// calls, tells that the block is wanted, and would go with it.
		if p.audit.roles[subject.ID] != terminal && !subject.Linked {
			return []Step{removeStep(subject)}
		}
	case BlockWrongType:
		said := map[string]bool{}
		for _, k := range leaving {
			said[strings.ToLower(strings.TrimSpace(k.Label))] = true
		}
		// Two equal answers would be the next error.
		if len(said) == len(leaving) && subject.takes("decision") {
			return []Step{{Op: opRetype, Actor: actor, Title: subject.Title, Role: "decision"}}
		}
	}
	return nil
}
