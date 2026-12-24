package flowcheck

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// A flowchart that is right gets no remark, whatever else the layer holds.
func TestRightFlowcharts(t *testing.T) {
	kind := func(name, title, id, kind string) Block {
		b := block(name, title, id)
		b.Kind = kind
		return b
	}
	repeated := draw([]Block{start("s"), choice("d", "ok?"), end("e"), step("l1", "Log"), step("l2", "Log")}, "s>d", "d>l1:yes", "d>l2:no", "l1>e", "l2>e")
	repeated.layer.Blocks[4].ActorID = repeated.layer.Blocks[3].ActorID
	for name, d := range map[string]drawn{
		"the platform's own blocks": draw([]Block{block("s", "Order comes", "terminator"), choice("d", "Paid?"), block("i", "Order", "data"),
			block("c", "Notify", "predefinedProcess"), block("w", "Wait", "delay"), block("e", "Order closed", "terminator")},
			"s>i", "i>d", "d>c:yes", "d>w:no", "w>d", "c>e"),
		"a Corezoid process: error ways out are no decision": draw([]Block{block("s", "New task", "czStart"), block("a", "Get rate", "czApiCall"),
			block("c", "Rate is fresh", "czCondition"), block("ok", "Done", "czEndSuccess"), block("bad", "Failed", "czEndError")},
			"s>a", "a>c:next", "a>bad:error", "c>ok:fresh", "c>a:stale"),
		"blocks an administrator added": draw([]Block{kind("s", "Order comes", "b-17", "Start / Stop"), kind("d", "Paid?", "b-18", "Рішення"),
			kind("e", "Order closed", "b-17", "Start / Stop")}, "s>d", "d>e:yes", "d>s:no"),
		"roles in title prefixes": draw([]Block{step("s", "Start: main"), step("d", "Decision: empty?"), step("e", "End: main")}, "s>d", "d>e:yes", "d>d:no"),
		// A block process titled «Start …» is a step.
		"a step whose title begins as a Start or an End": draw([]Block{start("s"), step("a", "Start the engine"), step("b", "Stop the timer"), end("e")},
			"s>a", "a>b", "b>e"),
		"a loop back to a Start with a title of its own": draw([]Block{block("s", "Order comes", "startStop"), choice("d", "Paid?"), end("e")},
			"s>d", "d>e:yes", "d>s:no"),
		"plain actors only":                      draw([]Block{plain("s", "Start"), plain("a", "Check"), plain("e", "End")}, "s>a", "a>e"),
		"a closed block in the middle":           draw([]Block{start("s"), closed("x"), step("a", "a"), end("e")}, "s>x", "x>a", "a>e"),
		"a closed block in place of the Start":   draw([]Block{closed("x"), step("a", "a"), end("e")}, "x>a", "a>e"),
		"a closed block in place of the End":     draw([]Block{start("s"), step("a", "a"), closed("x")}, "s>a", "a>x"),
		"a loop with a closed block in it":       draw([]Block{start("s"), step("a", "a"), closed("x")}, "s>a", "a>x", "x>a"),
		"a picture in the middle":                draw([]Block{start("s"), picture("p"), step("a", "a"), end("e")}, "s>p", "p>a", "a>e"),
		"a picture between two steps":            draw([]Block{start("s"), step("a", "a"), picture("p"), step("b", "b"), end("e")}, "s>a", "a>p", "p>b", "b>e"),
		"notes at blocks and blocks at notes":    draw([]Block{picture("n"), block("s", "Order comes", "startStop"), choice("d", "Paid?"), end("e")}, "n>s", "s>d", "d>n", "d>e:yes", "d>s:no"),
		"the algorithm goes on on another page":  draw([]Block{start("s"), step("a", "a"), block("o", "Page 2", "offPageReference"), step("b", "b"), end("e")}, "s>a", "a>o", "o>b", "b>e"),
		"signs of the actor graph beside it":     draw([]Block{start("s"), end("e"), block("here", "We are here", "agPosition")}, "s>e"),
		"an actor on the layer twice":            repeated,
		"a function called, in English":          draw([]Block{start("s"), block("c", "Call: f", "predefinedProcess"), end("e"), plain("s2", "Start: f"), plain("e2", "End: f")}, "s>c", "c>e", "c>s2:calls", "s2>e2"),
		"a function called, in Ukrainian":        draw([]Block{start("s"), block("c", "Call: f", "predefinedProcess"), end("e"), plain("s2", "Start: f"), plain("e2", "End: f")}, "s>c", "c>e", "c>s2:викликає", "s2>e2"),
		"a function that calls itself":           draw([]Block{start("s"), choice("d", "Empty?"), block("c", "Call: f", "predefinedProcess"), end("e")}, "s>d", "d>c:no", "d>e:yes", "c>s:Викликає", "c>e"),
		"two flowcharts at one note":             draw([]Block{picture("n"), start("s"), end("e"), start("s2"), end("e2")}, "n>s", "n>s2", "s>e", "s2>e2"),
		"two flowcharts with one note":           draw([]Block{picture("n"), start("s"), end("e"), start("s2"), end("e2")}, "s>n", "s2>n", "s>e", "s2>e2"),
		"plain actors beside a flowchart":        draw([]Block{start("s"), end("e"), plain("p", "Start page"), plain("c", "End customer"), plain("o", "Order"), plain("i", "Invoice")}, "s>e", "c>o", "o>i"),
		"plain actors linked to a flowchart":     draw([]Block{plain("s", "Start of the day"), step("a", "a"), plain("e", "End of the day"), plain("c", "End customer")}, "s>a", "a>e", "c>s"),
		"a plain actor that leads to a step":     draw([]Block{plain("p", "Algorithm"), start("s"), step("a", "a"), end("e")}, "p>a", "s>a", "a>e"),
		"a plain actor that says what ends":      draw([]Block{plain("s", "Begin: main"), plain("a", "Check"), plain("e", "Finish.")}, "s>a", "a>e"),
		"no flowchart":                           draw([]Block{plain("c", "Customer"), plain("o", "Order"), plain("p", "Start page"), picture("n")}, "c>o", "o>n"),
		"two flowcharts, each with its own ends": draw([]Block{start("s"), end("e"), start("s2"), end("e2")}, "s>e", "s2>e2"),
	} {
		t.Run(name, func(t *testing.T) { same(t, d.told(t), []string{}) })
	}
}

