package publicapi

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/internal/simfake"
)

// A posting's originalDate (the date of the document's line) reaches sim-api on its leg — every
// leg of a transfer — and the dry run's diff shows it; a posting without one is sent without it.
func TestOntologyApplyOriginalDate(t *testing.T) {
	c, f, _ := kbClient(t)
	const june2, june5, june9 = int64(1748865600000), int64(1749124800000), int64(1749470400000)
	patch := func(dry bool) string {
		return `{"operationId":"kb-test-date","dryRun":` + strconv.FormatBool(dry) + `,` +
			`"actors":[{"key":"a","form":"Counterparty","title":"Dated A"},{"key":"b","form":"Counterparty","title":"Dated B"}],` +
			`"transactions":[{"key":"in1","actor":"a","account":"Money","currency":"UAH","amount":10,"originalDate":1748865600000},` +
			`{"key":"in2","actor":"a","account":"Money","currency":"UAH","amount":20,"originalDate":1749124800000},` +
			`{"key":"now","actor":"b","account":"Money","currency":"UAH","amount":30}],` +
			`"transfers":[{"key":"pay","originalDate":1749470400000,"from":[{"actor":"a","account":"Money","currency":"UAH","amount":5}],` +
			`"to":[{"actor":"b","account":"Money","currency":"UAH","amount":5}]}]}`
	}
	dry := mustApply(t, c, patch(true))
	got := map[string]int64{}
	for _, p := range dry.Postings {
		got[p.Key] = p.OriginalDate
	}
	if got["in1"] != june2 || got["in2"] != june5 || got["now"] != 0 || got["pay"] != june9 {
		t.Fatalf("dry run dates: %v", got)
	}
	if raw, _ := json.Marshal(dry.Postings); strings.Count(string(raw), `"originalDate"`) != 3 {
		t.Fatalf("an undated posting carries originalDate: %s", raw)
	}
	out := mustApply(t, c, patch(false))
	if postingStatuses(out) != "a=created b=created in1=posted in2=posted now=posted pay=posted" {
		t.Fatalf("%s: %s", postingStatuses(out), out.Summary)
	}
	_, postings, _ := f.LedgerSnapshot()
	want := map[string]int64{"kb-test-date:in1": june2, "kb-test-date:in2": june5, "kb-test-date:now": 0,
		"kb-test-date:pay:f0": june9, "kb-test-date:pay:t0": june9}
	if len(postings) != len(want) {
		t.Fatalf("%d postings: %+v", len(postings), postings)
	}
	for _, p := range postings {
		if d, ok := want[p.Ref]; !ok || p.OriginalDate != d {
			t.Errorf("posting %s: originalDate %d, want %d", p.Ref, p.OriginalDate, d)
		}
	}
}

// originalDate is Unix milliseconds sim-api keeps: seconds (sim-api would read them as seconds,
// the patch refuses the ambiguity), a negative value and a date past 2038-01-19 are refused.
func TestOntologyOriginalDateShape(t *testing.T) {
	const actor = `{"operationId":"x","actors":[{"key":"a","formId":1,"title":"A"}],`
	for _, tc := range []struct{ patch, want string }{
		{actor + `"transactions":[{"key":"t","actor":"a","account":"N","currency":"C","amount":1,"originalDate":1748779200}]}`, `transaction t: originalDate is the business date in Unix milliseconds`},
		{actor + `"transactions":[{"key":"t","actor":"a","account":"N","currency":"C","amount":1,"originalDate":-1}]}`, `transaction t: originalDate`},
		{actor + `"transactions":[{"key":"t","actor":"a","account":"N","currency":"C","amount":1,"originalDate":2147483647001}]}`, `transaction t: originalDate`},
		{actor + `"transfers":[{"key":"p","originalDate":1748779200,"from":[{"actor":"a","account":"N","currency":"C","amount":1}],"to":[{"actor":"a","account":"N","currency":"C","amount":1}]}]}`, `transfer p: originalDate`},
	} {
		var in OntologyInput
		if err := json.Unmarshal([]byte(tc.patch), &in); err != nil {
			t.Fatal(err)
		}
		if err := in.checkShape(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.patch, err)
		}
	}
	for _, ms := range []string{"2147483648", "1748779200000", "2147483647000"} {
		var in OntologyInput
		patch := actor + `"transactions":[{"key":"t","actor":"a","account":"N","currency":"C","amount":1,"originalDate":` + ms + `}]}`
		if err := json.Unmarshal([]byte(patch), &in); err != nil {
			t.Fatal(err)
		}
		if err := in.checkShape(); err != nil {
			t.Errorf("originalDate %s refused: %v", ms, err)
		}
	}
}

