package publicapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// PairRef names an account pair by its account name and currency ("Default", "USD") or by their ids.
type PairRef struct {
	AccountName  string `json:"accountName,omitempty"`
	CurrencyName string `json:"currencyName,omitempty"`
	NameID       string `json:"nameId,omitempty"`
	CurrencyID   int64  `json:"currencyId,omitempty"`
	// TakeOwnership registers an existing pair nobody was given access to (see AccountPairInput).
	TakeOwnership bool `json:"takeOwnership,omitempty"`
}

// AccountOpenInput opens an account pair on an actor as ui-kit's create-account block does.
type AccountOpenInput struct {
	ActorID string `json:"actorId"`
	PairRef
	AccountType string   `json:"accountType,omitempty"` // fact (default), plan, min, max, avg
	Plan        bool     `json:"plan,omitempty"`        // also open the plan twin of a fact pair
	CounterType string   `json:"counterType,omitempty"`
	MinLimit    *float64 `json:"minLimit,omitempty"`
	MaxLimit    *float64 `json:"maxLimit,omitempty"`
	// Tags are the titles of the tags (folders of accounts) to file the pair under, as
	// account/tags/create does: an existing tag of the same camel-cased name is reused.
	Tags []string `json:"tags,omitempty"`
}

// maxOpenTags bounds the tags one account_create files the pair under.
const maxOpenTags = 10

// AccountTag is a tag (a folder of accounts) the opened pair is filed under.
type AccountTag struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// OpenedAccount is one opened pair: its credit and debit row ids, the accountId of transactions.
type OpenedAccount struct {
	AccountType string `json:"accountType"`
	Credit      string `json:"credit"`
	Debit       string `json:"debit"`
	Existed     bool   `json:"existed,omitempty"`
}

type AccountsOpened struct {
	ActorID    string          `json:"actorId"`
	NameID     string          `json:"nameId"`
	CurrencyID int64           `json:"currencyId"`
	Registered bool            `json:"registered,omitempty"`
	Accounts   []OpenedAccount `json:"accounts"`
	// PostingSide is how other actors post one-sided transactions of this pair (fact/plan only).
	PostingSide *PostingSide `json:"postingSide,omitempty"`
	// Tags are the tags the pair was filed under by this call (in the order asked).
	Tags []AccountTag `json:"tags,omitempty"`
}

type accountRows struct {
	Existed bool `json:"existed"`
	List    []struct {
		ID         string `json:"id"`
		IncomeType string `json:"incomeType"`
	} `json:"list"`
}

// resolvePair turns a pair given by names into ids, creating a missing name or currency and
// registering the pair (CreateAccountPair); ids are taken as they are.
func (c *Client) resolvePair(ctx context.Context, p PairRef) (AccountPair, error) {
	byName, byID := p.AccountName != "" || p.CurrencyName != "", p.NameID != "" || p.CurrencyID != 0
	switch {
	case byName == byID:
		return AccountPair{}, errors.New("name the pair by accountName and currencyName, or by nameId and currencyId")
	case byID && (p.NameID == "" || p.CurrencyID < 1):
		return AccountPair{}, errors.New("nameId and a positive currencyId required")
	case byID:
		return AccountPair{NameID: p.NameID, CurrencyID: p.CurrencyID}, nil
	}
	return c.CreateAccountPair(ctx, AccountPairInput{AccountName: p.AccountName, CurrencyName: p.CurrencyName, TakeOwnership: p.TakeOwnership})
}

