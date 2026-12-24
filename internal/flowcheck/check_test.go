package flowcheck

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Start → read → check1 → check2 → paid? —yes→ ship → End, —no→ remind → End: no rule is broken.
func order() drawn {
	return draw([]Block{start("start"), block("read", "Read order", "data"), step("check1", "Check stock"), step("check2", "Check stock again"),
		choice("paid", "Paid?"), step("ship", "Ship"), step("remind", "Remind"), end("end")},
		"start>read", "read>check1", "check1>check2", "check2>paid", "paid>ship:yes", "paid>remind:no", "ship>end", "remind>end")
}

// A parcel desk in a loop: a choice asked twice, two answers handled alike, an error that ends it all.
func desk() drawn {
	return draw([]Block{start("start"), block("take", "Take a parcel", "data"), step("choose", "Choose the way by size"), choice("size", "What size?"),
		step("small", "Put on the small shelf"), step("medium", "Put on the medium shelf"), step("large", "Send to the yard"), step("damaged", "Report the damage"),
		choice("more", "More parcels?"), block("stop", "Stop on damage", "startStop"), end("end")},
		"start>take", "take>choose", "choose>size", "size>small:small", "size>medium:medium", "size>large:large", "size>damaged:damaged",
		"small>more", "medium>more", "large>more", "damaged>stop", "more>take:yes", "more>end:no")
}