// A repeat finds a posting by its ref and posts nothing: when the patch now gives another date,
// the answer shows the date the ledger keeps and says so, never the patch's.
func TestOntologyApplyRepeatKeepsDate(t *testing.T) {
	c, _, _ := kbClient(t)
	const june2, june9 = int64(1748865600000), int64(1749470400000)
	patch := func(txDate, payDate string) string {
		return `{"operationId":"kb-test-redate","actors":[{"key":"a","form":"Counterparty","title":"Redated A"},{"key":"b","form":"Counterparty","title":"Redated B"}],` +
			`"transactions":[{"key":"in","actor":"a","account":"Money","currency":"UAH","amount":10` + txDate + `}],` +
			`"transfers":[{"key":"pay"` + payDate + `,"from":[{"actor":"a","account":"Money","currency":"UAH","amount":5}],` +
			`"to":[{"actor":"b","account":"Money","currency":"UAH","amount":5}]}]}`
	}
	mustApply(t, c, patch("", `,"originalDate":1749470400000`))
	same := mustApply(t, c, patch("", `,"originalDate":1749470400000`))
	for _, p := range same.Postings {
		if p.Status != "exists" || strings.Contains(p.Detail, "posted earlier dated") {
			t.Fatalf("a repeat with the same dates: %+v", p)
		}
	}
	again := mustApply(t, c, patch(`,"originalDate":1748865600000`, `,"originalDate":1748865600000`))
	got := map[string]OntologyPostingOut{}
	for _, p := range again.Postings {
		got[p.Key] = p
	}
	if in := got["in"]; in.Status != "exists" || in.OriginalDate != 0 || !strings.Contains(in.Detail, "posted earlier without a date") {
		t.Fatalf("an undated posting re-dated by a repeat: %+v", in)
	}
	if pay := got["pay"]; pay.Status != "exists" || pay.OriginalDate != june9 || !strings.Contains(pay.Detail, "not 1748865600000") {
		t.Fatalf("a dated transfer re-dated by a repeat: %+v", pay)
	}
	// A repeat naming no date shows the date the ledger keeps, if one was set.
	plain := mustApply(t, c, patch("", ""))
	for _, p := range plain.Postings {
		if want := map[string]int64{"in": 0, "pay": june9}[p.Key]; p.Status != "exists" || p.OriginalDate != want || strings.Contains(p.Detail, "posted earlier dated") {
			t.Errorf("a repeat without dates: %+v, want originalDate %d", p, want)
		}
	}
}

// A close posted in a later call takes the date its hold was posted with; each posting of a
// two-step transfer is judged by its own legs.
func TestOntologyApplyHoldDateAcrossCalls(t *testing.T) {
	c, f, _ := kbClient(t)
	const june2, june9 = int64(1748865600000), int64(1749470400000)
	actors := `"actors":[{"key":"a","form":"Counterparty","title":"Later A"},{"key":"b","form":"Counterparty","title":"Later B"}],`
	hold := `{"key":"h","type":"authorized","originalDate":%d,"from":[{"actor":"a","account":"Money","currency":"UAH","amount":5}],"to":[{"actor":"b","account":"Money","currency":"UAH","amount":5}]}`
	mustApply(t, c, `{"operationId":"kb-test-later",`+actors+`"transfers":[`+fmt.Sprintf(hold, june2)+`]}`)
	out := mustApply(t, c, `{"operationId":"kb-test-later",`+actors+`"transfers":[{"key":"done","hold":"h","type":"completed",`+
		`"from":[{"actor":"a","account":"Money","currency":"UAH","amount":5}],"to":[{"actor":"b","account":"Money","currency":"UAH","amount":5}]}]}`)
	if postingStatuses(out) != "a=exists b=exists done=posted" || out.Postings[0].OriginalDate != june2 ||
		!strings.Contains(out.Postings[0].Detail, "as its posted hold keeps") {
		t.Fatalf("%s: %+v", postingStatuses(out), out.Postings)
	}
	_, postings, _ := f.LedgerSnapshot()
	for _, p := range postings {
		if p.OriginalDate != june2 {
			t.Errorf("leg %s dated %d, want the hold's %d", p.Ref, p.OriginalDate, june2)
		}
	}
	// The hold re-dated to the close's date is still told apart from the close: its own legs keep June 2.
	again := mustApply(t, c, `{"operationId":"kb-test-later",`+actors+`"transfers":[`+fmt.Sprintf(hold, june9)+`,{"key":"done","hold":"h","type":"completed","originalDate":1748865600000}]}`)
	if h := again.Postings[0]; h.Status != "exists" || h.OriginalDate != june2 || !strings.Contains(h.Detail, "not 1749470400000") {
		t.Fatalf("hold: %+v", h)
	}
	if d := again.Postings[1]; d.Status != "exists" || d.OriginalDate != june2 || strings.Contains(d.Detail, "posted earlier dated") {
		t.Fatalf("close: %+v", d)
	}
}

