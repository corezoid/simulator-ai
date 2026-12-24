package publicapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Phase b: the ledger, after the structure. Every posting carries ref "<operationId>:<key>" and is
// looked up by it first, so a repeated patch posts nothing twice. A workspace whose ledger is still
// the legacy one refuses the first write (ledgerWrongAPI): the structure stays, the postings are
// skipped and the answer says so.

// errLegacyLedger stops phase b on a workspace still on the legacy ledger.
var errLegacyLedger = errors.New("legacy ledger")

// ledgerRun is phase b's state: account rows by slot, and the answer's postings.
type ledgerRun struct {
	c    *Client
	p    *ontologyPlan
	rows map[accountSlot][2]string // credit, debit
	out  []OntologyPostingOut
}

// row is the account row a leg posts to: its credit row, or its debit row.
func (r *ledgerRun) row(ctx context.Context, l OntologyLeg, debit bool) (string, error) {
	pair, ok := r.p.pairs[[2]string{trimmed(l.Account), trimmed(l.Currency)}]
	if !ok || pair.NameID == "" {
		return "", fmt.Errorf("account %s / %s is not resolved", l.Account, l.Currency)
	}
	slot := accountSlot{actor: l.Actor, pair: pair, kind: accountKindOf(l.AccountType)}
	got, ok := r.rows[slot]
	if !ok {
		credit, debitRow, err := r.c.accountRows(ctx, r.p.byKey[l.Actor].id, slot)
		if err != nil {
			return "", fmt.Errorf("%s account %s / %s of %q: %w", slot.kind, l.Account, l.Currency, l.Actor, err)
		}
		got = [2]string{credit, debitRow}
		r.rows[slot] = got
	}
	if debit {
		return got[1], nil
	}
	return got[0], nil
}

// applyLedger runs phase b and answers whether the ledger is the legacy one.
func (c *Client) applyLedger(ctx context.Context, p *ontologyPlan) ([]OntologyPostingOut, bool, error) {
	r := &ledgerRun{c: c, p: p, rows: map[accountSlot][2]string{}, out: p.plannedPostings("")}
	err := r.transactions(ctx)
	if err == nil {
		err = r.transfers(ctx)
	}
	if errors.Is(err, errLegacyLedger) {
		for i := range r.out {
			if r.out[i].Status == "plan" {
				r.out[i].Status = "skipped"
			}
		}
		return r.out, true, nil
	}
	return r.out, false, err
}

func trimmed(s string) string { return strings.TrimSpace(s) }

// transactions posts the one-sided events not posted yet, all-or-nothing in one atom call.
func (r *ledgerRun) transactions(ctx context.Context) error {
	ts := r.p.in.Transactions
	if len(ts) == 0 {
		return nil
	}
	accounts := make([]string, len(ts))
	lookups := make([]any, len(ts))
	for i, t := range ts {
		ref := r.out[i].Ref
		row, err := r.row(ctx, t.OntologyLeg, t.Side == "debit")
		if err != nil {
			return err
		}
		accounts[i] = row
		lookups[i] = map[string]any{"accId": r.c.workspace(), "accountId": row, "ref": ref}
	}
	found, err := r.c.eachItems(ctx, "transaction/by-ref/get", lookups)
	if err != nil {
		return err
	}
	base := 0
	var legs []map[string]any
	var pending []int
	for i, t := range ts {
		var got struct {
			Transaction struct {
				ID           int64  `json:"id"`
				Type         string `json:"type"`
				OriginalDate int64  `json:"originalDate"`
				CreatedAt    int64  `json:"createdAt"`
			} `json:"transaction"`
		}
		if e := found[i].err; e != nil && e.Reason != "notFound" && e.Reason != "noFoundOrNoAccess" {
			// Unsure whether it was posted: posting again could post it twice.
			return r.refused(e, []int{base + i})
		}
		if found[i].err == nil && json.Unmarshal(found[i].raw, &got) == nil && got.Transaction.ID > 0 {
			o := &r.out[base+i]
			o.Status, o.ID = "exists", strconv.FormatInt(got.Transaction.ID, 10)
			if got.Transaction.Type == "declined" {
				o.Status, o.Error = "failed", "declined earlier (past the account's limits); its ref is spent: post it under a new key"
			} else {
				keptDate(o, t.OriginalDate, []legDate{{Date: got.Transaction.OriginalDate, CreatedAt: got.Transaction.CreatedAt}})
			}
			continue
		}
		leg := map[string]any{"accountId": accounts[i], "amount": t.Amount, "ref": r.out[base+i].Ref}
		if t.Comment != "" {
			leg["comment"] = t.Comment
		}
		if t.OriginalDate != 0 {
			leg["originalDate"] = t.OriginalDate
		}
		legs, pending = append(legs, leg), append(pending, base+i)
	}
	if len(legs) == 0 {
		return nil
	}
	posted, err := call[map[string]any, struct {
		List []struct {
			ID   int64  `json:"id"`
			Ref  string `json:"ref"`
			Type string `json:"type"`
		} `json:"list"`
	}](ctx, r.c, "transaction/atom/create", map[string]any{"accId": r.c.workspace(), "transactions": legs})
	if err != nil {
		return r.refused(err, pending)
	}
	for j, i := range pending {
		r.out[i].Status = "posted"
		if j < len(posted.List) {
			r.out[i].ID = strconv.FormatInt(posted.List[j].ID, 10)
			if posted.List[j].Type == "declined" {
				r.out[i].Status, r.out[i].Error = "failed", "declined: past the account's limits; nothing moved"
			}
		}
	}
	return nil
}