func TestBrokenRules(t *testing.T) {
	for name, c := range map[string]struct {
		layer drawn
		want  []string
	}{
		"what breaks the algorithm comes first": {draw([]Block{start("start"), block("read", "Read amount and balance", "data"), choice("positive", "amount > 0?"),
			choice("enough", "amount <= balance?"), step("debit", "balance = balance - amount"), step("reject", "Reject"), step("log", "Log operation"), end("end")},
			"start>read", "read>positive", "positive>enough:yes", "enough>debit:yes", "enough>reject", "debit>end"),
			[]string{"decision.oneBranch positive", "path.deadEnd reject", "decision.unlabelled enough", "block.isolated log"}},
		"a loop nothing leaves": {draw([]Block{start("s"), step("a", "retry"), step("b", "wait"), end("e")}, "s>a", "a>b", "b>a"),
			[]string{"loop.noExit a,b", "block.isolated e"}},
		"no Start":                         {draw([]Block{step("a", "a"), end("e")}, "a>e"), []string{"start.missing"}},
		"two Starts":                       {draw([]Block{start("s1"), start("s2"), end("e")}, "s1>e", "s2>e"), []string{"start.many s2"}},
		"a Start linked to nothing":        {draw([]Block{start("s1"), start("s2"), end("e")}, "s1>e"), []string{"start.many s2"}},
		"the same answer twice":            {draw([]Block{start("s"), choice("d", "?"), step("a", "a"), end("e")}, "s>d", "d>a:Yes", "d>e:yes", "a>e"), []string{"decision.duplicate d"}},
		"answers on a step":                {draw([]Block{start("s"), step("d", "Stock"), step("a", "a"), end("e")}, "s>d", "d>a:no", "d>e:yes", "a>e"), []string{"block.wrongType d"}},
		"the End of another flowchart":     {draw([]Block{start("s"), end("e"), start("s2"), step("q", "Q")}, "s>e", "s2>q"), []string{"end.missing s2", "path.deadEnd q"}},
		"the Start of another flowchart":   {draw([]Block{start("s"), end("e"), step("q", "Q"), end("e2")}, "s>e", "q>e2"), []string{"start.missing q"}},
		"a part with neither is a cut-off": {draw([]Block{start("s"), end("e"), step("a", "a"), step("b", "b")}, "s>e", "a>b"), []string{"block.unreachable a", "block.unreachable b"}},
		"a note is no way on": {draw([]Block{start("s"), choice("d", "?"), step("a", "a"), step("b", "b"), step("q", "q"), end("e"), picture("n"), picture("n2")},
			"s>d", "d>n", "n>n2", "d>a:yes", "s>q", "q>n", "a>b", "b>a", "b>n", "s>e"), []string{"path.deadEnd q", "decision.oneBranch d", "loop.noExit a,b"}},
		"the End of another flowchart at one note": {draw([]Block{picture("n"), start("s"), end("e"), start("s2"), step("q", "Q")}, "n>s", "n>s2", "s>e", "s2>q"),
			[]string{"end.missing s2", "path.deadEnd q"}},
		"a Start with nothing but a note":             {draw([]Block{picture("n"), start("s"), end("e"), start("s2")}, "s>e", "n>s2"), []string{"start.many s2"}},
		"no End beside an actor that sounds like one": {draw([]Block{start("s"), step("a", "a"), plain("c", "End customer")}, "s>a"), []string{"end.missing", "path.deadEnd a"}},
		"drawn by hand with no Start": {draw([]Block{plain("a", "Check"), plain("b", "Pay"), plain("c", "Log"), plain("e", "End")}, "a>b", "b>e", "a>c"),
			[]string{"start.missing", "path.deadEnd c"}},
		"drawn by hand but for the End":  {draw([]Block{plain("a", "Read"), plain("b", "Check"), end("e")}, "a>b", "b>e"), []string{"start.missing"}},
		"a plain actor into a drawn End": {draw([]Block{start("s"), end("e"), plain("x", "Read")}, "s>e", "x>e"), []string{"block.unreachable x"}},
		"drawn by hand, a step nothing leads to": {draw([]Block{plain("s", "Start"), plain("a", "Check"), plain("e", "End"), plain("x", "Lost")}, "s>a", "a>e", "x>e"),
			[]string{"block.unreachable x"}},
		"an End by its place, no block before it": {draw([]Block{start("s"), step("a", "a"), plain("c", "Close"), plain("e", "End of the day")}, "s>a", "a>c", "c>e"), []string{}},
		"two Ends by their place":                 {draw([]Block{plain("s", "Start"), choice("d", "ok?"), plain("e1", "End 1"), plain("c", "Close"), plain("e2", "End 2")}, "s>d", "d>e1:yes", "d>c:no", "c>e2"), []string{}},
		"Ends of a flowchart drawn by hand":       {draw([]Block{plain("s", "Start"), plain("c", "Check"), plain("e1", "End 1"), plain("e2", "End 2")}, "s>c", "c>e1", "c>e2"), []string{}},
		"a step that sounds like a Start":         {draw([]Block{start("s"), plain("d", "Start delivery"), step("a", "a"), end("e")}, "s>d", "d>a", "a>e"), []string{}},
		"a step that sounds like an End":          {draw([]Block{start("s"), step("a", "a"), plain("x", "Stop the timer"), end("e")}, "s>a", "a>x", "x>e"), []string{}},
		"a Start by its place, after the tree":    {draw([]Block{plain("m", "Module"), plain("s", "Start of the day"), plain("o", "Open"), step("a", "a"), end("e")}, "m>s", "s>o", "o>a", "a>e"), []string{}},
		"an End by its place, with a note":        {draw([]Block{start("s"), step("a", "a"), plain("e", "End of the day"), picture("n")}, "s>a", "a>e", "e>n"), []string{}},
		"next to what no rule sees": {draw([]Block{start("s"), closed("x"), step("a", "a"), step("lost", "lost"), step("after", "after"), end("e")},
			"s>x", "x>a", "s>e", "lost>after", "after>e"), []string{"path.deadEnd a", "block.unreachable after", "block.unreachable lost"}},
	} {
		t.Run(name, func(t *testing.T) { same(t, c.layer.told(t), c.want) })
	}
}

