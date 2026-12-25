package flowcheck

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The rules. Breaks: it stops the algorithm or leaves its way open, so it comes first in the list;
// changes: the proposed fix changes what the algorithm does. The words of a rule are its reader's.
const (
	StartMissing       = "start.missing"
	StartMany          = "start.many"
	EndMissing         = "end.missing"
	BlockIsolated      = "block.isolated"
	BlockUnreachable   = "block.unreachable"
	PathDeadEnd        = "path.deadEnd"
	DecisionOneBranch  = "decision.oneBranch"
	DecisionUnlabelled = "decision.unlabelled"
	DecisionDuplicate  = "decision.duplicate"
	LoopNoExit         = "loop.noExit"
	BlockWrongType     = "block.wrongType"
	// LayerEmpty is no rule of a flowchart: a change would leave none.
	LayerEmpty = "layer.empty"
)

var rules = map[string]struct{ breaks, changes bool }{
	StartMissing: {true, true}, StartMany: {true, true}, EndMissing: {true, true},
	BlockIsolated: {false, false}, BlockUnreachable: {true, false}, PathDeadEnd: {true, true},
	DecisionOneBranch: {true, true}, DecisionUnlabelled: {false, false}, DecisionDuplicate: {true, true},
	LoopNoExit: {true, true}, BlockWrongType: {false, false},
}

// issue is one broken rule.
type issue struct {
	rule string
	// blocks it concerns; the first is the one a trace walks to. None: the whole flowchart.
	blocks []int64
	// params are the words its text quotes: a block's title, a branch's label, a count.
	params map[string]string
}

// key tells the same issue of the same blocks before and after a change.
func (i issue) key() string { return fmt.Sprint(i.rule, i.blocks) }

func (i issue) isMissing() bool { return i.rule == StartMissing || i.rule == EndMissing }

// errata is what is wrong already, to tell what a change adds. The same error may name other blocks
// after it: of a missing Start or End and of the Starts that are too many only the number counts, and a
// loop with a block of a known one is that loop.
type errata struct {
	known          map[string]bool
	missing, spare int
	looped         idSet
}

func errataOf(issues []issue) errata {
	e := errata{known: map[string]bool{}, looped: idSet{}}
	for _, i := range issues {
		e.known[i.key()] = true
		switch {
		case i.isMissing():
			e.missing++
		case i.rule == StartMany:
			e.spare += len(i.blocks)
		case i.rule == LoopNoExit:
			for _, id := range i.blocks {
				e.looped[id] = true
			}
		}
	}
	return e
}

// fresh is the issues that are not there yet.
func (e errata) fresh(issues []issue) []issue {
	spare, missing := errataOf(issues).spare, 0
	return slices.DeleteFunc(slices.Clone(issues), func(i issue) bool {
		switch {
		case i.isMissing():
			missing++
			return missing <= e.missing
		case i.rule == StartMany && spare <= e.spare:
			return true
		case i.rule == LoopNoExit:
			return slices.ContainsFunc(i.blocks, func(id int64) bool { return e.looped[id] })
		}
		return e.known[i.key()]
	})
}

// audit is a layer checked.
type audit struct {
	issues       []issue
	starts, ends []int64
	roles        map[int64]role
	// blocks and flowcharts count what was judged.
	blocks, flowcharts int
}

// checker holds what the rules read of one layer.
type checker struct {
	all             []Block // in reading order
	titles          map[int64]string
	roles           map[int64]role
	foreign, notes  idSet
	unseen          []int64
	onward, back    index
	branches        map[int64][]Link
	keys            map[int64]int64
	starts, ends    []int64
	isStart, isEnd  idSet
	reached         idSet
	order           []int64
	position        map[int64]int
	issues          []issue
	headless        func(key int64) bool
	startElsewhere  bool
	flowchartsCount int
}