func sideOf(side string) string {
	if side == "debit" {
		return "debit on"
	}
	return "credit on"
}

// refused marks the postings a ledger write did not make; a legacy ledger stops phase b quietly,
// and so does, in a mixed one, a name the legacy API posts (alone: ledgerWrongAPI; beside a name of
// this API: ledgerMixedBackends — never split to get round it).
func (r *ledgerRun) refused(err error, pending []int) error {
	var api *APIError
	if asAPI(err, &api) && (api.Reason == "ledgerWrongAPI" || api.Reason == "ledgerMixedBackends") {
		return errLegacyLedger
	}
	for _, i := range pending {
		r.out[i].Status, r.out[i].Error = "failed", err.Error()
	}
	return fmt.Errorf("the structure is written, a posting was refused: %w", err)
}

type transferWire struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	// legs are its ledger legs (transfer/by-ref/get with legs): both steps of a two-step one.
	legs []legDate
}

// legDate is a stored leg's business date and creation time: sim-api answers an undated leg's
// originalDate as its createdAt.
type legDate struct {
	Ref       string `json:"ref"`
	Date      int64  `json:"originalDate"`
	CreatedAt int64  `json:"createdAt"`
}

// transferByRef reads a transfer by its ref, with its legs when asked: transfer/by-ref/get
// answers {transfer: {...}, legs} (legs only for with: ["legs"]).
func (c *Client) transferByRef(ctx context.Context, ref string, legs bool) (transferWire, error) {
	params := map[string]any{"accId": c.workspace(), "ref": ref}
	if legs {
		params["with"] = []string{"legs"}
	}
	got, err := call[map[string]any, struct {
		Transfer transferWire `json:"transfer"`
		Legs     []legDate    `json:"legs"`
	}](ctx, c, "transfer/by-ref/get", params)
	got.Transfer.legs = got.Legs
	return got.Transfer, err
}

// legsOf are the legs one posting of the transfer made: refs <ref>:f<i> and <ref>:t<i>.
func (w transferWire) legsOf(ref string) []legDate {
	var out []legDate
	for _, l := range w.legs {
		if strings.HasPrefix(l.Ref, ref+":") {
			out = append(out, l)
		}
	}
	return out
}

// setDate is the latest business date of the legs that one was set on (not their posting time).
func setDate(legs []legDate) int64 {
	var d int64
	for _, l := range legs {
		if l.Date != l.CreatedAt {
			d = max(d, l.Date)
		}
	}
	return d
}

// closeDateNote says a close is dated as its posted hold, not as the patch's view of it.
func closeDateNote(d int64) string {
	if d == 0 {
		return "dated at posting, as its posted hold (not the patch's date for the hold)"
	}
	return fmt.Sprintf("dated %d, as its posted hold keeps", d)
}