func TestScope(t *testing.T) {
	names := func(d drawn, l Layer) string {
		var out []string
		for _, b := range l.Blocks {
			out = append(out, d.name(b.ID))
		}
		return strings.Join(out, " ")
	}
	terminal := func(name, title string) Block { return block(name, title, "startStop") }
	// What a Git import leaves on the layer: the repository's tree, its «Algorithm» leading to the Start.
	imported := draw([]Block{plain("repo", "owner/calc.py"), plain("algorithm", "Algorithm"), plain("code", "Code"), terminal("main", "Calc() starts (main.py)"),
		block("scan", "Call: scan", "predefinedProcess"), terminal("quit", "Quit the calculator"), terminal("scanner", "scan (scanner)"), terminal("done", "Done")},
		"repo>algorithm", "repo>code", "algorithm>main", "main>scan", "scan>quit", "scan>scanner:calls", "scanner>done")
	same(t, names(imported, imported.layer.FlowchartsOnly()), "main scan quit scanner done")
	same(t, imported.told(t), []string{})
	byHand := draw([]Block{plain("start", "Start"), block("read", "Read", "data"), plain("charge", "Charge the card"), plain("notify", "Notify"), end("end"), plain("note", "Owner: billing")},
		"start>read", "read>charge", "charge>notify", "notify>end")
	same(t, names(byHand, byHand.layer.FlowchartsOnly()), "start read charge notify end")

	// The way back from an End goes past no Start and no closed block, nor through a note at it.
	mixed := draw([]Block{plain("repo", "owner/calc.py"), terminal("main", "Calc() starts"), plain("add", "Add"), plain("quit", "End"),
		plain("module", "Module f"), plain("s2", "Start: f"), plain("e2", "End: f"), plain("tree", "Tree"), closed("x"), plain("e3", "End: g"), picture("n"), plain("owner", "Owner")},
		"repo>main", "main>add", "add>quit", "module>s2", "s2>e2", "tree>x", "x>e3", "n>e2", "n>owner")
	same(t, names(mixed, mixed.layer.FlowchartsOnly()), "main add quit s2 e2 x e3 n")

	// Actors that only sound like a Start or an End, and a picture that does, make no flowchart.
	for _, d := range []drawn{
		draw([]Block{plain("c", "Customer"), plain("o", "Order"), plain("e", "End customer")}, "c>o", "o>e"),
		draw([]Block{plain("p", "Start page"), plain("o", "Order")}, "p>o"),
		draw([]Block{plain("c", "Customer"), plain("o", "Order"), {ActorID: "n", Title: "Stop", Aside: Foreign}}, "c>o", "o>n"),
	} {
		r, _ := d.checked(t)
		same(t, r.Counts, Counts{})
	}
	tree := draw([]Block{plain("p", "Start page"), plain("al", "Algorithm"), terminal("main", "Calc() starts"), end("e")}, "p>al", "al>main", "main>e")
	if whole, err := tree.layer.Scope(nil); err != nil || names(tree, whole) != "main e" {
		t.Errorf("%s %v", names(tree, whole), err)
	}

	both := draw([]Block{start("a"), end("b"), start("a2"), end("b2"), step("added", "by the fix")}, "a>b", "a2>b2", "a2>added")
	part, err := both.layer.Scope([]string{"A-b2", "gone"})
	if err != nil {
		t.Fatal(err)
	}
	same(t, names(both, part), "a2 b2 added")
	// One note at two flowcharts: each is named alone, with the note, and the note names none.
	noted := draw([]Block{picture("n"), start("s"), end("e"), start("s2"), end("e2")}, "n>s", "n>s2", "s>e", "s2>e2")
	if part, err = noted.layer.Scope([]string{"A-e2"}); err != nil || names(noted, part) != "n s2 e2" {
		t.Errorf("%s %v", names(noted, part), err)
	}
	if _, err = noted.layer.Scope([]string{"A-n"}); err == nil {
		t.Error("a note is no block of a flowchart")
	}
	if _, err = both.layer.Scope([]string{"gone"}); err == nil {
		t.Error("actors that are not on the layer name no flowchart")
	}
}

