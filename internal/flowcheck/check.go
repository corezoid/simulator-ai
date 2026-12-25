package flowcheck

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// Version is the version of Result's format.
const Version = 1

const (
	// MaxResultBytes bounds a Result in JSON: an agent repeats it in its own answer, beside everything
	// else it has to say there.
	MaxResultBytes = 40 << 10
	// maxItemBlocks bounds the blocks one item lists (a loop may be thousands long), maxIDs each of the
	// lists of the whole layer.
	maxItemBlocks = 50
	maxIDs        = 400
	// maxPairWork bounds the blocks judged to find the pairs that do not go together. Past it a pair is
	// only looked at for touching the same blocks; Verify judges what is approved as a whole anyway.
	maxPairWork = 2_000_000
)

// Result is the list of a layer: the broken rules and the suggestions that fit, each with the steps
// that carry it out.
type Result struct {
	Version int    `json:"version"`
	Counts  Counts `json:"counts"`
	// Partial: a block of the flowcharts is closed to the caller, or the layer was not read whole. No
	// item has steps then: a fix may break what is not seen.
	Partial bool `json:"partial"`
	// Starts, Ends and SkipLinks (the links no flow goes along) are laIds.
	Starts    []int64 `json:"starts"`
	Ends      []int64 `json:"ends"`
	SkipLinks []int64 `json:"skipLinks"`
	Items     []Item  `json:"items"`
}

// Counts of a Result: Issues and Suggestions are all that were found and accepted, Items what the list holds,
// LeftOut what did not fit it by size.
type Counts struct {
	Flowcharts  int `json:"flowcharts"`
	Blocks      int `json:"blocks"`
	Issues      int `json:"issues"`
	Suggestions int `json:"suggestions"`
	Items       int `json:"items"`
	LeftOut     int `json:"leftOut"`
}

// BlockRef names a block; one that is not on the layer yet has no laId.
type BlockRef struct {
	LaID    int64  `json:"laId,omitempty"`
	ActorID string `json:"actorId"`
}

// Item is a broken rule (id r…, words in Params) or a suggestion (id s…, words in Headline and Why).
type Item struct {
	ID     string `json:"id"`
	RuleID string `json:"ruleId"`
	// Blocks it concerns, the first the one a trace walks to.
	Blocks           []BlockRef        `json:"blocks"`
	Params           map[string]string `json:"params,omitempty"`
	Headline         string            `json:"headline,omitempty"`
	Why              string            `json:"why,omitempty"`
	ChangesBehaviour bool              `json:"changesBehaviour"`
	// Steps that carry it out; none — there is no automatic fix.
	Steps []Step `json:"steps"`
	// ConflictsWith are the items that cannot be approved together with this one.
	ConflictsWith []string `json:"conflictsWith"`
}

// Dropped is a suggestion that did not make the list, by its own id, else its place among them.
type Dropped struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// The reasons.
const (
	Invalid   = "invalid"   // of no known kind, or a field is missing
	Stale     = "stale"     // it does not fit what the layer has
	Duplicate = "duplicate" // the same steps are in the list already
	Breaks    = "breaks"    // the flowchart would have an error it does not have now
)

// Unread is the answer for a layer that was not read whole: on a part of it the rules would tell of
// errors that are not there.
func Unread() Result {
	return Result{Version: Version, Partial: true, Starts: []int64{}, Ends: []int64{}, SkipLinks: []int64{}, Items: []Item{}}
}