// check judges a layer; nil when it holds no block a rule can judge. startElsewhere tells of a Start in
// a flowchart that was left out of l.
func check(l Layer, startElsewhere bool) *audit {
	c := newChecker(l)
	c.startElsewhere = startElsewhere
	judged := slices.DeleteFunc(slices.Clone(c.all), func(b Block) bool { return b.aside() != "" })
	if len(judged) == 0 {
		return nil
	}
	c.findEnds(judged)
	c.walk()
	c.checkFlowcharts(judged)
	c.checkStarts()
	entered := c.reached
	if len(c.unseen)+len(c.notes) > 0 {
		// What the algorithm may come to by a way no rule sees is not unreachable.
		entered = reach(slices.Concat(keysOf(c.reached), c.unseen, keysOf(c.notes)), c.onward)
	}
	for _, b := range judged {
		c.checkBlock(b, entered)
	}
	c.checkLoops()
	c.sortIssues()
	return &audit{issues: c.issues, starts: c.starts, ends: c.ends, roles: c.roles, blocks: len(judged), flowcharts: c.flowchartsCount}
}

func newChecker(l Layer) *checker {
	c := &checker{all: l.inReadingOrder(), titles: map[int64]string{}, roles: map[int64]role{}, foreign: idSet{},
		branches: map[int64][]Link{}, position: map[int64]int{}}
	c.keys, c.notes = l.flowcharts()
	for _, b := range c.all {
		c.titles[b.ID], c.roles[b.ID] = b.Title, b.role()
		switch b.aside() {
		case Unseen:
			c.unseen = append(c.unseen, b.ID)
		case Foreign:
			c.foreign[b.ID] = true
		}
	}
	var links []Link
	for _, k := range l.flow() {
		_, source := c.titles[k.Source]
		_, target := c.titles[k.Target]
		// A link to a note is no way on.
		if !source || !target || c.notes[k.Target] {
			continue
		}
		links = append(links, k)
		// Nor is one to a picture an answer, though the flow may pass through it.
		if !c.foreign[k.Target] {
			c.branches[k.Source] = append(c.branches[k.Source], k)
		}
	}
	c.onward, c.back = ways(links, onward), ways(links, back)
	return c
}

// isEntered: a note that points at a block is no way to it.
func (c *checker) isEntered(id int64) bool {
	return slices.ContainsFunc(c.back[id], func(from int64) bool { return !c.notes[from] })
}

func (c *checker) add(rule string, blocks []int64, params map[string]string) {
	if params == nil {
		params = map[string]string{}
	}
	if len(blocks) > 0 {
		params["block"] = cmp.Or(c.titles[blocks[0]], "…")
	}
	c.issues = append(c.issues, issue{rule: rule, blocks: blocks, params: params})
}

// findEnds. A Start: a terminal nothing flows into (or named so); an End: a terminal nothing leaves
// (or named so).
func (c *checker) findEnds(judged []Block) {
	c.isStart, c.isEnd = idSet{}, idSet{}
	var terminals, leads []Block
	for _, b := range judged {
		if c.roles[b.ID] != terminal {
			continue
		}
		terminals = append(terminals, b)
		if b.saysStart() {
			c.isStart[b.ID] = true
		}
		if len(c.onward[b.ID]) > 0 && !b.saysEnd() {
			leads = append(leads, b)
			if !c.isEntered(b.ID) {
				c.isStart[b.ID] = true
			}
		}
	}
	// A flowchart whose every block is entered: the loop comes back to its Start, which has a title of
	// its own.
	begun := idSet{}
	for _, b := range c.all {
		if c.isStart[b.ID] || len(c.onward[b.ID]) > 0 && !c.isEntered(b.ID) {
			begun[c.keys[b.ID]] = true
		}
	}
	for _, b := range leads {
		if key := c.keys[b.ID]; !begun[key] {
			begun[key] = true
			c.isStart[b.ID] = true
		}
	}
	for _, b := range terminals {
		switch {
		case c.isStart[b.ID]:
			c.starts = append(c.starts, b.ID)
		case b.saysEnd() || len(c.onward[b.ID]) == 0:
			c.ends = append(c.ends, b.ID)
			c.isEnd[b.ID] = true
		}
	}
}

