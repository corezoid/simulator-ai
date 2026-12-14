package publicapi

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func amountTrigger(lower, upper float64) TriggerConfig {
	return TriggerConfig{Title: "Low balance", ValueType: "amount", LowerValue: &lower, UpperValue: &upper}
}

// The checks are ui-kit's validateDraft, rule for rule, plus a passed end.
func TestTriggerConfigValidation(t *testing.T) {
	now := time.Unix(1_765_000_000, 0)
	one, two := 1.0, 2.0
	bad := map[string]TriggerConfig{
		"no title":                {ValueType: "amount", LowerValue: &one, UpperValue: &two},
		"unknown value type":      {Title: "x", ValueType: "balance"},
		"one bound only":          {Title: "x", ValueType: "amount", LowerValue: &one},
		"lower above upper":       amountTrigger(2, 1),
		"unknown side":            {Title: "x", ValueType: "count", IncomeTypes: []string{"both"}, LowerValue: &one, UpperValue: &two},
		"period without length":   {Title: "x", ValueType: "amount", LowerValue: &one, UpperValue: &two, PeriodName: "month"},
		"length without period":   {Title: "x", ValueType: "amount", LowerValue: &one, UpperValue: &two, PeriodValue: 3},
		"unknown period":          {Title: "x", ValueType: "amount", LowerValue: &one, UpperValue: &two, PeriodName: "week", PeriodValue: 1},
		"data without operator":   {Title: "x", ValueType: "data", ComparisonValue: "done"},
		"data without value":      {Title: "x", ValueType: "data", Operator: "="},
		"data with thresholds":    {Title: "x", ValueType: "data", Operator: "=", ComparisonValue: "done", LowerValue: &one},
		"amount with a condition": {Title: "x", ValueType: "amount", LowerValue: &one, UpperValue: &two, Operator: "="},
		"end passed":              {Title: "x", ValueType: "data", Operator: "=", ComparisonValue: "done", EndDate: now.Unix() - 1},
	}
	for name, cfg := range bad {
		cfg.normalize()
		if err := cfg.validate(now); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	good := amountTrigger(100, 100)
	good.normalize()
	if err := good.validate(now); err != nil || strings.Join(good.IncomeTypes, ",") != "total" {
		t.Fatalf("equal bounds and the default side: %v %v", err, good.IncomeTypes)
	}
	// validate changes nothing: a side named twice stays twice until normalize, and no side is refused
	twice := amountTrigger(1, 2)
	twice.IncomeTypes = []string{"debit", "debit"}
	if err := twice.validate(now); err != nil || strings.Join(twice.IncomeTypes, ",") != "debit,debit" {
		t.Fatalf("validate changed the sides: %v %v", err, twice.IncomeTypes)
	}
	noSide := amountTrigger(1, 2)
	if err := noSide.validate(now); err == nil || !strings.Contains(err.Error(), "needs incomeTypes") {
		t.Fatalf("an account trigger without a side: %v", err)
	}
}

// The data is written in the shape pong-front-end writes, every key every time.
func TestTriggerConfigData(t *testing.T) {
	lower, upper := 1e-7, 1e12
	cfg := TriggerConfig{Title: "x", ValueType: "amount", IncomeTypes: []string{"credit", "debit"}, LowerValue: &lower, UpperValue: &upper,
		PeriodName: "month", PeriodValue: 3, CustomParams: map[string]string{" b ": "2", "a": "1", "empty": " "}, EndDate: 1_900_000_000}
	if err := cfg.validate(time.Unix(1_765_000_000, 0)); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(cfg.data())
	want := `{"accountIncomeType":[{"title":"Credit","value":"credit"},{"title":"Debit","value":"debit"}],"comparisonValue":"",` +
		`"customParams":"{\"a\":\"1\",\"b\":\"2\"}","endDate":{"endDate":1900000000,"startDate":1900000000},"lowerValue":"0.0000001",` +
		`"operator":[],"periodName":[{"title":"month","value":"month"}],"periodValue":"3","upperValue":"1000000000000",` +
		`"valueType":[{"title":"amount","value":"amount"}]}`
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	data := TriggerConfig{Title: "x", ValueType: "data", Operator: "!=", ComparisonValue: "done"}
	got, _ = json.Marshal(data.data())
	want = `{"accountIncomeType":[],"comparisonValue":"done","customParams":"","endDate":{},"lowerValue":"","operator":[{"title":"!=","value":"!="}],` +
		`"periodName":[],"periodValue":"","upperValue":"","valueType":[{"title":"data","value":"data"}]}`
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

// sequence answers each call of a method with the next of its answers, the last one again after.
func sequence(answers map[string][]string) func(string) string {
	return func(method string) string {
		list := answers[method]
		if len(list) == 0 {
			return `{}`
		}
		answer := list[0]
		if len(list) > 1 {
			answers[method] = list[1:]
		}
		return answer
	}
}

func TestCreateTriggerBindsAndSharesInOneBatch(t *testing.T) {
	c, calls := rpcBackend(t, sequence(map[string][]string{
		"account_actor/triggers/list": {`{"list":[{"id":"t1"}]}`, `{"list":[{"id":"t1"},{"id":"new"}]}`},
		"form/system/get":             {`{"id":42,"title":"AccountTriggers"}`},
		"batch":                       {batchOf(`{"id":"0","result":{"id":"new","title":"Low balance"}}`, `{"id":"1","result":{}}`, `{"id":"2","result":{}}`)},
	}))
	in := TriggerCreateInput{TriggerConfig: amountTrigger(100, 1e9), APIUserID: 77,
		Target: &TriggerTarget{Kind: "account", ActorID: "a1", NameID: "n1", CurrencyID: 3}}
	out, err := c.CreateTrigger(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "new" || out.SharedWith != 77 || out.Binding == nil || strings.Join(out.Binding.Triggers, ",") != "t1,new" || len(out.Binding.Lost) != 0 {
		t.Fatalf("%+v %+v", out, out.Binding)
	}
	var batch string
	for _, call := range *calls {
		if call.Method == "batch" {
			raw, _ := json.Marshal(call.Params)
			batch = string(raw)
		}
	}
	for _, want := range []string{
		`"method":"actor/create","params":{"accId":"ws","data":{`,
		`"formId":42`,
		`"method":"account_actor/triggers/update","params":{"accId":"ws","actorId":"a1","currencyId":3,"nameId":"n1","triggers":["t1","$0.id"]},"useRefs":true`,
		`"method":"access_rule/actor/share","params":{"accId":"ws","actions":[{"action":"create","privs":{"view":true},"userId":77}],"actorId":"$0.id"},"useRefs":true`,
	} {
		if !strings.Contains(batch, want) {
			t.Errorf("batch lacks %s:\n%s", want, batch)
		}
	}
}

func TestCreateTriggerRefusesBeforeWriting(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string { return `{}` })
	for name, in := range map[string]TriggerCreateInput{
		"data on a pair":    {TriggerConfig: TriggerConfig{Title: "x", ValueType: "data", Operator: "=", ComparisonValue: "y"}, Target: &TriggerTarget{Kind: "pair", NameID: "n", CurrencyID: 1}},
		"amount on a field": {TriggerConfig: amountTrigger(1, 2), Target: &TriggerTarget{Kind: "field", ActorID: "a", DataField: "f"}},
		"pair with actor":   {TriggerConfig: amountTrigger(1, 2), Target: &TriggerTarget{Kind: "pair", NameID: "n", CurrencyID: 1, ActorID: "a"}},
		"account no actor":  {TriggerConfig: amountTrigger(1, 2), Target: &TriggerTarget{Kind: "account", NameID: "n", CurrencyID: 1}},
		"bad config":        {TriggerConfig: amountTrigger(2, 1)},
	} {
		if _, err := c.CreateTrigger(context.Background(), in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("a refused trigger called the backend: %+v", *calls)
	}
}

func TestBindTriggerKeepsTheOthers(t *testing.T) {
	c, calls := rpcBackend(t, sequence(map[string][]string{
		"account/triggers/list": {`{"list":[{"id":"t1"},{"id":"t2"}]}`, `{"list":[{"id":"t1"},{"id":"t3"}]}`},
	}))
	pair := TriggerTarget{Kind: "pair", NameID: "n1", CurrencyID: 3}
	out, err := c.BindTrigger(context.Background(), TriggerBindInput{TriggerID: "t3", Target: pair})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Changed || strings.Join(out.Lost, ",") != "t2" {
		t.Fatalf("someone else's unbind of t2 must be reported: %+v", out)
	}
	raw, _ := json.Marshal((*calls)[1].Params)
	if (*calls)[1].Method != "account/triggers/update" || !strings.Contains(string(raw), `"triggers":["t1","t2","t3"]`) {
		t.Fatalf("update %s %s", (*calls)[1].Method, raw)
	}
}

func TestBindTriggerAlreadyBoundWritesNothing(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string { return `{"list":[{"id":"t1"}]}` })
	out, err := c.BindTrigger(context.Background(), TriggerBindInput{TriggerID: "t1", Target: TriggerTarget{Kind: "field", ActorID: "a", DataField: "status"}})
	if err != nil || out.Changed || len(*calls) != 1 || (*calls)[0].Method != "actor/field/triggers/list" {
		t.Fatalf("%+v %v %+v", out, err, *calls)
	}
}

func TestUnbindTriggerKeepsTheOthers(t *testing.T) {
	c, calls := rpcBackend(t, sequence(map[string][]string{
		"account_actor/triggers/list": {`{"list":[{"id":"t1"},{"id":"t2"}]}`, `{"list":[{"id":"t2"}]}`},
	}))
	out, err := c.UnbindTrigger(context.Background(), TriggerBindInput{TriggerID: "t1", Target: TriggerTarget{Kind: "account", ActorID: "a", NameID: "n", CurrencyID: 1}})
	if err != nil || !out.Changed || len(out.Lost) != 0 || strings.Join(out.Triggers, ",") != "t2" {
		t.Fatalf("%+v %v", out, err)
	}
	raw, _ := json.Marshal((*calls)[1].Params)
	if !strings.Contains(string(raw), `"triggers":["t2"]`) {
		t.Fatalf("update %s", raw)
	}
}

func TestUpdateTriggerWritesTheWholeConfiguration(t *testing.T) {
	c, calls := rpcBackend(t, sequence(map[string][]string{
		"actor/get":       {`{"id":"t1","formId":42,"data":{"valueType":[{"title":"amount","value":"amount"}]}}`},
		"form/system/get": {`{"id":42,"title":"AccountTriggers"}`},
		"actor/update":    {`{"id":"t1","title":"Low balance"}`},
	}))
	out, err := c.UpdateTrigger(context.Background(), TriggerUpdateInput{TriggerID: "t1", TriggerConfig: amountTrigger(5, 10)})
	if err != nil || out.ID != "t1" {
		t.Fatalf("%+v %v", out, err)
	}
	last := (*calls)[len(*calls)-1]
	raw, _ := json.Marshal(last.Params)
	for _, want := range []string{`"actorId":"t1"`, `"lowerValue":"5"`, `"endDate":{}`, `"operator":[]`} {
		if last.Method != "actor/update" || !strings.Contains(string(raw), want) {
			t.Errorf("actor/update lacks %s: %s", want, raw)
		}
	}
	if _, err := c.UpdateTrigger(context.Background(), TriggerUpdateInput{TriggerConfig: amountTrigger(5, 10)}); err == nil {
		t.Fatal("no triggerId accepted")
	}
}

// A watched actor's id taken for the trigger's, or a bound trigger moved between an account and a
// field, is refused before anything is written.
func TestUpdateTriggerRefusesWhatIsNoTriggerOrChangesItsKind(t *testing.T) {
	data := TriggerConfig{Title: "x", ValueType: "data", Operator: "=", ComparisonValue: "done"}
	for name, actor := range map[string]string{
		"not a trigger":        `{"id":"a1","formId":7,"data":{"status":"new"}}`,
		"account to data":      `{"id":"t1","formId":42,"data":{"valueType":[{"title":"count","value":"count"}]}}`,
		"legacy string amount": `{"id":"t1","formId":42,"data":{"valueType":"amount"}}`,
	} {
		c, calls := rpcBackend(t, sequence(map[string][]string{"actor/get": {actor}, "form/system/get": {`{"id":42,"title":"AccountTriggers"}`}}))
		if _, err := c.UpdateTrigger(context.Background(), TriggerUpdateInput{TriggerID: "t1", TriggerConfig: data}); err == nil {
			t.Errorf("%s: accepted", name)
		}
		for _, call := range *calls {
			if call.Method == "actor/update" {
				t.Errorf("%s: written", name)
			}
		}
	}
	c, _ := rpcBackend(t, sequence(map[string][]string{
		"actor/get":       {`{"id":"t1","formId":42,"data":{"valueType":[{"title":"amount","value":"amount"}]}}`},
		"form/system/get": {`{"id":42,"title":"AccountTriggers"}`},
		"actor/update":    {`{"id":"t1","title":"x"}`},
	}))
	if _, err := c.UpdateTrigger(context.Background(), TriggerUpdateInput{TriggerID: "t1", TriggerConfig: amountTrigger(1, 2)}); err != nil {
		t.Fatalf("amount stays amount: %v", err)
	}
}

// A read-back failing after the batch committed names the trigger, so a retry does not make another.
func TestCreateTriggerReadBackFailureNamesTheTrigger(t *testing.T) {
	c, _ := rpcBackend(t, sequence(map[string][]string{
		"account/triggers/list": {`{"list":[]}`, `"error":{"code":1,"message":"timeout","data":{"reason":"notAvailable"}}`},
		"form/system/get":       {`{"id":42,"title":"AccountTriggers"}`},
		"batch":                 {batchOf(`{"id":"0","result":{"id":"new","title":"Low balance"}}`, `{"id":"1","result":{}}`)},
	}))
	_, err := c.CreateTrigger(context.Background(), TriggerCreateInput{TriggerConfig: amountTrigger(1, 2), Target: &TriggerTarget{Kind: "pair", NameID: "n", CurrencyID: 1}})
	if err == nil || !strings.Contains(err.Error(), "trigger new was created") || !strings.Contains(err.Error(), "do not create it again") {
		t.Fatalf("%v", err)
	}
}

// A binding write refused for access says that a trigger already bound there may be the cause; a
// refusal of the batch stores nothing and reads nothing back.
func TestBindingWriteRefusedForAccessIsExplained(t *testing.T) {
	refused := `"error":{"code":1,"message":"access denied: trigger","data":{"reason":"accessDenied"}}`
	c, _ := rpcBackend(t, sequence(map[string][]string{"account/triggers/list": {`{"list":[{"id":"private"}]}`}, "account/triggers/update": {refused}}))
	_, err := c.BindTrigger(context.Background(), TriggerBindInput{TriggerID: "t1", Target: TriggerTarget{Kind: "pair", NameID: "n", CurrencyID: 1}})
	if err == nil || !strings.Contains(err.Error(), "already bound to the target") {
		t.Fatalf("%v", err)
	}
	c, calls := rpcBackend(t, sequence(map[string][]string{
		"account/triggers/list": {`{"list":[{"id":"private"}]}`},
		"form/system/get":       {`{"id":42,"title":"AccountTriggers"}`},
		"batch": {`{"isAtomic":true,"rolledBack":true,"list":[{"id":"0","result":{"id":"new"}},` +
			`{"id":"1","error":{"code":1,"message":"access denied: trigger","data":{"reason":"accessDenied"}}}]}`},
	}))
	_, err = c.CreateTrigger(context.Background(), TriggerCreateInput{TriggerConfig: amountTrigger(1, 2), Target: &TriggerTarget{Kind: "pair", NameID: "n", CurrencyID: 1}})
	if err == nil || !strings.Contains(err.Error(), "already bound to the target") || !strings.Contains(err.Error(), "nothing was created") {
		t.Fatalf("%v", err)
	}
	if n := len(*calls); n != 3 {
		t.Fatalf("a refused batch is not read back: %d calls", n)
	}
}

// An end in ms is stored in seconds, for a data trigger too; one past what the platform stores, in
// ms or in seconds, is refused; two sides named alike are one.
func TestTriggerEndDateAndSides(t *testing.T) {
	now := time.Unix(1_765_000_000, 0)
	for _, tc := range []struct {
		valueType string
		end, want int64
		refusal   string
	}{
		{"amount", 1_767_225_600_000, 1_767_225_600, ""},
		{"data", 1_767_225_600_000, 1_767_225_600, ""},
		{"amount", 1_767_225_600, 1_767_225_600, ""},
		{"amount", 2_147_483_647_000, 2_147_483_647, ""},
		{"amount", 2_147_483_648_000, 2_147_483_648_000, "up to 2038-01-19"},
		{"amount", -1, -1, "up to 2038-01-19"},
		{"amount", 2_147_483_648, 2_147_483_648, "up to 2038-01-19"},
		{"amount", 999_999_999_999, 999_999_999_999, "up to 2038-01-19"},
	} {
		cfg := amountTrigger(1, 2)
		if tc.valueType == "data" {
			cfg = TriggerConfig{Title: "x", ValueType: "data", Operator: "=", ComparisonValue: "done"}
		}
		cfg.EndDate = tc.end
		cfg.normalize()
		err := cfg.validate(now)
		if cfg.EndDate != tc.want || (tc.refusal == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tc.refusal)) {
			t.Errorf("%s endDate %d: %d %v", tc.valueType, tc.end, cfg.EndDate, err)
		}
	}
	cfg := amountTrigger(1, 2)
	cfg.IncomeTypes = []string{"debit", "credit", "debit"}
	cfg.normalize()
	if err := cfg.validate(now); err != nil || strings.Join(cfg.IncomeTypes, ",") != "debit,credit" {
		t.Fatalf("%v %v", err, cfg.IncomeTypes)
	}
}