// OpenAccount is ui-kit's create-account save: one atomic batch that registers the pair
// (account/create, idempotent), opens it on the actor and, with plan, its planned twin. A pair the
// actor already has is answered as it is (existed). With tags the same batch files the pair under
// each tag (account/tags/create): the account is opened only if every tag is filed too.
func (c *Client) OpenAccount(ctx context.Context, in AccountOpenInput) (AccountsOpened, error) {
	if e := consoleOnly(c); e != nil {
		return AccountsOpened{}, e
	}
	if !validID(in.ActorID) {
		return AccountsOpened{}, errors.New("actorId required")
	}
	kind := in.AccountType
	if kind == "" {
		kind = "fact"
	}
	if in.Plan && kind != "fact" {
		return AccountsOpened{}, errors.New("plan opens the planned twin of a fact account: leave accountType fact")
	}
	tags, err := openTags(in.Tags)
	if err != nil {
		return AccountsOpened{}, err
	}
	pair, err := c.resolvePair(ctx, in.PairRef)
	if err != nil {
		return AccountsOpened{}, err
	}
	ws := c.workspace()
	base := map[string]any{"accId": ws, "nameId": pair.NameID, "currencyId": pair.CurrencyID}
	open := func(accountType string, limits bool) map[string]any {
		p := map[string]any{"accId": ws, "actorId": in.ActorID, "nameId": pair.NameID, "currencyId": pair.CurrencyID, "accountType": accountType, "ignoreIfExist": true}
		if accountType == "fact" || accountType == "plan" {
			p["search"] = true // sim-api reads an omitted search as false; ui-kit and legacy default to true
		}
		if in.CounterType != "" {
			p["counterType"] = in.CounterType
		}
		if limits && in.MinLimit != nil {
			p["minLimit"] = *in.MinLimit
		}
		if limits && in.MaxLimit != nil {
			p["maxLimit"] = *in.MaxLimit
		}
		return p
	}
	items := []atomicItem{{Method: "account/create", Params: base}, {Method: "account_actor/create", Params: open(kind, true)}}
	if in.Plan {
		items = append(items, atomicItem{Method: "account_actor/create", Params: open("plan", false)}) // legacy's twin has no limits
	}
	accountItems := len(items)
	for _, title := range tags {
		items = append(items, atomicItem{Method: "account/tags/create", Params: map[string]any{"accId": ws, "nameId": pair.NameID, "currencyId": pair.CurrencyID, "title": title}})
	}
	results, err := c.atomicItems(ctx, items)
	if item := (*atomicItemError)(nil); errors.As(err, &item) && item.Index >= accountItems && item.Index < len(items) {
		return AccountsOpened{}, fmt.Errorf("tag %q refused, so the account was not opened either (one atomic batch): %w; open it without tags, then file it with account_tag_add", tags[item.Index-accountItems], item.Cause)
	}
	if err != nil {
		return AccountsOpened{}, err
	}
	out := AccountsOpened{ActorID: in.ActorID, NameID: pair.NameID, CurrencyID: pair.CurrencyID, Registered: pair.Registered}
	for i, r := range results[1:accountItems] {
		accountType := kind
		if i == 1 {
			accountType = "plan"
		}
		opened, err := openedRows(r, accountType)
		if err != nil {
			return AccountsOpened{}, err
		}
		out.Accounts = append(out.Accounts, opened)
	}
	for _, r := range results[accountItems:] {
		var tag AccountTag
		if json.Unmarshal(r, &tag) != nil || tag.ID == "" {
			return AccountsOpened{}, errors.New("account/tags/create committed but returned no tag; read account_tags_list before retrying")
		}
		out.Tags = append(out.Tags, tag)
	}
	if kind == "fact" || kind == "plan" {
		out.PostingSide, _ = c.PostingSideOf(ctx, pair, kind, in.ActorID) // a hint: a failed read leaves it out
	}
	return out, nil
}