// walk orders the blocks: one flowchart to its last block, then the next, and a decision's branches one
// after another, so the list of issues does not jump between them.
func (c *checker) walk() {
	starts := slices.Clone(c.starts)
	slices.Reverse(starts)
	c.order = farthestFirst(starts, c.onward)
	c.reached = setOf(c.order)
	for _, b := range c.all {
		if !c.reached[b.ID] {
			c.order = append(c.order, b.ID)
		}
	}
	for i, id := range c.order {
		c.position[id] = i
	}
}

// apart is the key of a block linked to nothing but notes: it is of no flowchart.
const apart = 0

func (c *checker) flowchartOf(id int64) int64 {
	if len(c.onward[id]) > 0 || c.isEntered(id) {
		return c.keys[id]
	}
	return apart
}

func (c *checker) flowchartsOf(ids []int64) idSet {
	set := idSet{}
	for _, id := range ids {
		set[c.flowchartOf(id)] = true
	}
	return set
}

// checkFlowcharts: every flowchart of the layer has a Start and an End of its own, unless they may be
// behind a block that is not seen or stand apart: then the blocks themselves say what is wrong.
func (c *checker) checkFlowcharts(judged []Block) {
	begin, finish, hide := c.flowchartsOf(c.starts), c.flowchartsOf(c.ends), c.flowchartsOf(c.unseen)
	has := func(known idSet, key int64) bool { return known[key] || known[apart] }
	// Blocks with neither beside a whole flowchart are its cut-off part: each of them is told as
	// unreachable.
	c.headless = func(key int64) bool {
		return !has(begin, key) && (len(c.starts) == 0 && !c.startElsewhere || finish[key])
	}

	isJudged := idSet{}
	for _, b := range judged {
		isJudged[b.ID] = true
	}
	// One of several flowcharts is told by the block it begins with.
	first := map[int64]int64{}
	var keys []int64
	for _, entered := range []bool{false, true} {
		for _, id := range c.order {
			key := c.flowchartOf(id)
			if _, known := first[key]; isJudged[id] && c.isEntered(id) == entered && !known {
				first[key] = id
				keys = append(keys, key)
			}
		}
	}
	if linked := slices.DeleteFunc(slices.Clone(keys), func(key int64) bool { return key == apart }); len(linked) > 0 {
		keys = linked
	}
	c.flowchartsCount = len(keys)
	for _, key := range keys {
		var named []int64
		if len(keys) > 1 {
			named = []int64{first[key]}
		}
		switch {
		case has(hide, key):
		case c.headless(key):
			c.add(StartMissing, named, nil)
		case has(begin, key) && !has(finish, key):
			c.add(EndMissing, named, nil)
		}
	}
}

// checkStarts: one Start per flowchart, not per layer. A Start linked to nothing begins no flowchart:
// it is one too many for the layer's first.
func (c *checker) checkStarts() {
	var joined, loose []int64
	for _, id := range c.starts {
		if c.flowchartOf(id) != apart {
			joined = append(joined, id)
		} else {
			loose = append(loose, id)
		}
	}
	if len(joined) == 0 && len(loose) > 0 {
		joined, loose = loose[:1], loose[1:]
	}
	several := map[int64][]int64{}
	var keys []int64
	for _, id := range joined {
		key := c.keys[id]
		if several[key] == nil {
			keys = append(keys, key)
		}
		several[key] = append(several[key], id)
	}
	for i, key := range keys {
		starts := several[key]
		if i == 0 {
			starts = append(starts, loose...)
		}
		if len(starts) > 1 {
			c.add(StartMany, starts[1:], map[string]string{"count": strconv.Itoa(len(starts))})
		}
	}
}