// Every definition again, the slow and obvious way, over layers nobody drew.
func TestRulesByDefinition(t *testing.T) {
	for seed := 1; seed <= 300; seed++ {
		roll := dice(seed)
		count := 3 + roll(9)
		blocks := []Block{start("b0"), end("b1")}
		for i := 2; i < count; i++ {
			blocks = append(blocks, step(fmt.Sprint("b", i), fmt.Sprint("b", i)))
		}
		var links []string
		for range count + roll(count) {
			if k := fmt.Sprintf("b%d>b%d", roll(count), 1+roll(count-1)); !slices.Contains(links, k) {
				links = append(links, k)
			}
		}
		d := draw(blocks, links...)
		next, near := index{}, index{}
		for _, k := range d.layer.Links {
			next[k.Source] = append(next[k.Source], k.Target)
			near[k.Source], near[k.Target] = append(near[k.Source], k.Target), append(near[k.Target], k.Source)
		}
		ahead := func(id int64) idSet { return reach(next[id], next) }
		fromStart, headless := reach([]int64{1}, next), reach([]int64{2}, near)
		// The End with no Start in its flowchart: that is told once, not of every block there.
		if headless[1] || len(near[1]) == 0 || len(near[2]) == 0 {
			headless = idSet{}
		}
		want, stuck := []string{}, []string{}
		for i := 2; i < count; i++ {
			id := int64(i + 1)
			if len(near[id]) == 0 {
				continue
			}
			switch {
			case !fromStart[id] && !headless[id]:
				want = append(want, fmt.Sprint("block.unreachable b", i))
			case len(next[id]) == 0:
				want = append(want, fmt.Sprint("path.deadEnd b", i))
			}
			// In a loop nothing leaves: whatever it leads to leads back to it, and the End is not there.
			inLoop := fromStart[id] && ahead(id)[id] && !ahead(id)[2]
			for to := range ahead(id) {
				inLoop = inLoop && ahead(to)[id]
			}
			if inLoop {
				stuck = append(stuck, fmt.Sprint("b", i))
			}
		}
		var got, loops []string
		for _, line := range d.told(t) {
			rule, blocks, _ := strings.Cut(line, " ")
			switch {
			case rule == LoopNoExit:
				loops = append(loops, strings.Split(blocks, ",")...)
			case (rule == BlockUnreachable || rule == PathDeadEnd) && blocks != "b0" && blocks != "b1":
				got = append(got, line)
			}
		}
		for _, list := range [][]string{got, want, loops, stuck} {
			slices.Sort(list)
		}
		if !slices.Equal(got, want) || !slices.Equal(loops, stuck) {
			t.Fatalf("seed %d: %v\ngot  %v, loops %v\nwant %v, loops %v", seed, links, got, loops, want, stuck)
		}
	}
}