func jsonOf(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestFixes(t *testing.T) {
	d := draw([]Block{start("start"), block("read", "Read", "data"), choice("positive", "amount > 0?"), choice("enough", "enough?"), step("debit", "Debit"),
		step("reject", "Reject"), step("log", "Log"), step("stock", "Stock"), step("a", "a"), end("end"), start("s2"), step("q", "Q"), end("e2")},
		"start>read", "read>positive", "positive>enough:Yes", "enough>debit:так", "enough>reject", "debit>stock", "stock>a:yes", "stock>end:no", "a>end", "s2>q", "s2>e2")
	r, _ := d.checked(t)
	got := map[string]string{}
	for _, item := range r.Items {
		got[item.RuleID+" "+d.name(item.Blocks[0].LaID)] = jsonOf(item.Steps)
	}
	same(t, got, map[string]string{
		"decision.oneBranch positive": `[{"op":"createBlock","key":"n1","near":"A-positive","purpose":"what the algorithm does on the «No» branch of «amount \u003e 0?»","role":"process"},` +
			`{"op":"link","from":"A-positive","to":"n1","label":"No"},{"op":"link","from":"n1","to":"A-end"}]`,
		"path.deadEnd reject": `[{"op":"link","from":"A-reject","to":"A-end"}]`,
		// Into the End of its own flowchart.
		"path.deadEnd q":             `[{"op":"link","from":"A-q","to":"A-e2"}]`,
		"decision.unlabelled enough": `[{"op":"label","from":"A-enough","to":"A-reject","label":"ні"}]`,
		"block.isolated log":         `[{"op":"remove","actor":"A-log","title":"Log"}]`,
		"block.wrongType stock":      `[{"op":"retype","actor":"A-stock","title":"Stock","role":"decision"}]`,
	})
	same(t, r.Counts, Counts{Flowcharts: 2, Blocks: 13, Issues: 6, Items: 6})
	same(t, jsonOf(r.Starts)+jsonOf(r.Ends), "[1,11][10,13]")

	// A step names an actor: on the layer twice, it would be a guess which block is meant — in the scope
	// or beside it.
	twice := draw([]Block{start("s"), step("a", "Log"), end("e"), plain("again", "Log")}, "s>a", "s>e")
	twice.layer.Blocks[3].ActorID = "A-a"
	r, _ = twice.checked(t)
	if len(r.Items) != 1 || r.Items[0].RuleID != PathDeadEnd || len(r.Items[0].Steps) != 0 {
		t.Errorf("an actor placed twice: %s", jsonOf(r.Items))
	}
}

func TestPartial(t *testing.T) {
	d := draw([]Block{start("s"), closed("x"), step("a", "a"), choice("d", "?"), end("e")}, "s>x", "x>d", "d>a:yes", "d>e:no")
	r, dropped := d.checked(t, `{"kind":"rename","actor":"A-a","title":"b"}`, `{"kind":"rename","actor":"A-x","title":"b"}`)
	if !r.Partial || r.Counts.Issues != 1 || r.Counts.Suggestions != 1 || len(r.Items[0].Steps)+len(r.Items[1].Steps) != 0 {
		t.Errorf("a closed block leaves no automatic fix: %s", jsonOf(r))
	}
	same(t, dropped, []Dropped{{"2", Stale}})
	v, err := verdict(d, Approved{"r1", []Step{linkStep("A-a", "A-e", "")}})
	if err != nil || v.Holds || !v.Partial {
		t.Errorf("nothing is written on it: %+v %v", v, err)
	}
	// One that stands apart from the flowcharts changes nothing, nor does a reference to another page.
	apart := draw([]Block{start("s"), block("o", "Page 2", "offPageReference"), end("e"), closed("x")}, "s>o", "o>e")
	if r, _ = apart.checked(t); r.Partial {
		t.Error("the flowchart is seen whole")
	}
	r = Unread()
	same(t, jsonOf(r), `{"version":1,"counts":{"flowcharts":0,"blocks":0,"issues":0,"suggestions":0,"items":0,"leftOut":0},"partial":true,"starts":[],"ends":[],"skipLinks":[],"items":[]}`)
}

// steps is the steps of the one suggestion, "" when it is not in the list.
func stepsOf(t *testing.T, d drawn, suggestion string) string {
	t.Helper()
	r, dropped := d.checked(t, suggestion)
	if len(dropped) > 0 {
		return dropped[0].Reason
	}
	return jsonOf(r.Items[len(r.Items)-1].Steps)
}

func TestSuggestions(t *testing.T) {
	oneShelf := `{"op":"remove","actor":"A-medium"},{"op":"rename","actor":"A-small","title":"Put on the shelf"},` +
		`{"op":"label","from":"A-size","to":"A-small","label":"small or medium"},{"op":"unlink","from":"A-size","to":"A-medium"}`
	for name, c := range map[string]struct {
		layer      drawn
		suggestion string
		want       string
	}{
		"merge": {order(), `{"kind":"merge","keep":"A-check1","drops":["A-check2"],"title":"Check stock\n once"}`,
			`[{"op":"rename","actor":"A-check1","title":"Check stock","to":"Check stock once"},{"op":"link","from":"A-check1","to":"A-paid"},{"op":"remove","actor":"A-check2","title":"Check stock again"}]`},
		"merge under the old title": {order(), `{"kind":"merge","keep":"A-check1","drops":["A-check2"],"title":"Check stock"}`,
			`[{"op":"link","from":"A-check1","to":"A-paid"},{"op":"remove","actor":"A-check2","title":"Check stock again"}]`},
		"merge into the later one": {order(), `{"kind":"merge","keep":"A-check2","drops":["A-check1"],"title":"Check stock again"}`,
			`[{"op":"link","from":"A-read","to":"A-check2"},{"op":"remove","actor":"A-check1","title":"Check stock"}]`},
		"a description alone": {order(), `{"kind":"rename","actor":"A-ship","title":"Ship","description":"Hands it over."}`,
			`[{"op":"rename","actor":"A-ship","title":"Ship","to":"Ship","description":"Hands it over."}]`},
		"remove keeps the branch's label": {order(), `{"kind":"remove","actor":"A-remind"}`,
			`[{"op":"link","from":"A-paid","to":"A-end","label":"no"},{"op":"remove","actor":"A-remind","title":"Remind"}]`},
		"insert": {order(), `{"kind":"insert","from":"A-paid","to":"A-ship","title":"Notify","role":"call"}`,
			`[{"op":"createBlock","key":"n1","near":"A-paid","purpose":"Notify","title":"Notify","role":"call"},{"op":"link","from":"A-paid","to":"n1","label":"yes"},{"op":"link","from":"n1","to":"A-ship"},{"op":"unlink","from":"A-paid","to":"A-ship"}]`},
		"redirect": {order(), `{"kind":"redirect","from":"A-remind","to":"A-end","newTo":"A-paid"}`,
			`[{"op":"link","from":"A-remind","to":"A-paid"},{"op":"unlink","from":"A-remind","to":"A-end"}]`},
		"retype": {order(), `{"kind":"retype","actor":"A-ship","role":"io"}`, `[{"op":"retype","actor":"A-ship","title":"Ship","role":"io"}]`},
		// New words first, the block last; the link to it goes with it.
		"rework": {desk(), `{"kind":"rework","steps":[` + oneShelf + `]}`,
			`[{"op":"label","from":"A-size","to":"A-small","label":"small or medium","was":"small"},{"op":"rename","actor":"A-small","title":"Put on the small shelf","to":"Put on the shelf"},{"op":"remove","actor":"A-medium","title":"Put on the medium shelf"}]`},
		"rework takes away an End nothing leads to": {desk(), `{"kind":"rework","steps":[{"op":"link","from":"A-damaged","to":"A-more"},{"op":"unlink","from":"A-damaged","to":"A-stop"},{"op":"remove","actor":"A-stop"}]}`,
			`[{"op":"link","from":"A-damaged","to":"A-more"},{"op":"remove","actor":"A-stop","title":"Stop on damage"}]`},

		"an unknown kind":                   {order(), `{"kind":"explode","actor":"A-ship"}`, Invalid},
		"no field it needs":                 {order(), `{"kind":"merge","keep":"A-ship","drops":[],"title":"x"}`, Invalid},
		"a field of another type":           {order(), `{"kind":"rename","actor":7,"title":"x"}`, Invalid},
		"an unknown role":                   {order(), `{"kind":"retype","actor":"A-ship","role":"loop"}`, Invalid},
		"a rework step not understood":      {desk(), `{"kind":"rework","steps":[{"op":"remove","actor":"A-medium"},{"op":"explode"}]}`, Invalid},
		"no such block":                     {order(), `{"kind":"rename","actor":"gone","title":"x"}`, Stale},
		"nothing to change":                 {order(), `{"kind":"rename","actor":"A-ship","title":"Ship"}`, Stale},
		"a Start is not removed":            {order(), `{"kind":"remove","actor":"A-start"}`, Stale},
		"no detour round a decision":        {order(), `{"kind":"remove","actor":"A-paid"}`, Stale},
		"a decision is not merged":          {order(), `{"kind":"merge","keep":"A-ship","drops":["A-paid"],"title":"x"}`, Stale},
		"two answers to one block":          {order(), `{"kind":"merge","keep":"A-ship","drops":["A-remind"],"title":"x"}`, Stale},
		"a rework of a link not there":      {desk(), `{"kind":"rework","steps":[{"op":"unlink","from":"A-take","to":"A-size"}]}`, Stale},
		"a call goes with no block merged":  {called(), `{"kind":"merge","keep":"A-a","drops":["A-c"],"title":"x"}`, Stale},
		"a call goes with no block removed": {called(), `{"kind":"remove","actor":"A-c"}`, Stale},
		"a call goes with no rework":        {called(), `{"kind":"rework","steps":[{"op":"link","from":"A-a","to":"A-e"},{"op":"remove","actor":"A-c"}]}`, Stale},
		"a block that calls is merged into": {called(), `{"kind":"merge","keep":"A-c","drops":["A-a"],"title":"Call: f"}`,
			`[{"op":"link","from":"A-s","to":"A-c"},{"op":"remove","actor":"A-a","title":"a"}]`},
		"a title that says the role":      {draw([]Block{start("s"), step("i", "Input: amount"), end("e")}, "s>i", "i>e"), `{"kind":"retype","actor":"A-i","role":"process"}`, Stale},
		"a rework that forks a step":      {desk(), `{"kind":"rework","steps":[{"op":"link","from":"A-large","to":"A-end"}]}`, Stale},
		"a rework to a block that goes":   {desk(), `{"kind":"rework","steps":[{"op":"link","from":"A-take","to":"A-choose"},{"op":"remove","actor":"A-choose"}]}`, Stale},
		"a block nothing leads to":        {order(), `{"kind":"redirect","from":"A-start","to":"A-read","newTo":"A-paid"}`, Breaks},
		"a decision with one way out":     {order(), `{"kind":"insert","from":"A-ship","to":"A-end","title":"Sure?","role":"decision"}`, Breaks},
		"a rework that leaves a dead end": {desk(), `{"kind":"rework","steps":[{"op":"remove","actor":"A-choose"}]}`, Breaks},
	} {
		t.Run(name, func(t *testing.T) { same(t, stepsOf(t, c.layer, c.suggestion), c.want) })
	}
}

// called is a flowchart whose step c calls the function s2.
func called() drawn {
	return draw([]Block{start("s"), step("a", "a"), block("c", "Call: f", "predefinedProcess"), end("e"), plain("s2", "Module f")}, "s>a", "a>c", "c>e", "c>s2:calls")
}

// A change of a flowchart that has an error already is dropped only for a new one.
func TestSuggestionsBesideErrors(t *testing.T) {
	loop := draw([]Block{start("s"), step("a", "a"), step("b", "b"), step("c", "c")}, "s>a", "a>b", "b>c", "c>a")
	starts := draw([]Block{start("s"), start("s2"), start("s3"), step("a", "a"), end("e")}, "s>a", "a>e", "s2>a")
	own := draw([]Block{start("s"), block("d", "Paid?", "b-18"), step("a", "a"), end("e")}, "s>d", "d>a:yes", "d>e:no", "a>e")
	own.layer.Blocks[1].Kind = "Decision"
	for name, c := range map[string]struct {
		layer      drawn
		suggestion string
		dropped    string
	}{
		"two steps of an endless loop merged": {loop, `{"kind":"merge","keep":"A-a","drops":["A-b"],"title":"a and b"}`, ""},
		"a step of an endless loop removed":   {loop, `{"kind":"remove","actor":"A-b"}`, ""},
		"one of the Starts renamed":           {starts, `{"kind":"rename","actor":"A-s","title":"Start: the last one"}`, ""},
		"one more Start": {draw([]Block{start("s"), start("s2"), step("a", "a"), block("t", "Order comes", "startStop"), end("e")}, "s>a", "s2>a", "a>t", "t>e"),
			`{"kind":"rework","steps":[{"op":"link","from":"A-a","to":"A-e"},{"op":"unlink","from":"A-a","to":"A-t"}]}`, Breaks},
		"a loop that was not there": {order(), `{"kind":"redirect","from":"A-check2","to":"A-paid","newTo":"A-read"}`, Breaks},
		// Its title in the catalog is of the block it was.
		"a workspace's decision made a step": {own, `{"kind":"retype","actor":"A-d","role":"process"}`, Breaks},
	} {
		t.Run(name, func(t *testing.T) {
			_, dropped := c.layer.checked(t, c.suggestion)
			if c.dropped == "" && len(dropped) > 0 || c.dropped != "" && (len(dropped) == 0 || dropped[0].Reason != c.dropped) {
				t.Errorf("dropped %v, want %q", dropped, c.dropped)
			}
		})
	}
}

// Where the right fix would be a guess, or would take more away than it tells, there is none.
func TestNoGuessedFix(t *testing.T) {
	twoEnds := []Block{start("s"), step("a", "a"), step("save", "Save"), choice("d", "ok?"), block("ok", "Success", "czEndSuccess"), block("bad", "Error", "czEndError")}
	for name, c := range map[string]struct {
		layer drawn
		want  string
	}{
		"which of two Ends":                           {draw(twoEnds, "s>d", "d>a:yes", "d>save:no", "a>ok", "s>bad"), "path.deadEnd save"},
		"which of two Ends the other answer leads to": {draw(twoEnds[:6:6], "s>a", "a>ok", "a>bad", "a>save", "save>d", "d>ok:yes"), "decision.oneBranch d"},
		"a title that says the role":                  {draw([]Block{start("s"), step("i", "Input: amount"), step("a", "a"), end("e")}, "s>i", "i>a:yes", "i>e:no", "a>e"), "block.wrongType i"},
		"a block that calls a flowchart":              {draw([]Block{start("s"), end("e"), block("c", "Call: f", "predefinedProcess"), plain("f", "Module f")}, "s>e", "c>f:calls"), "block.isolated c"},
		"a block with a note":                         {draw([]Block{start("s"), end("e"), step("a", "a"), picture("n")}, "s>e", "a>n"), "block.isolated a"},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := c.layer.checked(t)
			for _, item := range r.Items {
				if item.RuleID+" "+c.layer.name(item.Blocks[0].LaID) == c.want {
					same(t, jsonOf(item.Steps), "[]")
					return
				}
			}
			t.Errorf("no %s in %s", c.want, jsonOf(r.Items))
		})
	}
	// An End placed twice cannot be named, the other one can.
	d := draw([]Block{start("s"), choice("c", "?"), end("e"), end("again"), step("a", "a"), block("e2", "Finish", "startStop")}, "s>c", "c>e:1", "c>again:2", "c>a:3", "c>e2:4")
	d.layer.Blocks[3].ActorID = "A-e"
	r, _ := d.checked(t)
	same(t, jsonOf(r.Items[0].Steps), `[{"op":"link","from":"A-a","to":"A-e2"}]`)
}