// Check judges a scope of a layer (Layer.Scope) and adds the suggestions that fit it.
func Check(l Layer, suggestions []json.RawMessage) (Result, []Dropped) {
	r := Unread()
	r.Partial = l.Closed()
	dropped := []Dropped{}
	drop := func(s suggestion, n int, reason string) {
		dropped = append(dropped, Dropped{cmp.Or(s.ID, fmt.Sprint(n+1)), reason})
	}
	a := check(l, false)
	if a == nil {
		for n, raw := range suggestions {
			s, _ := readSuggestion(raw)
			drop(s, n, Stale)
		}
		return r, dropped
	}
	r.Starts, r.Ends, r.SkipLinks = firstIDs(a.starts), firstIDs(a.ends), firstIDs(l.CallLinks())
	p := newPlane(l, a)
	for n, i := range a.issues {
		r.Items = append(r.Items, Item{ID: fmt.Sprintf("r%d", n+1), RuleID: i.rule, Blocks: p.refs(i.blocks), Params: i.params,
			ChangesBehaviour: rules[i.rule].changes, Steps: p.fix(i)})
	}
	for n, raw := range suggestions {
		s, ok := readSuggestion(raw)
		if !ok {
			drop(s, n, Invalid)
			continue
		}
		plan, ok := p.planFor(s)
		switch {
		case !ok:
			drop(s, n, Stale)
		case slices.ContainsFunc(r.Items, func(known Item) bool { return reflect.DeepEqual(known.Steps, plan.steps) }):
			drop(s, n, Duplicate)
		case p.breaks(plan.steps):
			drop(s, n, Breaks)
		default:
			ids := make([]int64, len(plan.blocks))
			for i, b := range plan.blocks {
				ids[i] = b.ID
			}
			r.Items = append(r.Items, Item{ID: fmt.Sprintf("s%d", n+1), RuleID: "ai." + s.Kind, Blocks: p.refs(ids), Headline: s.Headline,
				Why: s.Why, ChangesBehaviour: s.ChangesBehaviour, Steps: plan.steps})
		}
	}
	issues := len(a.issues)
	r.Counts = Counts{Flowcharts: a.flowcharts, Blocks: a.blocks, Issues: issues, Suggestions: len(r.Items) - issues}
	for i := range r.Items {
		if r.Partial || r.Items[i].Steps == nil {
			r.Items[i].Steps = []Step{}
		}
	}
	r.fit(p)
	return r, dropped
}

func firstIDs(ids []int64) []int64 {
	return append([]int64{}, ids[:min(len(ids), maxIDs)]...)
}

func (p *plane) refs(ids []int64) []BlockRef {
	refs := []BlockRef{}
	for _, id := range ids[:min(len(ids), maxItemBlocks)] {
		refs = append(refs, BlockRef{LaID: max(id, 0), ActorID: p.blocks[id].ActorID})
	}
	return refs
}

func size(v any) int {
	b, _ := json.Marshal(v) //nolint:errchkjson // plain data
	return len(b)
}

// fit keeps the items that fit MaxResultBytes, from the first, and finds which of them do not go
// together.
func (r *Result) fit(p *plane) {
	items := r.Items
	r.Items = []Item{}
	left := MaxResultBytes - size(r) - 100 // the counts still grow
	kept := 0
	for ; kept < len(items); kept++ {
		items[kept].ConflictsWith = []string{}
		if left -= size(items[kept]) + 1; left < 0 {
			break
		}
	}
	r.Items = items[:kept]
	p.findConflicts(r.Items)
	for {
		r.Counts.Items, r.Counts.LeftOut = len(r.Items), len(items)-len(r.Items)
		if size(r) <= MaxResultBytes {
			return
		}
		last := r.Items[len(r.Items)-1].ID
		r.Items = r.Items[:len(r.Items)-1]
		for i := range r.Items {
			r.Items[i].ConflictsWith = slices.DeleteFunc(r.Items[i].ConflictsWith, func(id string) bool { return id == last })
		}
	}
}