func (c *checker) checkBlock(b Block, entered idSet) {
	id := b.ID
	leadsOn := len(c.onward[id]) > 0
	switch {
	case !leadsOn && len(c.back[id]) == 0:
		if !c.isStart[id] {
			c.add(BlockIsolated, []int64{id}, nil)
		}
	case !c.headless(c.keys[id]) && !entered[id]:
		c.add(BlockUnreachable, []int64{id}, nil)
	case !leadsOn:
		if !c.isEnd[id] && !c.isStart[id] {
			c.add(PathDeadEnd, []int64{id}, nil)
		}
	case c.roles[id] == decision:
		c.checkDecision(id)
	case c.roles[id] != terminal && len(c.branches[id]) > 1 && !strings.HasPrefix(b.blockID(), "cz") &&
		!slices.ContainsFunc(c.branches[id], func(k Link) bool { return strings.TrimSpace(k.Label) == "" }):
		// Labelled ways out of a plain step are a decision. A Corezoid node has its error's way out beside
		// the next step, and is none.
		c.add(BlockWrongType, []int64{id}, nil)
	}
}

func (c *checker) checkDecision(id int64) {
	if len(c.onward[id]) == 1 {
		c.add(DecisionOneBranch, []int64{id}, nil)
		return
	}
	said := map[string]bool{}
	bare, twin := false, ""
	for _, k := range c.branches[id] {
		label := strings.TrimSpace(k.Label)
		switch word := strings.ToLower(label); {
		case label == "":
			bare = true
		case said[word]:
			twin = cmp.Or(twin, label)
		default:
			said[word] = true
		}
	}
	if bare {
		c.add(DecisionUnlabelled, []int64{id}, nil)
	}
	if twin != "" {
		c.add(DecisionDuplicate, []int64{id}, map[string]string{"label": twin})
	}
}

// checkLoops finds the cycles nothing leaves and no exit is in: once entered, the algorithm never
// finishes.
func (c *checker) checkLoops() {
	var exits []int64
	unseen := setOf(c.unseen)
	for _, id := range c.order {
		if c.isEnd[id] || len(c.onward[id]) == 0 || unseen[id] {
			exits = append(exits, id)
		}
	}
	// Whatever leads to an exit or to a block with no way on is in no such loop.
	settled := reach(exits, c.back)
	// Taken from the far end of the links, the first block not settled is always in a loop nothing
	// leaves.
	for _, id := range farthestFirst(c.order, c.back) {
		if settled[id] {
			continue
		}
		loop := keysOf(reach([]int64{id}, c.onward))
		settle(settled, id, c.back)
		if slices.ContainsFunc(loop, func(id int64) bool { return c.reached[id] }) {
			slices.SortFunc(loop, func(a, b int64) int { return cmp.Compare(c.position[a], c.position[b]) })
			c.add(LoopNoExit, loop, nil)
		}
	}
}

// settle marks the block and whatever leads to it, not walking again past what is marked: the ways to
// several loops may be shared.
func settle(settled idSet, id int64, back index) {
	settled[id] = true
	for queue := []int64{id}; len(queue) > 0; {
		at := queue[0]
		queue = queue[1:]
		for _, from := range back[at] {
			if !settled[from] {
				settled[from] = true
				queue = append(queue, from)
			}
		}
	}
}

// sortIssues puts what breaks the algorithm first; within each half in the order the walk meets them,
// the whole flowchart's before any block's.
func (c *checker) sortIssues() {
	at := func(i issue) int {
		if len(i.blocks) == 0 {
			return -1
		}
		return c.position[i.blocks[0]]
	}
	slices.SortStableFunc(c.issues, func(a, b issue) int {
		if x, y := rules[a.rule].breaks, rules[b.rule].breaks; x != y {
			if x {
				return -1
			}
			return 1
		}
		return cmp.Compare(at(a), at(b))
	})
}
