package publicapi

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const (
	pairShared = `{"list":[{"userId":1,"privs":{"view":true}}]}`
	factRows   = `{"id":"1","result":{"list":[{"id":"c1","incomeType":"credit"},{"id":"d1","incomeType":"debit"}]}}`
)

func batchOf(items ...string) string {
	return `{"isAtomic":true,"list":[` + strings.Join(items, ",") + `]}`
}

func TestOpenAccountByNameAsUIKit(t *testing.T) {
	c, calls := rpcBackend(t, func(method string) string {
		switch method {
		case "account_name/list":
			return `{"list":[{"id":"n-default","name":"Default"}]}`
		case "account_currency/list":
			return `{"list":[{"id":3,"name":"USD"}]}`
		case "access_rule/account/list":
			return pairShared
		case "batch":
			return batchOf(`{"id":"0","result":{}}`, factRows, `{"id":"2","result":{"existed":true,"list":[{"id":"c2","incomeType":"credit"},{"id":"d2","incomeType":"debit"}]}}`)
		case "transaction/filter":
			// x and y post on credit, z on debit; a transfer leg and the actor's own posting do not count.
			return `{"list":[{"actorId":"x","incomeType":"credit"},{"actorId":"x","incomeType":"credit"},{"actorId":"y","incomeType":"credit"},` +
				`{"actorId":"z","incomeType":"debit"},{"actorId":"w","incomeType":"debit","transferId":"t1"},{"actorId":"a1","incomeType":"debit"}]}`
		}
		return `{}`
	})
	min := 0.0
	out, err := c.OpenAccount(context.Background(), AccountOpenInput{ActorID: "a1", PairRef: PairRef{AccountName: "Default", CurrencyName: "USD"}, Plan: true, MinLimit: &min})
	if err != nil {
		t.Fatal(err)
	}
	if out.NameID != "n-default" || out.CurrencyID != 3 || len(out.Accounts) != 2 || out.Accounts[0] != (OpenedAccount{AccountType: "fact", Credit: "c1", Debit: "d1"}) || out.Accounts[1] != (OpenedAccount{AccountType: "plan", Credit: "c2", Debit: "d2", Existed: true}) {
		t.Fatalf("%+v", out)
	}
	if s := out.PostingSide; s == nil || s.Side != "credit" || s.Actors != 2 || s.Other != 1 {
		t.Fatalf("posting side %+v", s)
	}
	last, _ := json.Marshal((*calls)[len(*calls)-2].Params) // the batch; the convention read follows it
	for _, want := range []string{
		`"isAtomic":true`,
		`"method":"account/create","params":{"accId":"ws","currencyId":3,"nameId":"n-default"}`,
		`"method":"account_actor/create","params":{"accId":"ws","accountType":"fact","actorId":"a1","currencyId":3,"ignoreIfExist":true,"minLimit":0,"nameId":"n-default","search":true}`,
		`"method":"account_actor/create","params":{"accId":"ws","accountType":"plan","actorId":"a1","currencyId":3,"ignoreIfExist":true,"nameId":"n-default","search":true}`,
	} {
		if !strings.Contains(string(last), want) {
			t.Errorf("batch lacks %s: %s", want, last)
		}
	}
	for _, bad := range []AccountOpenInput{
		{ActorID: "a1"},
		{ActorID: "a1", PairRef: PairRef{AccountName: "Default", NameID: "n"}},
		{ActorID: "a1", PairRef: PairRef{NameID: "n"}},
		{ActorID: "a1", PairRef: PairRef{NameID: "n", CurrencyID: 3}, AccountType: "plan", Plan: true},
	} {
		if _, err := c.OpenAccount(context.Background(), bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

func TestOpenStatisticalAccountSendsNoSearch(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string { return batchOf(`{"id":"0","result":{}}`, factRows) })
	if _, err := c.OpenAccount(context.Background(), AccountOpenInput{ActorID: "a1", PairRef: PairRef{NameID: "n", CurrencyID: 3}, AccountType: "max"}); err != nil {
		t.Fatal(err)
	}
	if last, _ := json.Marshal((*calls)[0].Params); len(*calls) != 1 || strings.Contains(string(last), "search") || !strings.Contains(string(last), `"accountType":"max"`) {
		t.Fatal(string(last))
	}
}

func TestOpenAccountFilesItUnderTags(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string {
		return batchOf(`{"id":"0","result":{}}`, factRows, `{"id":"2","result":{"id":"t1","title":"Expected payments","ref":"expectedPayments"}}`,
			`{"id":"3","result":{"id":"t2","title":"Ops","ref":"ops"}}`)
	})
	in := AccountOpenInput{ActorID: "a1", PairRef: PairRef{NameID: "n", CurrencyID: 3}, AccountType: "max",
		Tags: []string{" Expected payments ", "expected_payments", "Ops", "ops"}}
	out, err := c.OpenAccount(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Accounts) != 1 || out.Accounts[0].Credit != "c1" || len(out.Tags) != 2 || out.Tags[0] != (AccountTag{ID: "t1", Title: "Expected payments"}) || out.Tags[1].ID != "t2" {
		t.Fatalf("%+v", out)
	}
	batch, _ := json.Marshal((*calls)[0].Params)
	for _, want := range []string{
		`"isAtomic":true`,
		`"method":"account/tags/create","params":{"accId":"ws","currencyId":3,"nameId":"n","title":"Expected payments"}`,
		`"method":"account/tags/create","params":{"accId":"ws","currencyId":3,"nameId":"n","title":"Ops"}`,
	} {
		if !strings.Contains(string(batch), want) {
			t.Errorf("batch lacks %s: %s", want, batch)
		}
	}
	if n := strings.Count(string(batch), "account/tags/create"); n != 2 {
		t.Errorf("%d tag items: %s", n, batch)
	}
	for _, bad := range [][]string{{" "}, {"_ _"}, {strings.Repeat("x", 256)}, {"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}} {
		if _, err := c.OpenAccount(context.Background(), AccountOpenInput{ActorID: "a1", PairRef: PairRef{NameID: "n", CurrencyID: 3}, Tags: bad}); err == nil {
			t.Errorf("tags %q accepted", bad)
		}
	}
	if len(*calls) != 1 {
		t.Errorf("a refused tag still called the backend: %d calls", len(*calls))
	}
}

func TestOpenAccountTagFailures(t *testing.T) {
	reply := ""
	c, _ := rpcBackend(t, func(string) string { return reply })
	in := AccountOpenInput{ActorID: "a1", PairRef: PairRef{NameID: "n", CurrencyID: 3}, AccountType: "max", Tags: []string{"Ops", "Archive"}}
	// The second tag is refused: the batch rolls back and the error names the tag.
	reply = `{"isAtomic":true,"rolledBack":true,"list":[{"id":"0","result":{}},` + factRows + `,{"id":"2","result":{"id":"t1","title":"Ops"}},{"id":"3","error":{"code":1,"message":"no view","data":{"reason":"accessDenied"}}}]}`
	if _, err := c.OpenAccount(context.Background(), in); err == nil || !strings.Contains(err.Error(), `tag "Archive" refused, so the account was not opened`) {
		t.Fatalf("refused tag: %v", err)
	}
	// An account item's failure keeps the plain batch error.
	reply = `{"isAtomic":true,"rolledBack":true,"list":[{"id":"0","result":{}},{"id":"1","error":{"code":1,"message":"no modify","data":{"reason":"accessDenied"}}},{"id":"2","result":{"id":"t1"}},{"id":"3","result":{"id":"t2"}}]}`
	if _, err := c.OpenAccount(context.Background(), in); err == nil || strings.Contains(err.Error(), "tag ") {
		t.Fatalf("account refusal: %v", err)
	}
	// A committed tag item without an id is reported, not taken as filed.
	reply = batchOf(`{"id":"0","result":{}}`, factRows, `{"id":"2","result":{"id":"t1","title":"Ops"}}`, `{"id":"3","result":{}}`)
	if _, err := c.OpenAccount(context.Background(), in); err == nil || !strings.Contains(err.Error(), "returned no tag") {
		t.Fatalf("tag without id: %v", err)
	}
}

func TestTagRefMatchesSimAPI(t *testing.T) {
	for in, want := range map[string]string{"Ops": "ops", "OPS": "ops", "my tag": "myTag", "My_Tag": "myTag", "MyTag": "mytag", "_ab": "aB", "a-b": "a-b", "Рахунки клієнтів": "рахункиКлієнтів"} {
		if got := tagRef(in); got != want {
			t.Errorf("tagRef(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBindFormAccountOpensItOnExistingActors(t *testing.T) {
	batches := 0
	c, calls := rpcBackend(t, func(method string) string {
		switch method {
		case "account_form/list":
			return `{"list":[]}`
		case "actor/filter/list":
			return `{"list":[{"id":"a1"},{"id":"a2"},{"id":"a3"}]}`
		case "batch":
			batches++
			if batches == 1 {
				return batchOf(`{"id":"0","result":{}}`, `{"id":"1","result":{"id":41}}`)
			}
			return `{"list":[{"id":"0","result":{"list":[]}},{"id":"1","result":{"existed":true,"list":[]}},{"id":"2","error":{"code":1,"message":"no modify","data":{"reason":"accessDenied"}}}]}`
		}
		return `{}`
	})
	low, high := int64(-5), int64(500)
	out, err := c.BindFormAccount(context.Background(), FormAccountInput{FormID: 7, PairRef: PairRef{NameID: "n", CurrencyID: 3}, MinLimit: &low, MaxLimit: &high})
	if err != nil {
		t.Fatal(err)
	}
	if out.BindingID != 41 || out.WasBound || out.Opened != 1 || out.HadIt != 1 || len(out.Failed) != 1 || out.Failed[0].ActorID != "a3" || out.NextOffset != 0 {
		t.Fatalf("%+v", out)
	}
	got := strings.Join(methods(*calls), "\n")
	for _, want := range []string{
		`"method":"account_form/create","params":{"accId":"ws","accountType":"fact","currencyId":3,"formId":7,"maxLimit":500,"minLimit":-5,"nameId":"n","search":true}`,
		`actor/filter/list {"accId":"ws","fields":["id"],"formId":7,"limit":100,"offset":0,"orderBy":"createdAt","orderValue":"ASC"}`,
		// Existing actors get the binding's limits, as one created from the template does.
		`"method":"account_actor/create","params":{"accId":"ws","accountType":"fact","actorId":"a3","currencyId":3,"ignoreIfExist":true,"maxLimit":500,"minLimit":-5,"nameId":"n","search":true}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in\n%s", want, got)
		}
	}
}

func TestBindFormAccountKeepsABinding(t *testing.T) {
	c, calls := rpcBackend(t, func(method string) string {
		if method == "account_form/list" {
			return `{"list":[{"id":41}]}`
		}
		return `{}`
	})
	out, err := c.BindFormAccount(context.Background(), FormAccountInput{FormID: 7, PairRef: PairRef{NameID: "n", CurrencyID: 3}, SkipExisting: true})
	if err != nil || !out.WasBound || out.BindingID != 41 || len(*calls) != 1 {
		t.Fatal(out, err, methods(*calls))
	}
}