// keptDate answers, for a posting found already posted, the business date the ledger keeps: a ref
// posts once, so the patch's own originalDate changes nothing when it is another.
func keptDate(o *OntologyPostingOut, asked int64, kept []legDate) {
	note := func(s string) { o.Detail = strings.TrimPrefix(o.Detail+"; ", "; ") + s }
	if len(kept) == 0 {
		if o.OriginalDate != 0 {
			o.OriginalDate = 0
			note("posted earlier; its date is not read back")
		}
		return
	}
	set := setDate(kept) // 0 when dated at posting
	o.OriginalDate = set
	same := true
	for _, l := range kept {
		same = same && l.Date == asked
	}
	switch {
	case asked == 0 || same:
	case set == 0:
		note(fmt.Sprintf("posted earlier without a date (dated at posting), not %d: its ref is spent, the date stays", asked))
	default:
		note(fmt.Sprintf("posted earlier dated %d, not %d: its ref is spent, the date stays", set, asked))
	}
}

// transfers posts each exchange not posted yet, in patch order; a failure stops the rest.
func (r *ledgerRun) transfers(ctx context.Context) error {
	base := len(r.p.in.Transactions)
	for i, t := range r.p.in.Transfers {
		o := &r.out[base+i]
		own := t.OriginalDate
		t.OriginalDate = r.p.dateOf(t)
		closeNote := "" // told once the close is posted
		if t.Hold != "" {
			// sim-api closes a hold in place: step 2 updates the step-1 transfer's type and keeps
			// no ref of its own, so a close is done once its hold is no longer authorized.
			done, hold, err := r.closedHold(ctx, t, own, base+i)
			if err != nil {
				return err
			}
			if done {
				continue
			}
			// A close without its own date takes the date its posted hold keeps (none: dated at
			// posting); the dry run, which reads no ledger, showed the patch's view, so a change is told.
			legs := hold.legsOf(postingRef(r.p.in.OperationID, t.Hold))
			switch {
			case own != 0 || hold.ID == "" || len(legs) == 0 && r.postedNow(t.Hold):
			case len(legs) == 0 && t.OriginalDate == 0:
				closeNote = "its hold's date is not read back: dated at posting"
			case len(legs) == 0:
				closeNote = fmt.Sprintf("its hold's date is not read back: dated %d as the patch gives the hold", t.OriginalDate)
			case setDate(legs) != t.OriginalDate:
				t.OriginalDate = setDate(legs)
				closeNote = closeDateNote(t.OriginalDate)
			}
		}
		earlier, err := r.c.transferByRef(ctx, o.Ref, true)
		if err == nil && earlier.ID != "" {
			o.Status, o.ID = "exists", earlier.ID
			if earlier.Type == "declined" {
				o.Status, o.Error = "failed", "declined earlier (a leg past its account's limits); its ref is spent: post it under a new key"
			} else {
				keptDate(o, t.OriginalDate, earlier.legsOf(o.Ref))
			}
			continue
		}
		if err != nil && !isNotFound(err) {
			return r.refused(err, []int{base + i})
		}
		params, err := r.transferParams(ctx, t, o.Ref)
		if err != nil {
			o.Status, o.Error = "failed", err.Error()
			return fmt.Errorf("transfer %q: %w", t.Key, err)
		}
		made, err := call[map[string]any, struct {
			Transfer transferWire `json:"transfer"`
		}](ctx, r.c, "transfer/create", params)
		if err != nil {
			return r.refused(err, []int{base + i})
		}
		o.Status, o.ID = "posted", made.Transfer.ID
		if made.Transfer.Type == "declined" {
			o.Status, o.Error = "failed", "declined: a leg is past its account's limits; nothing moved"
		} else if o.OriginalDate = t.OriginalDate; closeNote != "" {
			o.Detail = strings.TrimPrefix(o.Detail+"; ", "; ") + closeNote
		}
	}
	return nil
}

// postedNow says this run posted the patch's transfer key (with the date the patch gives it).
func (r *ledgerRun) postedNow(key string) bool {
	base := len(r.p.in.Transactions)
	for j, h := range r.p.in.Transfers {
		if h.Key == key {
			return r.out[base+j].Status == "posted"
		}
	}
	return false
}