// findConflicts tells of each pair that cannot be approved together: one undoes what the other counts
// on, or the two leave an error neither leaves alone. The fixes of two broken rules only add what is
// missing, so for them the first is enough.
func (p *plane) findConflicts(items []Item) {
	type side struct {
		touch     touch
		charts    idSet
		structure bool
		suggested bool
	}
	sides := make([]side, len(items))
	for i, item := range items {
		sides[i] = side{touched(item.Steps), p.chartsOf(item.Steps), p.changesStructure(item.Steps), strings.HasPrefix(item.RuleID, "ai.")}
	}
	// The suggestions' pairs first: the bound of the work is met by the rules' fixes, if at all.
	for i := len(items) - 1; i >= 0; i-- {
		for j := len(items) - 1; j > i; j-- {
			a, b := sides[i], sides[j]
			conflict := collide(a.touch, b.touch)
			if !conflict && (a.suggested || b.suggested) && a.structure && b.structure && meet(a.charts, b.charts) && p.work < maxPairWork {
				conflict = p.breaks(items[i].Steps, items[j].Steps)
			}
			if conflict {
				items[i].ConflictsWith = append(items[i].ConflictsWith, items[j].ID)
				items[j].ConflictsWith = append(items[j].ConflictsWith, items[i].ID)
			}
		}
	}
	at := make(map[string]int, len(items))
	for i, item := range items {
		at[item.ID] = i
	}
	for i := range items {
		slices.SortFunc(items[i].ConflictsWith, func(a, b string) int { return at[a] - at[b] })
	}
}

// changesStructure: the steps do more than put other words in a block.
func (p *plane) changesStructure(steps []Step) bool {
	return slices.ContainsFunc(steps, func(s Step) bool {
		was := p.byActor[s.Actor]
		to := was
		to.Title = s.To
		return s.Op != opRename || was.role() != to.role() || was.saysStart() != to.saysStart() || was.saysEnd() != to.saysEnd()
	})
}

type actors map[string]bool

// touch is what steps touch, by actor id: blocks they name, take away, give another look, or lead
// elsewhere. A block still to come is the steps' own.
type touch struct{ uses, gone, looks, leaves actors }

func touched(steps []Step) touch {
	t := touch{actors{}, actors{}, actors{}, actors{}}
	own := actors{}
	use := func(actor string, also ...actors) {
		if !own[actor] {
			for _, set := range append(also, t.uses) {
				set[actor] = true
			}
		}
	}
	for _, s := range steps {
		switch s.Op {
		case opCreate:
			own[s.Key] = true
			use(s.Near)
		case opRemove:
			use(s.Actor, t.gone)
		case opRename, opRetype:
			use(s.Actor, t.looks)
		default:
			use(s.From, t.leaves)
			use(s.To)
		}
	}
	return t
}

func meet[K comparable](a, b map[K]bool) bool {
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}

// collide: one would undo what the other counts on — the same block or the same way out.
func collide(a, b touch) bool {
	return meet(a.gone, b.uses) || meet(b.gone, a.uses) || meet(a.looks, b.looks) || meet(a.leaves, b.leaves)
}

// chartsOf is the flowcharts the steps change.
func (p *plane) chartsOf(steps []Step) idSet {
	set := idSet{}
	for actor := range touched(steps).uses {
		if b, ok := p.byActor[actor]; ok {
			set[p.keys[b.ID]] = true
		}
	}
	return set
}

// part is some flowcharts of the layer, judged as they are now.
type part struct {
	layer          Layer
	now            errata
	startElsewhere bool
}

// partOf is the flowcharts these changes are made in: what stands in the others does not depend on
// them, and a layer may hold hundreds. One that stands apart may be the End of any of them: it is always
// among them, and a change of it is judged on them all.
func (p *plane) partOf(changes [][]Step) *part {
	charts := p.chartsOf(slices.Concat(changes...))
	apart := func(key int64) bool { return p.loose[key] || !p.joined[key] }
	with := p.loose
	if slices.ContainsFunc(keysOf(charts), apart) {
		with = p.all
	}
	for key := range with {
		charts[key] = true
	}
	return p.judged(charts)
}

// judged is these flowcharts, their notes too, with what is wrong in them now.
func (p *plane) judged(charts idSet) *part {
	keys := keysOf(charts)
	name := fmt.Sprint(keys)
	if p.parts[name] != nil {
		return p.parts[name]
	}
	kept := idSet{}
	for _, b := range p.layer.Blocks {
		kept[b.ID] = charts[p.keys[b.ID]]
	}
	made := &part{layer: p.layer.withNotes(kept, p.notes)}
	for key := range p.startsOf {
		made.startElsewhere = made.startElsewhere || !charts[key]
	}
	if now := check(made.layer, made.startElsewhere); now != nil {
		made.now = errataOf(now.issues)
	}
	p.parts[name] = made
	return made
}