func TestSuggestionsBesideRules(t *testing.T) {
	d := draw([]Block{start("s"), step("d", "Stock"), step("a", "a"), end("e")}, "s>d", "d>a:no", "d>e:yes", "a>e")
	r, dropped := d.checked(t, `{"id":"4","kind":"retype","actor":"A-d","role":"decision"}`, `{"id":"5","kind":"rename","actor":"A-d","title":"In stock?","changesBehaviour":true}`)
	// The rule offers the same already.
	same(t, dropped, []Dropped{{"4", Duplicate}})
	same(t, jsonOf(r.Items), `[{"id":"r1","ruleId":"block.wrongType","blocks":[{"laId":2,"actorId":"A-d"}],"params":{"block":"Stock"},"changesBehaviour":false,`+
		`"steps":[{"op":"retype","actor":"A-d","title":"Stock","role":"decision"}],"conflictsWith":["s2"]},`+
		`{"id":"s2","ruleId":"ai.rename","blocks":[{"laId":2,"actorId":"A-d"}],"headline":"Better","why":"Clearer","changesBehaviour":true,`+
		`"steps":[{"op":"rename","actor":"A-d","title":"Stock","to":"In stock?"}],"conflictsWith":["r1"]}]`)
	if r, dropped = (drawn{}).checked(t, `{"kind":"remove","actor":"x"}`); r.Counts != (Counts{}) || len(dropped) != 1 {
		t.Errorf("no flowchart: %+v %v", r, dropped)
	}
}