// isNotFound says a by-ref read found nothing (rather than failing).
func isNotFound(err error) bool {
	var api *APIError
	return asAPI(err, &api) && (api.Reason == "notFound" || api.Reason == "noFoundOrNoAccess")
}

// closedHold says whether the hold t closes is closed already: as t asks (exists), or otherwise
// (failed, nothing to do). A hold still authorized, or not posted yet, is for t to close. It
// answers the hold as read, its legs with it; own is the close's own originalDate.
func (r *ledgerRun) closedHold(ctx context.Context, t OntologyTransfer, own int64, i int) (bool, transferWire, error) {
	o := &r.out[i]
	hold, err := r.c.transferByRef(ctx, postingRef(r.p.in.OperationID, t.Hold), true)
	switch {
	case err != nil && isNotFound(err):
		return false, hold, nil
	case err != nil:
		return false, hold, r.refused(err, []int{i})
	case hold.ID == "" || hold.Type == "authorized":
		return false, hold, nil
	case hold.Type == t.Type:
		o.Status, o.ID = "exists", hold.ID
		// The close's own legs (<ref>:f<i>, <ref>:t<i>), checked only against a date it names.
		keptDate(o, own, hold.legsOf(o.Ref))
		return true, hold, nil
	}
	o.Status, o.Error = "failed", fmt.Sprintf("hold %q is %s already, not %s", t.Hold, hold.Type, t.Type)
	return true, hold, nil
}

func transferDetail(t OntologyTransfer) string {
	kind := "exchange"
	switch {
	case t.Hold != "":
		kind = t.Type + " hold " + t.Hold
	case t.Type == "authorized":
		kind = "hold"
	}
	from, to := "", ""
	if len(t.From) > 0 {
		from = t.From[0].Actor
	}
	if len(t.To) > 0 {
		to = t.To[0].Actor
	}
	return fmt.Sprintf("%s %s -> %s", kind, from, to)
}

// transferParams is transfer/create's input: from legs on debit rows, to legs on credit rows, each
// with its own ref; closing a hold names it and each leg's step-1 leg by its ref.
func (r *ledgerRun) transferParams(ctx context.Context, t OntologyTransfer, ref string) (map[string]any, error) {
	params := map[string]any{"accId": r.c.workspace(), "ref": ref}
	if t.Type != "" {
		params["type"] = t.Type
	}
	if t.Comment != "" {
		params["comment"] = t.Comment
	}
	from, to, hold := t.From, t.To, ""
	if t.Hold != "" {
		hold = postingRef(r.p.in.OperationID, t.Hold)
		step1, err := r.c.transferByRef(ctx, hold, false)
		if err != nil {
			return nil, fmt.Errorf("hold %q (ref %s) is not posted: %w", t.Hold, hold, err)
		}
		if step1.ID == "" {
			return nil, fmt.Errorf("hold %q (ref %s) is not posted", t.Hold, hold)
		}
		params["transferId"] = step1.ID
		from, to = r.p.legsOf(t)
	}
	legs := func(side string, list []OntologyLeg, debit bool) ([]map[string]any, error) {
		out := make([]map[string]any, len(list))
		for i, l := range list {
			row, err := r.row(ctx, l, debit)
			if err != nil {
				return nil, err
			}
			leg := map[string]any{"accountId": row, "ref": ref + ":" + side + strconv.Itoa(i)}
			if t.Type != "authorized" || side == "f" {
				leg["amount"] = l.Amount // a hold's to legs take none: step 1 holds, step 2 credits
			}
			if hold != "" {
				leg["parentRef"] = hold + ":" + side + strconv.Itoa(i)
			}
			if t.OriginalDate != 0 {
				leg["originalDate"] = t.OriginalDate // sim-api dates a transfer by its legs
			}
			out[i] = leg
		}
		return out, nil
	}
	var err error
	if params["from"], err = legs("f", from, true); err != nil {
		return nil, err
	}
	if params["to"], err = legs("t", to, false); err != nil {
		return nil, err
	}
	return params, nil
}