// newIssues is the errors these changes, all made, would leave that are not there now: each may be
// fine alone and not beside another. A layer with no block left to judge is one too. The layer it
// answers with is as it would be, whole or in part.
func (p *plane) newIssues(changes ...[]Step) ([]issue, Layer) {
	steps := changes[0]
	if len(changes) > 1 {
		steps = joinSteps(changes, nil)
	}
	fresh, after := p.freshIn(p.partOf(changes), steps)
	if len(fresh) > 0 {
		// A cut-off piece that is taken off leaves its part empty, or with a lone End, and the layer whole.
		return p.freshIn(p.judged(p.all), steps)
	}
	return fresh, after
}

func (p *plane) freshIn(part *part, steps []Step) ([]issue, Layer) {
	after := part.layer.apply(steps)
	p.work += len(after.Blocks)
	found := check(after, part.startElsewhere)
	if found == nil {
		return []issue{{rule: LayerEmpty}}, after
	}
	return part.now.fresh(found.issues), after
}

func (p *plane) breaks(changes ...[]Step) bool {
	fresh, _ := p.newIssues(changes...)
	return len(fresh) > 0
}

// joinSteps is the steps of several changes as one list: a new block's key is its change's own, so the
// same key in two is told apart, by the change's name or else its place.
func joinSteps(changes [][]Step, names []string) []Step {
	var all []Step
	for n, steps := range changes {
		name := fmt.Sprint(n + 1)
		if n < len(names) {
			name = names[n]
		}
		own := map[string]string{}
		for _, s := range steps {
			if s.Op == opCreate {
				own[s.Key] = name + ":" + s.Key
			}
		}
		for _, s := range steps {
			s.Key, s.From = cmp.Or(own[s.Key], s.Key), cmp.Or(own[s.From], s.From)
			if s.Op != opRename {
				s.To = cmp.Or(own[s.To], s.To)
			}
			all = append(all, s)
		}
	}
	return all
}

// Approved is an item somebody approved, as Result gave it.
type Approved struct {
	ID    string `json:"id"`
	Steps []Step `json:"steps"`
}

// Verdict is whether the approved items can all be carried out: the ones in Stale no longer fit the
// layer, or are done already, and are left out of the rest. Conflicts are the pairs of the others that
// undo each other, and with none, NewIssues the errors they would leave together. Not Holds with
// neither: every item is stale, or the layer is not seen whole.
type Verdict struct {
	Holds     bool        `json:"holds"`
	Partial   bool        `json:"partial"`
	Stale     []string    `json:"stale"`
	Conflicts [][2]string `json:"conflicts"`
	NewIssues []NewIssue  `json:"newIssues"`
}

// UnreadVerdict is the verdict on a layer that was not read whole.
func UnreadVerdict() Verdict {
	return Verdict{Partial: true, Stale: []string{}, Conflicts: [][2]string{}, NewIssues: []NewIssue{}}
}

// NewIssue is an error that is not there now; a block to be created is named by its item and key.
type NewIssue struct {
	RuleID string            `json:"ruleId"`
	Blocks []BlockRef        `json:"blocks"`
	Params map[string]string `json:"params,omitempty"`
}

// maxNewIssues bounds the errors, and the pairs, a verdict lists: one is enough to write nothing.
const maxNewIssues = 20