func conflicts(r Result) map[string][]string {
	pairs := map[string][]string{}
	for _, item := range r.Items {
		if len(item.ConflictsWith) > 0 {
			pairs[item.ID] = item.ConflictsWith
		}
	}
	return pairs
}

func TestConflicts(t *testing.T) {
	// The same blocks: a merge and a rename of its first, a merge and a removal of its second.
	r, dropped := order().checked(t, `{"kind":"merge","keep":"A-check1","drops":["A-check2"],"title":"Check stock once"}`,
		`{"kind":"rename","actor":"A-check1","title":"Look at the stock"}`, `{"kind":"remove","actor":"A-check2"}`, `{"kind":"rename","actor":"A-ship","title":"Ship the order"}`,
		`{"kind":"insert","from":"A-ship","to":"A-end","role":"process","title":"Send the receipt"}`, `{"kind":"insert","from":"A-remind","to":"A-end","role":"process","title":"Wait"}`)
	same(t, dropped, []Dropped{})
	same(t, conflicts(r), map[string][]string{"s1": {"s2", "s3"}, "s2": {"s1"}, "s3": {"s1"}})

	// Two that touch no common block: each takes away one of the two ways to «c», and both cut it off.
	two := draw([]Block{start("s"), choice("d", "?"), choice("a", "a?"), choice("b", "b?"), step("c", "c"), end("e")},
		"s>d", "d>a:yes", "d>b:no", "a>c:yes", "a>e:no", "b>c:yes", "b>s:no", "c>e")
	cut := []string{`{"kind":"redirect","from":"A-a","to":"A-c","newTo":"A-d"}`, `{"kind":"redirect","from":"A-b","to":"A-c","newTo":"A-e"}`}
	r, dropped = two.checked(t, cut...)
	same(t, dropped, []Dropped{})
	same(t, conflicts(r), map[string][]string{"s1": {"s2"}, "s2": {"s1"}})
	v, err := verdict(two, Approved{r.Items[0].ID, r.Items[0].Steps}, Approved{r.Items[1].ID, r.Items[1].Steps})
	if err != nil || v.Holds {
		t.Fatalf("both together: %+v %v", v, err)
	}
	same(t, jsonOf(v.NewIssues), `[{"ruleId":"block.unreachable","blocks":[{"laId":5,"actorId":"A-c"}],"params":{"block":"c"}}]`)
}