// A close without its own date takes its hold's from the same patch: sim-api dates the closing legs
// by what they carry and copies nothing from the hold.
func TestOntologyApplyHoldCloseDate(t *testing.T) {
	c, f, _ := kbClient(t)
	const june5 = int64(1749124800000)
	patch := func(dry bool) string {
		return `{"operationId":"kb-test-hold-date","dryRun":` + strconv.FormatBool(dry) + `,` +
			`"actors":[{"key":"a","form":"Counterparty","title":"Held A"},{"key":"b","form":"Counterparty","title":"Held B"}],` +
			`"transfers":[{"key":"h","type":"authorized","originalDate":1749124800000,"from":[{"actor":"a","account":"Money","currency":"UAH","amount":5}],` +
			`"to":[{"actor":"b","account":"Money","currency":"UAH","amount":5}]},{"key":"done","hold":"h","type":"completed"}]}`
	}
	for _, p := range mustApply(t, c, patch(true)).Postings {
		if p.OriginalDate != june5 {
			t.Fatalf("dry run: %s dated %d", p.Key, p.OriginalDate)
		}
	}
	mustApply(t, c, patch(false))
	_, postings, _ := f.LedgerSnapshot()
	if len(postings) != 4 {
		t.Fatalf("%+v", postings)
	}
	for _, p := range postings {
		if p.OriginalDate != june5 {
			t.Errorf("leg %s dated %d, want the hold's %d", p.Ref, p.OriginalDate, june5)
		}
	}
	for _, p := range mustApply(t, c, patch(false)).Postings {
		if p.Status != "exists" || strings.Contains(p.Detail, "posted earlier dated") {
			t.Errorf("a repeat: %+v", p)
		}
	}
}

// A close without its own date follows its posted hold, not the patch's new date for it: an
// undated hold gives an undated close, and a repeat does not blame the close for the hold's date.
func TestOntologyApplyCloseFollowsPostedHold(t *testing.T) {
	c, f, _ := kbClient(t)
	actors := `"actors":[{"key":"a","form":"Counterparty","title":"Posted A"},{"key":"b","form":"Counterparty","title":"Posted B"}],`
	legs := `"from":[{"actor":"a","account":"Money","currency":"UAH","amount":5}],"to":[{"actor":"b","account":"Money","currency":"UAH","amount":5}]`
	mustApply(t, c, `{"operationId":"kb-test-posted",`+actors+`"transfers":[{"key":"h","type":"authorized",`+legs+`}]}`)
	patch := `{"operationId":"kb-test-posted",` + actors + `"transfers":[{"key":"h","type":"authorized","originalDate":1749124800000,` + legs + `},{"key":"done","hold":"h","type":"completed"}]}`
	out := mustApply(t, c, patch)
	if h, d := out.Postings[0], out.Postings[1]; h.Status != "exists" || h.OriginalDate != 0 || d.Status != "posted" || d.OriginalDate != 0 ||
		!strings.Contains(d.Detail, "dated at posting, as its posted hold") {
		t.Fatalf("hold %+v, close %+v", h, d)
	}
	_, postings, _ := f.LedgerSnapshot()
	for _, p := range postings {
		if p.OriginalDate != 0 {
			t.Errorf("leg %s dated %d: the hold was posted undated", p.Ref, p.OriginalDate)
		}
	}
	if d := mustApply(t, c, patch).Postings[1]; d.Status != "exists" || strings.Contains(d.Detail, "posted earlier") {
		t.Fatalf("a repeat blames the close: %+v", d)
	}
}

// A close whose posted hold comes back without legs keeps the patch's view and says the hold's
// date is not read back; a close that is not posted carries no note.
func TestOntologyApplyCloseHoldLegsUnread(t *testing.T) {
	c, f, _ := kbClient(t)
	actors := `"actors":[{"key":"a","form":"Counterparty","title":"Unread A"},{"key":"b","form":"Counterparty","title":"Unread B"}],`
	legs := `"from":[{"actor":"a","account":"Money","currency":"UAH","amount":5}],"to":[{"actor":"b","account":"Money","currency":"UAH","amount":5}]`
	mustApply(t, c, `{"operationId":"kb-test-unread",`+actors+`"transfers":[{"key":"h","type":"authorized","originalDate":1748865600000,`+legs+`}]}`)
	f.Set(func(s *simfake.Server) { s.KB.NoTransferLegs = true })
	out := mustApply(t, c, `{"operationId":"kb-test-unread",`+actors+`"transfers":[{"key":"done","hold":"h","type":"completed",`+legs+`}]}`)
	if d := out.Postings[0]; d.Status != "posted" || d.OriginalDate != 0 || !strings.Contains(d.Detail, "its hold's date is not read back: dated at posting") {
		t.Fatalf("close: %+v", d)
	}
	// A hold this run posts itself needs no read back: its close takes its date, untold.
	actors2 := `"actors":[{"key":"a","form":"Counterparty","title":"Unread C"},{"key":"b","form":"Counterparty","title":"Unread D"}],`
	same := mustApply(t, c, `{"operationId":"kb-test-unread-2",`+actors2+`"transfers":[{"key":"h","type":"authorized","originalDate":1749124800000,`+legs+`},{"key":"done","hold":"h","type":"completed"}]}`)
	if d := same.Postings[1]; d.Status != "posted" || d.OriginalDate != 1749124800000 || strings.Contains(d.Detail, "read back") {
		t.Fatalf("close of a hold posted now: %+v", d)
	}
}