// openTags checks the tag titles of account_create: trimmed, at most maxOpenTags, each naming a tag
// (tagRef not empty), a title repeated by its canonical name sent once.
func openTags(titles []string) ([]string, error) {
	if len(titles) > maxOpenTags {
		return nil, fmt.Errorf("at most %d tags", maxOpenTags)
	}
	out, seen := make([]string, 0, len(titles)), map[string]bool{}
	for _, t := range titles {
		t = strings.TrimSpace(t)
		ref := tagRef(t)
		if ref == "" || utf8.RuneCountInString(t) > 255 {
			return nil, fmt.Errorf("tag %q: a title of 1..255 characters with a letter or digit required", t)
		}
		if !seen[ref] {
			seen[ref] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// tagRef is the canonical name sim-api files a tag under (util.ToCamelCase): lower-cased, spaces and
// underscores dropped, the letter after one upper-cased. "my tag" and "My_Tag" are one tag.
func tagRef(title string) string {
	var b strings.Builder
	upper, first := false, true
	for _, r := range title {
		switch {
		case r == '_' || unicode.IsSpace(r):
			upper = true
		case first: // as ToCamelCase: the first letter is lower, a pending capital waits for the next
			b.WriteRune(unicode.ToLower(r))
			first = false
		case upper:
			b.WriteRune(unicode.ToUpper(r))
			upper = false
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func openedRows(raw json.RawMessage, accountType string) (OpenedAccount, error) {
	var rows accountRows
	if json.Unmarshal(raw, &rows) != nil {
		return OpenedAccount{}, errors.New("account_actor/create committed but returned no rows; read accounts_list before retrying")
	}
	out := OpenedAccount{AccountType: accountType, Existed: rows.Existed}
	for _, row := range rows.List {
		switch row.IncomeType {
		case "credit":
			out.Credit = row.ID
		case "debit":
			out.Debit = row.ID
		}
	}
	if out.Credit == "" || out.Debit == "" {
		return OpenedAccount{}, errors.New("account_actor/create committed without a credit and a debit row; read accounts_list before retrying")
	}
	return out, nil
}

// FormAccountInput binds an account pair to an account template (legacy createFormAccount): every
// actor of the template has it, the ones created later and, unless skipExisting, the existing ones.
type FormAccountInput struct {
	FormID int64 `json:"formId"`
	PairRef
	AccountType  string `json:"accountType,omitempty"` // fact (default) or plan
	MinLimit     *int64 `json:"minLimit,omitempty"`
	MaxLimit     *int64 `json:"maxLimit,omitempty"`
	SkipExisting bool   `json:"skipExisting,omitempty"`
	Offset       int64  `json:"offset,omitempty"` // where to resume opening it on existing actors
}

type FormAccountBound struct {
	FormID     int64  `json:"formId"`
	BindingID  int64  `json:"bindingId"`
	NameID     string `json:"nameId"`
	CurrencyID int64  `json:"currencyId"`
	WasBound   bool   `json:"wasBound,omitempty"`
	// Opened counts existing actors that got the pair now, HadIt those that had it already.
	Opened int `json:"opened"`
	HadIt  int `json:"hadIt"`
	// Failed lists the first maxFailedListed actors that did not get it; FailedCount counts them all.
	Failed      []ActorFailure `json:"failed,omitempty"`
	FailedCount int            `json:"failedCount,omitempty"`
	NextOffset  int64          `json:"nextOffset,omitempty"`
}

type ActorFailure struct {
	ActorID string `json:"actorId"`
	Error   string `json:"error"`
}

// One form_account_create call opens the pair on up to existingPages pages of 100 existing actors;
// nextOffset resumes. The actors go out in batches of existingChunk, existingInFlight at once.
//
// sim-api runs the writes of one batch one after another, ~33 ms each, so the 100-actor batches
// this used to send one by one took 3.3 s apiece, and a template of ~30k actors took 61 calls of 500:
// one AI Console turn spent 1090 s of its 1181 s in them (prod 2026-12-09, task 12327602), each
// repeat also a model call on a growing context. Batches in flight together spread over the pods,
// and a call covers four times as many actors.
const (
	existingPages    = 20
	existingChunk    = 25
	existingInFlight = 4
	// maxFailedListed bounds the failures one call lists: up to 2000 identical "no modify" entries
	// would land in the model's context, and context compression was the main cost of slow turns.
	maxFailedListed = 20
)

// BindFormAccount binds the pair to the template unless it already is (account_form/create binds
// only actors created from now on) and opens it on the template's existing actors you see.
func (c *Client) BindFormAccount(ctx context.Context, in FormAccountInput) (FormAccountBound, error) {
	if e := consoleOnly(c); e != nil {
		return FormAccountBound{}, e
	}
	kind := in.AccountType
	if kind == "" {
		kind = "fact"
	}
	if in.FormID < 1 || (kind != "fact" && kind != "plan") || in.Offset < 0 {
		return FormAccountBound{}, errors.New("a positive formId and accountType fact or plan required")
	}
	pair, err := c.resolvePair(ctx, in.PairRef)
	if err != nil {
		return FormAccountBound{}, err
	}
	ws := c.workspace()
	out := FormAccountBound{FormID: in.FormID, NameID: pair.NameID, CurrencyID: pair.CurrencyID}
	bound, err := call[map[string]any, struct {
		List []named `json:"list"`
	}](ctx, c, "account_form/list", map[string]any{"accId": ws, "formId": in.FormID, "nameId": pair.NameID, "currencyId": pair.CurrencyID, "accountType": kind, "limit": 1})
	if err != nil {
		return FormAccountBound{}, fmt.Errorf("account_form/list: %w", err)
	}
	if len(bound.List) > 0 {
		out.WasBound, out.BindingID = true, intID(bound.List[0].ID)
	} else {
		binding := map[string]any{"accId": ws, "formId": in.FormID, "nameId": pair.NameID, "currencyId": pair.CurrencyID, "accountType": kind, "search": true}
		if in.MinLimit != nil {
			binding["minLimit"] = *in.MinLimit
		}
		if in.MaxLimit != nil {
			binding["maxLimit"] = *in.MaxLimit
		}
		results, err := c.atomicItems(ctx, []atomicItem{{Method: "account/create", Params: map[string]any{"accId": ws, "nameId": pair.NameID, "currencyId": pair.CurrencyID}}, {Method: "account_form/create", Params: binding}})
		if err != nil {
			return FormAccountBound{}, err
		}
		var created named
		_ = json.Unmarshal(results[1], &created)
		out.BindingID = intID(created.ID)
	}
	if in.SkipExisting {
		return out, nil
	}
	return out, c.openOnExisting(ctx, in, pair, kind, &out)
}

// openOnExisting opens the pair on up to existingPages pages of the template's actors in
// non-atomic batches, so an actor you may not modify fails alone. On a failure it names the offset
// to repeat from: every actor before it has been answered, and a repeat answers the ones after it
// that did open as hadIt (ignoreIfExist).
func (c *Client) openOnExisting(ctx context.Context, in FormAccountInput, pair AccountPair, kind string, out *FormAccountBound) error {
	ids, full, listErr := c.templateActorIDs(ctx, in.FormID, in.Offset)
	if len(ids) == 0 {
		return listErr
	}
	params := make([]map[string]json.RawMessage, len(ids))
	for i, id := range ids {
		p := map[string]any{"actorId": id, "nameId": pair.NameID, "currencyId": pair.CurrencyID, "accountType": kind, "search": true, "ignoreIfExist": true}
		if in.MinLimit != nil { // the binding's limits, as an actor created from the template gets them
			p["minLimit"] = *in.MinLimit
		}
		if in.MaxLimit != nil {
			p["maxLimit"] = *in.MaxLimit
		}
		params[i] = rawParams(p)
	}
	results, failedAt, err := c.passEachChunked(ctx, "account_actor/create", params)
	if err != nil {
		return fmt.Errorf("account_actor/create (the binding is saved; repeat with offset %d): %w", in.Offset+int64(failedAt), err)
	}
	for i, r := range results {
		var rows accountRows
		switch {
		case r.Error != "":
			out.FailedCount++
			if len(out.Failed) < maxFailedListed {
				out.Failed = append(out.Failed, ActorFailure{ActorID: ids[i], Error: r.Error})
			}
		case json.Unmarshal(r.Result, &rows) == nil && rows.Existed:
			out.HadIt++
		default:
			out.Opened++
		}
	}
	if listErr != nil {
		return listErr
	}
	if full {
		out.NextOffset = in.Offset + int64(len(ids))
	}
	return nil
}

// templateActorIDs reads up to existingPages pages of the template's actors from offset. full: every
// page was full, so more may follow. A page that fails ends the read; the ids before it are returned
// with an error that names where to repeat from.
func (c *Client) templateActorIDs(ctx context.Context, formID, offset int64) (ids []string, full bool, err error) {
	for range existingPages {
		at := offset + int64(len(ids))
		actors, err := call[map[string]any, struct {
			List []struct {
				ID string `json:"id"`
			} `json:"list"`
		}](ctx, c, "actor/filter/list", map[string]any{"accId": c.workspace(), "formId": formID, "fields": []string{"id"}, "orderBy": "createdAt", "orderValue": "ASC", "limit": 100, "offset": at})
		if err != nil {
			return ids, false, fmt.Errorf("actor/filter/list (the binding is saved; repeat with offset %d to open it on existing actors): %w", at, err)
		}
		for _, a := range actors.List {
			ids = append(ids, a.ID)
		}
		if len(actors.List) < 100 {
			return ids, false, nil
		}
	}
	return ids, true, nil
}

// passEachChunked is PassEach over any number of items: batches of existingChunk, existingInFlight
// at once, answered in order. A batch that fails as a whole stops the batches not yet sent; failedAt
// is the index of the first item of the earliest such batch.
func (c *Client) passEachChunked(ctx context.Context, method string, items []map[string]json.RawMessage) (out []BatchResult, failedAt int, err error) {
	out = make([]BatchResult, len(items))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		first = -1
		ferr  error
	)
	sem := make(chan struct{}, existingInFlight)
	unsent := len(items) // the first item never sent, when the loop stops early
	for start := 0; start < len(items); start += existingChunk {
		if ctx.Err() != nil {
			unsent = start
			break
		}
		end := min(start+existingChunk, len(items))
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			res, err := c.PassEach(ctx, method, items[start:end])
			if err != nil {
				mu.Lock()
				if first < 0 || start < first {
					// a batch cut short by another's failure keeps the earlier offset but not
					// its "context canceled": the cause is the other batch's error
					if ferr == nil || !errors.Is(err, context.Canceled) {
						ferr = err
					}
					first = start
				}
				mu.Unlock()
				cancel()
				return
			}
			for k, r := range res {
				r.Index = start + k
				out[start+k] = r
			}
		})
	}
	wg.Wait()
	if first >= 0 {
		return nil, first, ferr
	}
	if err := ctx.Err(); err != nil { // the caller gave up: every batch before unsent was answered
		return nil, unsent, err
	}
	return out, 0, nil
}

func rawParams(m map[string]any) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(m))
	for k, v := range m {
		out[k], _ = json.Marshal(v)
	}
	return out
}

// intID reads a numeric id decoded into any.
func intID(v any) int64 {
	if f, ok := v.(float64); ok {
		return int64(f)
	}
	return 0
}