func verdict(d drawn, approved ...Approved) (Verdict, error) {
	scope, err := d.layer.Scope(nil)
	if err != nil {
		return Verdict{}, err
	}
	return Verify(scope, nil, approved)
}

// Which flowchart is named changes nothing in what the approved steps do to the layer: a block taken off
// may be all that flowchart is.
func TestVerifyNamed(t *testing.T) {
	named := func(d drawn, actorIDs []string, items ...Approved) string {
		t.Helper()
		scope, err := d.layer.Scope(nil)
		if err != nil {
			t.Fatal(err)
		}
		v, err := Verify(scope, actorIDs, items)
		if err != nil {
			t.Fatal(err)
		}
		return jsonOf(v)
	}
	const holds = `{"holds":true,"partial":false,"stale":[],"conflicts":[],"newIssues":[]}`
	const unseen = `{"holds":false,"partial":true,"stale":[],"conflicts":[],"newIssues":[]}`
	apart := draw([]Block{start("s"), step("a", "a"), end("e"), step("w", "w"), closed("x"), step("y", "y")}, "s>a", "a>e", "x>y")
	off := Approved{"r1", []Step{{Op: opRemove, Actor: "A-w", Title: "w"}}}
	same(t, named(apart, []string{"A-w"}, off), holds)
	same(t, named(apart, []string{"A-y"}, off), unseen)
	same(t, named(apart, nil, off), unseen)
	// The steps name a flowchart with a closed block, the caller another.
	same(t, named(apart, []string{"A-w"}, Approved{"s1", []Step{{Op: opRename, Actor: "A-y", Title: "y", To: "z"}}}), unseen)
	same(t, named(apart, []string{"gone"}, Approved{"r1", []Step{{Op: opRemove, Actor: "A-gone"}}}),
		`{"holds":false,"partial":false,"stale":["r1"],"conflicts":[],"newIssues":[]}`)

	held := 0
	for seed := 1; seed <= 400; seed++ {
		d := drawAny(dice(seed))
		r, _ := d.checked(t)
		for _, item := range r.Items {
			if len(item.Steps) == 0 {
				continue
			}
			held++
			items := Approved{item.ID, item.Steps}
			if got := named(d, []string{item.Blocks[0].ActorID}, items); got != holds || named(d, nil, items) != holds {
				t.Fatalf("seed %d, %s of %v: %s", seed, item.RuleID, item.Blocks, got)
			}
		}
	}
	if held < 100 {
		t.Errorf("only %d fixes were judged", held)
	}
}

// A plain actor is an End by its place, so a step that changes the block before it does not change the
// End, and one that takes the only way on from a step titled so makes it an End.
func TestPlaceAfterSteps(t *testing.T) {
	d := draw([]Block{start("s"), plain("p", "Pack"), step("a", "Continue"), plain("e", "End of the day"), plain("late", "Lock up")}, "s>p", "p>a", "a>e")
	same(t, d.told(t), []string{})
	r, dropped := d.checked(t, `{"kind":"remove","actor":"A-a"}`, `{"kind":"merge","keep":"A-p","drops":["A-a"],"title":"Pack and go on"}`,
		`{"kind":"rename","actor":"A-e","title":"Day over"}`)
	same(t, len(r.Items), 2)
	same(t, dropped, []Dropped{{"3", Breaks}})
	for _, item := range r.Items {
		if v, err := verdict(d, Approved{item.ID, item.Steps}); err != nil || !v.Holds {
			t.Errorf("%s: %+v %v", item.RuleID, v, err)
		}
		scope, err := d.layer.Scope(nil)
		if err != nil {
			t.Fatal(err)
		}
		written := scope.apply(item.Steps)
		if now, err := written.Scope(nil); err != nil || len(check(now, false).issues) > 0 {
			t.Errorf("%s, written: %+v %v", item.RuleID, check(now, false).issues, err)
		}
	}
	timer := draw([]Block{start("s"), choice("d", "ok?"), plain("x", "Stop the timer"), end("e")}, "s>d", "d>x:yes", "d>e:no", "x>e")
	r, _ = timer.checked(t)
	same(t, r.Ends, []int64{timer.id("e")})
	if v, err := verdict(timer, Approved{"s1", []Step{unlinkStep("A-x", "A-e")}}); err != nil || !v.Holds {
		t.Errorf("a step that is an End now: %+v %v", v, err)
	}
}