// long is one flowchart of count blocks, a decision with a way back at every fifth.
func long(count int, linked func(at int) bool) Layer {
	var l Layer
	for i := range count {
		b := Block{ID: int64(i + 1), ActorID: fmt.Sprint("actor-", i), Title: fmt.Sprint("Step ", i), BlockID: "process"}
		label := ""
		if i%5 == 4 {
			b.BlockID, label = "decision", "yes"
			if i < count-1 {
				l.Links = append(l.Links, Link{ID: int64(count + i), Source: b.ID, Target: b.ID - 3, Label: "no"})
			}
		}
		if i < count-1 && linked(i) {
			l.Links = append(l.Links, Link{ID: b.ID, Source: b.ID, Target: b.ID + 1, Label: label})
		}
		l.Blocks = append(l.Blocks, b)
	}
	l.Blocks[0].Title, l.Blocks[0].BlockID = "Start", "startStop"
	l.Blocks[count-1].Title, l.Blocks[count-1].BlockID = "End", "startStop"
	return l
}

// The biggest layer that is read whole, as deep as it is long.
func TestLongFlowchart(t *testing.T) {
	const count = 20_000
	if r, _ := Check(long(count, func(int) bool { return true }), nil); r.Counts.Issues != 0 || r.Counts.Blocks != count {
		t.Errorf("a right one: %+v", r.Counts)
	}
	// Every link on from a block 49, 99, 149… is gone: the first piece ends in a loop, all behind it is
	// cut off, and the last piece has the End, so it is a flowchart with no Start.
	a := check(long(count, func(at int) bool { return at%50 != 49 || at > count-50 }), false)
	told := map[string]int{}
	for _, i := range a.issues {
		told[i.rule]++
	}
	if told[BlockUnreachable] != count-100 || len(a.issues) != count-100+4 || told[StartMissing] != 1 || told[EndMissing] != 1 || told[LoopNoExit] != 1 {
		t.Errorf("a wrong one: %v", told)
	}
}