// Verify judges the approved items together, before the first of them is written. The layer is the
// whole one (Scope of no actors): on the flowcharts of actorIDs alone a block taken off may be the last.
// Those, and the ones the steps name, only tell whether what matters is seen.
func Verify(l Layer, actorIDs []string, approved []Approved) (Verdict, error) {
	v := UnreadVerdict()
	for _, item := range approved {
		if item.ID == "" || len(item.Steps) == 0 {
			return v, fmt.Errorf("approved item %q: id and steps are required", item.ID)
		}
		for n, s := range item.Steps {
			if err := s.valid(); err != nil {
				return v, fmt.Errorf("approved item %q, step %d: %w", item.ID, n+1, err)
			}
		}
	}
	seen := l
	if len(actorIDs) > 0 {
		for _, item := range approved {
			actorIDs = slices.AppendSeq(slices.Clip(actorIDs), maps.Keys(touched(item.Steps).uses))
		}
		seen, _ = l.around(actorIDs)
	}
	v.Partial = seen.Closed()
	a := check(l, false)
	if a == nil {
		a = &audit{}
	}
	p := newPlane(l, a)
	var changes [][]Step
	var names []string
	for _, item := range approved {
		if p.fits(item.Steps) {
			changes = append(changes, item.Steps)
			names = append(names, item.ID)
		} else {
			v.Stale = append(v.Stale, item.ID)
		}
	}
	if v.Partial || len(changes) == 0 {
		return v, nil
	}
	touches := make([]touch, len(changes))
	for i, steps := range changes {
		touches[i] = touched(steps)
	}
	for i := range touches {
		for j := i + 1; j < len(touches) && len(v.Conflicts) < maxNewIssues; j++ {
			if collide(touches[i], touches[j]) {
				v.Conflicts = append(v.Conflicts, [2]string{names[i], names[j]})
			}
		}
	}
	if len(v.Conflicts) > 0 {
		// On paper the second of a pair would change what is not there any more, and no rule would notice.
		return v, nil
	}
	// Joined here already, so that a new block is told by its item.
	fresh, after := p.newIssues(joinSteps(changes, names))
	then := plane{blocks: map[int64]Block{}}
	for _, b := range after.Blocks {
		then.blocks[b.ID] = b
	}
	for _, i := range fresh[:min(len(fresh), maxNewIssues)] {
		v.NewIssues = append(v.NewIssues, NewIssue{RuleID: i.rule, Blocks: then.refs(i.blocks), Params: i.params})
	}
	v.Holds = len(fresh) == 0
	return v, nil
}

// answered: the decision gives this answer already, on a way these steps leave as it is. A step that
// leads it to a new block was carried out then: the block is on the layer, under an id of its own. Steps
// that also take a link of the decision away need no such sign: carried out, they miss that link.
func (p *plane) answered(from Block, label string, steps []Step) bool {
	said := func(label string) string { return strings.ToLower(strings.TrimSpace(label)) }
	isUnlinked := slices.ContainsFunc(steps, func(s Step) bool { return s.Op == opUnlink && s.From == from.ActorID })
	return from.role() == decision && said(label) != "" && !isUnlinked && slices.ContainsFunc(p.leads[from.ID], func(k Link) bool {
		to := p.blocks[k.Target].ActorID
		return said(k.Label) == said(label) && !slices.ContainsFunc(steps, func(s Step) bool {
			return s.Op == opLabel && s.From == from.ActorID && s.To == to || s.Op == opRemove && s.Actor == to
		})
	})
}

// fits: the layer still has what the steps were planned for.
func (p *plane) fits(steps []Step) bool {
	own := actors{}
	block := func(actor string) (Block, bool) {
		b, ok := p.byActor[actor]
		return b, ok || own[actor]
	}
	return !slices.ContainsFunc(steps, func(s Step) bool {
		switch s.Op {
		case opCreate:
			own[s.Key] = true
			_, ok := block(s.Near)
			return !ok
		case opRemove, opRename, opRetype:
			b, ok := p.byActor[s.Actor]
			return !ok || s.Title != "" && s.Title != b.Title || s.Op == opRemove && b.Calls || s.Op == opRetype && !b.takes(s.Role)
		}
		from, hasFrom := block(s.From)
		to, hasTo := block(s.To)
		if !hasFrom || !hasTo {
			return true
		}
		there := p.between(from, to)
		switch s.Op {
		case opLink:
			return from.ID != 0 && to.ID != 0 && len(there) > 0 || to.ID == 0 && p.answered(from, s.Label, steps)
		case opLabel:
			return !slices.ContainsFunc(there, func(k Link) bool { return strings.TrimSpace(k.Label) == strings.TrimSpace(s.Was) })
		}
		return len(there) == 0
	})
}