func TestVerify(t *testing.T) {
	d := order()
	r, _ := d.checked(t, `{"kind":"insert","from":"A-ship","to":"A-end","role":"process","title":"Send the receipt"}`, `{"kind":"insert","from":"A-remind","to":"A-end","role":"process","title":"Wait"}`,
		`{"kind":"merge","keep":"A-check1","drops":["A-check2"],"title":"Check stock once"}`)
	var all []Approved
	for _, item := range r.Items {
		all = append(all, Approved{item.ID, item.Steps})
	}
	v, err := verdict(d, all...)
	if err != nil || !v.Holds || len(v.Stale) > 0 {
		t.Errorf("two new blocks with one key: %+v %v", v, err)
	}
	// Somebody renamed the block and took a link away meanwhile: those are left out, the rest is judged.
	d.layer.Blocks[2].Title = "Look at the stock"
	d.layer.Links = slices.DeleteFunc(d.layer.Links, func(k Link) bool { return k.Source == d.id("remind") })
	if v, err = verdict(d, all...); err != nil || !v.Holds || strings.Join(v.Stale, " ") != "s2 s3" {
		t.Errorf("a changed layer: %+v %v", v, err)
	}
	// A new block with an error is told by its item and key.
	v, err = verdict(order(), Approved{"s9", []Step{{Op: opCreate, Key: "n1", Role: "process", Near: "A-ship", Title: "Lost"}, linkStep("A-paid", "n1", "maybe")}})
	if err != nil || v.Holds || jsonOf(v.NewIssues) != `[{"ruleId":"path.deadEnd","blocks":[{"actorId":"s9:n1"}],"params":{"block":"Lost"}}]` {
		t.Errorf("a new dead end: %s %v", jsonOf(v), err)
	}
	for name, step := range map[string]Step{"an unknown op": {Op: "explode"}, "no end": {Op: opLink, From: "A-ship"}, "no role": {Op: opRetype, Actor: "A-ship"}} {
		if _, err = verdict(order(), Approved{"s1", []Step{step}}); err == nil || !strings.Contains(err.Error(), "step 1") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err = verdict(order(), Approved{ID: "s1"}); err == nil {
		t.Error("an item without steps")
	}
	for name, steps := range map[string][]Step{"the link is there": {linkStep("A-ship", "A-end", "")}, "the label is another": {{Op: opLabel, From: "A-paid", To: "A-ship", Label: "no", Was: "maybe"}},
		"the role is there": {{Op: opRetype, Actor: "A-ship", Role: "process"}}, "no such link": {unlinkStep("A-ship", "A-paid")}, "no such block": {linkStep("A-ship", "gone", "")},
		"near a block that is gone": {{Op: opCreate, Key: "n1", Role: "process", Near: "gone", Title: "x"}}} {
		if v, err = verdict(order(), Approved{"s1", steps}); err != nil || v.Holds || len(v.Stale) != 1 {
			t.Errorf("%s: %+v %v", name, v, err)
		}
	}
	// Somebody linked the block to a flowchart it calls after the list was made.
	if v, err = verdict(called(), Approved{"s1", []Step{linkStep("A-a", "A-e", ""), {Op: opRemove, Actor: "A-c"}}}); err != nil || v.Holds || len(v.Stale) != 1 {
		t.Errorf("a call would go with the block: %+v %v", v, err)
	}
}

// The set approved is refused whole when two of it undo each other or nothing is left, and an item
// carried out already is left out, not refused.
func TestVerifyTogether(t *testing.T) {
	approve := func(r Result, ids ...string) []Approved {
		var items []Approved
		for _, item := range r.Items {
			if len(ids) == 0 || slices.Contains(ids, item.ID) {
				items = append(items, Approved{item.ID, item.Steps})
			}
		}
		return items
	}
	told := func(d drawn, items []Approved) string {
		t.Helper()
		v, err := verdict(d, items...)
		if err != nil {
			t.Fatal(err)
		}
		return jsonOf(v)
	}

	labels := draw([]Block{start("s"), choice("d", "ok?"), step("x", "x"), step("y", "y"), end("e")}, "s>d", "d>x:yes", "d>y", "x>y", "y>e")
	r, dropped := labels.checked(t, `{"kind":"redirect","from":"A-d","to":"A-y","newTo":"A-e"}`)
	same(t, len(dropped), 0)
	same(t, conflicts(r), map[string][]string{"r1": {"s1"}, "s1": {"r1"}})
	same(t, told(labels, approve(r)), `{"holds":false,"partial":false,"stale":[],"conflicts":[["r1","s1"]],"newIssues":[]}`)
	same(t, told(labels, approve(r, "s1")), `{"holds":true,"partial":false,"stale":[],"conflicts":[],"newIssues":[]}`)

	// Two blocks linked to nothing are all there is.
	lone := draw([]Block{step("a", "a"), step("b", "b")})
	r, _ = lone.checked(t)
	same(t, lone.told(t), []string{"start.missing", "block.isolated a", "block.isolated b"})
	same(t, told(lone, approve(r, "r2", "r3")), `{"holds":false,"partial":false,"stale":[],"conflicts":[],"newIssues":[{"ruleId":"layer.empty","blocks":[]}]}`)

	branch := draw([]Block{start("s"), choice("d", "ok?"), step("a", "a"), step("b", "b"), end("e")}, "s>d", "d>a:yes", "a>b", "b>e")
	r, _ = branch.checked(t, `{"kind":"insert","from":"A-d","to":"A-a","title":"Notify","role":"process"}`)
	insert := Approved{"s2", r.Items[1].Steps}
	oneBranch := approve(r, "r1")
	same(t, told(branch, []Approved{insert}), `{"holds":true,"partial":false,"stale":[],"conflicts":[],"newIssues":[]}`)
	// Another answer of the same words is no sign that the insert is done.
	twice := draw([]Block{start("s"), choice("d", "ok?"), step("a", "a"), step("b", "b"), end("e")}, "s>d", "d>a:yes", "d>b:yes", "a>e", "b>e")
	r, _ = twice.checked(t, `{"kind":"insert","from":"A-d","to":"A-a","title":"Notify","role":"process"}`)
	same(t, told(twice, approve(r, "s1")), `{"holds":true,"partial":false,"stale":[],"conflicts":[],"newIssues":[]}`)
	done := branch
	done.layer.Blocks = append(slices.Clone(branch.layer.Blocks), Block{ID: 6, ActorID: "A-new", Title: "Refuse", BlockID: "process"})
	done.layer.Links = append(slices.Clone(branch.layer.Links), Link{ID: 2000, Source: 2, Target: 6, Label: "No"}, Link{ID: 2001, Source: 6, Target: 5})
	rename := Approved{"s9", []Step{{Op: opRename, Actor: "A-b", Title: "b", To: "Pack"}}}
	same(t, told(done, append(oneBranch, rename)), `{"holds":true,"partial":false,"stale":["r1"],"conflicts":[],"newIssues":[]}`)
	same(t, told(done, oneBranch), `{"holds":false,"partial":false,"stale":["r1"],"conflicts":[],"newIssues":[]}`)
}

// drawAny is a layer nobody drew, several flowcharts at times, with a picture here and there and titles
// that name a role.
func drawAny(roll func(int) int) drawn {
	count := 4 + roll(10)
	var blocks []Block
	for i := range count {
		name := fmt.Sprint("b", i)
		switch at := roll(4); {
		case i%6 == 0:
			blocks = append(blocks, start(name))
		case i%6 == 1:
			blocks = append(blocks, end(name))
		case at < 2 && roll(9) == 0:
			blocks = append(blocks, picture(name))
		case at < 2 && roll(6) == 0:
			blocks = append(blocks, step(name, "Input: "+name))
		case at < 2:
			blocks = append(blocks, step(name, name))
		default:
			blocks = append(blocks, choice(name, name))
		}
	}
	labels := []string{"", "", "yes", "no", "Так", "small"}
	var links []string
	for range count + roll(count) {
		pair := fmt.Sprintf("b%d>b%d", roll(count), roll(count))
		if !slices.ContainsFunc(links, func(k string) bool { return strings.HasPrefix(k, pair+":") }) {
			links = append(links, pair+":"+labels[roll(len(labels))])
		}
	}
	return draw(blocks, links...)
}

func planeOf(t *testing.T, d drawn) *plane {
	t.Helper()
	scope, err := d.layer.Scope(nil)
	if err != nil {
		t.Fatal(err)
	}
	return newPlane(scope, check(scope, false))
}

// Every fix mends its own error, and makes no other, alone or beside any other fix it does not collide
// with: that is why findConflicts judges no pair of them.
func TestFixesMakeNoError(t *testing.T) {
	fixes, pairs, mended := 0, 0, map[string]int{}
	for seed := 1; seed <= 6000; seed++ {
		p := planeOf(t, drawAny(dice(seed)))
		var all [][]Step
		for _, i := range p.audit.issues {
			steps := p.fix(i)
			if len(steps) == 0 {
				continue
			}
			if fresh, _ := p.newIssues(steps); len(fresh) > 0 {
				t.Fatalf("seed %d: %v makes %v", seed, steps, fresh)
			}
			mended[i.rule]++
			if left := check(p.layer.apply(steps), false); slices.ContainsFunc(left.issues, func(l issue) bool { return l.key() == i.key() }) {
				t.Fatalf("seed %d: %v does not mend %v", seed, steps, i)
			}
			for _, other := range all {
				if collide(touched(steps), touched(other)) {
					continue
				}
				if fresh, _ := p.newIssues(steps, other); len(fresh) > 0 {
					t.Fatalf("seed %d: %v and %v make %v", seed, steps, other, fresh)
				}
				pairs++
			}
			all = append(all, steps)
			fixes++
		}
	}
	if fixes < 1000 || pairs < 1000 || len(mended) != 5 {
		t.Errorf("only %d fixes and %d pairs were tried: %v", fixes, pairs, mended)
	}
}

// Judging only the flowcharts a change is made in finds what judging the whole layer does. Two
// cases aside, where the whole layer would tell of errors in flowcharts nobody touched: a Start or an
// End the change leaves linked to nothing, which counts for every one of them, and the layer's only
// Start gone.
func TestPartIsEnough(t *testing.T) {
	tried, broken := 0, 0
	for seed := 1; seed <= 3000; seed++ {
		roll := dice(seed)
		d := drawAny(roll)
		p := planeOf(t, d)
		now := errataOf(p.audit.issues)
		for range 6 {
			any := func() Block { return d.layer.Blocks[roll(len(d.layer.Blocks))] }
			s := suggestion{Kind: []string{"remove", "retype", "redirect", "insert"}[roll(4)], Role: []string{"process", "decision"}[roll(2)], Title: "new",
				Actor: any().ActorID, From: any().ActorID, To: any().ActorID, NewTo: any().ActorID}
			if len(d.layer.Links) > 0 {
				k := d.layer.Links[roll(len(d.layer.Links))]
				s.From, s.To = p.blocks[k.Source].ActorID, p.blocks[k.Target].ActorID
			}
			made, ok := p.planFor(s)
			if !ok {
				continue
			}
			changed := p.layer.apply(made.steps)
			linked := ways(changed.flow(), both)
			if slices.ContainsFunc(changed.Blocks, func(b Block) bool {
				return b.role() == terminal && len(linked[b.ID]) == 0 && len(p.out[b.ID])+len(p.in[b.ID]) > 0
			}) {
				continue
			}
			after := check(changed, false)
			if len(after.starts) == 0 && len(p.audit.starts) > 0 {
				continue
			}
			whole := len(now.fresh(after.issues)) > 0
			if got := p.breaks(made.steps); got != whole {
				t.Fatalf("seed %d: %+v on %+v: the part says %v, the layer %v", seed, made.steps, p.layer, got, whole)
			}
			tried++
			if whole {
				broken++
			}
		}
	}
	if tried < 1000 || broken < 300 {
		t.Errorf("only %d changes were tried, %d of them break", tried, broken)
	}
}

// The list keeps to its size: what comes first stays, the rest is counted.
func TestResultSize(t *testing.T) {
	blocks := []Block{start("s"), end("e")}
	links := []string{"s>e"}
	for i := range 300 {
		blocks = append(blocks, step(fmt.Sprint("b", i), strings.Repeat("Дія ", 20)))
	}
	r, _ := draw(blocks, links...).checked(t)
	if n := len(jsonOf(r)); n > MaxResultBytes || n < MaxResultBytes*9/10 {
		t.Errorf("%d bytes", n)
	}
	if r.Counts.Issues != 300 || r.Counts.Items != len(r.Items) || r.Counts.LeftOut != 300-len(r.Items) {
		t.Errorf("%+v, %d items", r.Counts, len(r.Items))
	}
	// Conflicts make it longer than the items alone: still within, and none names an item left out.
	var renames []string
	for i := range 20 {
		renames = append(renames, fmt.Sprintf(`{"kind":"rename","actor":"A-ship","title":"%s %d","description":"%s"}`, strings.Repeat("ї", 190), i, strings.Repeat("ї", 1000)))
	}
	r, _ = order().checked(t, renames...)
	if n := len(jsonOf(r)); n > MaxResultBytes || r.Counts.LeftOut == 0 || r.Counts.Suggestions != 20 {
		t.Errorf("%d bytes, %+v", n, r.Counts)
	}
	for _, item := range r.Items {
		same(t, len(item.ConflictsWith), len(r.Items)-1)
	}
}

// A cut-off piece taken off whole leaves nothing of its part, and the layer is not broken by that.
func TestCutOffPieceGoes(t *testing.T) {
	for name, more := range map[string][]Block{"alone": nil, "beside a lone End": {end("spare")}} {
		d := draw(append([]Block{start("start"), step("work", "Work"), end("end"), step("stray", "Stray")}, more...), "start>work", "work>end", "stray>stray")
		r, dropped := Check(d.layer, []json.RawMessage{json.RawMessage(`{"kind":"rework","headline":"h","steps":[{"op":"remove","actor":"A-stray"}]}`)})
		if len(dropped) > 0 || r.Counts.Suggestions != 1 {
			t.Errorf("%s: %+v, dropped %v", name, r.Items, dropped)
		}
	}
}

// Looking for pairs has a bound: a long flowchart with many changes of its links is still answered soon.
func TestPairWorkIsBounded(t *testing.T) {
	const count = 2000
	l := long(count, func(int) bool { return true })
	p := newPlane(l, check(l, false))
	var items []Item
	for i := range 60 {
		from, to := fmt.Sprint("actor-", i*30+1), fmt.Sprint("actor-", i*30+2)
		made, ok := p.planFor(suggestion{Kind: "insert", From: from, To: to, Title: "new", Role: "process"})
		if !ok || p.breaks(made.steps) {
			t.Fatalf("%s to %s", from, to)
		}
		items = append(items, Item{ID: fmt.Sprint("s", i), RuleID: "ai.insert", Steps: made.steps})
	}
	p.work = maxPairWork - 10*count
	p.findConflicts(items)
	if p.work < maxPairWork || p.work > maxPairWork+2*count {
		t.Errorf("%d blocks were judged, %d is the bound", p.work, maxPairWork)
	}
}
