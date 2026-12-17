package publicapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// TriggerConfig is a trigger's whole configuration — the data of an actor of the workspace's
// AccountTriggers system template. It is ui-kit's trigger dialog (block-triggers TriggerDraft):
// validated rule for rule as its validateDraft and written as its dataFromDraft, in the shape
// pong-front-end writes, so a trigger made here reads the same in either UI.
type TriggerConfig struct {
	Title string `json:"title"`
	// ValueType is what the trigger watches: amount (an account's balance), count (its number of
	// transactions) or data (an actor's field).
	ValueType string `json:"valueType"`
	// IncomeTypes are the account sides an amount or count trigger watches: total, debit, credit.
	IncomeTypes []string `json:"incomeTypes,omitempty"`
	// LowerValue and UpperValue bound the normal zone of an amount or count trigger.
	LowerValue *float64 `json:"lowerValue,omitempty"`
	UpperValue *float64 `json:"upperValue,omitempty"`
	// PeriodName and PeriodValue make an amount or count trigger watch the turnover of the last
	// PeriodValue days, months, quarters or years instead of the balance.
	PeriodName  string `json:"periodName,omitempty"`
	PeriodValue int64  `json:"periodValue,omitempty"`
	// Operator and ComparisonValue are a data trigger's condition: the field equals (=) or differs
	// from (!=) the value.
	Operator        string `json:"operator,omitempty"`
	ComparisonValue string `json:"comparisonValue,omitempty"`
	// CustomParams ride in every call's payload.
	CustomParams map[string]string `json:"customParams,omitempty"`
	// EndDate (unix seconds; normalize takes ms too) is when the trigger stops firing; 0 never.
	EndDate int64 `json:"endDate,omitempty"`
}

var (
	triggerIncomeTitles = map[string]string{"total": "Total", "debit": "Debit", "credit": "Credit"}
	triggerPeriods      = []string{"day", "month", "quarter", "year"}
	triggerOperators    = []string{"=", "!="}
)

// maxTriggerEnd is the last end date the platform stores: the end sweep's column
// (freeze_end_date) is a 32-bit integer of unix seconds.
const maxTriggerEnd = math.MaxInt32

// minMsTriggerEnd is the least end read as ms (2001-09-09): every end still ahead is past it, and a
// smaller value past maxTriggerEnd is seconds after 2038, refused as such rather than read as 1970.
const minMsTriggerEnd = 1_000_000_000_000

// triggerTargetKinds are the bindings a value type can take: sim-api refuses any other pairing.
var triggerTargetKinds = map[string][]string{"amount": {"pair", "account"}, "count": {"pair", "account"}, "data": {"field"}}

// triggerWatches is what a value type is evaluated on: an account (amount, count) or a field (data).
func triggerWatches(valueType string) string {
	if valueType == "data" {
		return "a field"
	}
	return "an account"
}

// normalize is what ui-kit's dialog sends for an account trigger (amount, count): no side means
// total (legacy's default), and a side named twice is written once, as the dialog's checkboxes.
// A data trigger keeps its sides as they came, so validate refuses any it was given. Every trigger's
// end given in ms (the unit of the call history and the ledger) is stored in seconds: a value from
// minMsTriggerEnd up to maxTriggerEnd in ms; anything else past maxTriggerEnd stays for validate to
// refuse.
func (t *TriggerConfig) normalize() {
	if t.EndDate >= minMsTriggerEnd && t.EndDate <= maxTriggerEnd*1000 {
		t.EndDate /= 1000
	}
	if t.ValueType != "amount" && t.ValueType != "count" {
		return
	}
	if len(t.IncomeTypes) == 0 {
		t.IncomeTypes = []string{"total"}
		return
	}
	sides := make([]string, 0, len(t.IncomeTypes))
	for _, side := range t.IncomeTypes {
		if !slices.Contains(sides, side) {
			sides = append(sides, side)
		}
	}
	t.IncomeTypes = sides
}

// validate is ui-kit's validateDraft: what would leave the trigger broken or never firing. An
// account trigger needs a side and both thresholds, lower not above upper, and a period given whole
// or not at all; a data trigger needs its condition. An end already passed is refused. It changes
// nothing: normalize first, as the dialog does.
func (t *TriggerConfig) validate(now time.Time) error {
	var problems []string
	fail := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	if strings.TrimSpace(t.Title) == "" || len([]rune(t.Title)) > 255 {
		fail("title is required (up to 255 characters)")
	}
	switch {
	case t.EndDate < 0 || t.EndDate > maxTriggerEnd:
		fail("endDate is a unix time in ms (or seconds) up to 2038-01-19: the platform stores no later end")
	case t.EndDate > 0 && t.EndDate <= now.Unix():
		fail("endDate must be a moment still ahead (unix ms or seconds); a trigger past its end never fires")
	}
	if len(t.CustomParams) > 50 {
		fail("customParams: at most 50 keys")
	}
	switch t.ValueType {
	case "data":
		if !slices.Contains(triggerOperators, t.Operator) {
			fail(`a data trigger needs operator "=" or "!="`)
		}
		if t.ComparisonValue == "" {
			fail("a data trigger needs comparisonValue")
		}
		if len(t.IncomeTypes) > 0 || t.LowerValue != nil || t.UpperValue != nil || t.PeriodName != "" || t.PeriodValue != 0 {
			fail("incomeTypes, thresholds and a period belong to amount and count triggers")
		}
	case "amount", "count":
		if len(t.IncomeTypes) == 0 {
			fail("an %s trigger needs incomeTypes: total, debit, credit", t.ValueType)
		}
		for _, side := range t.IncomeTypes {
			if triggerIncomeTitles[side] == "" {
				fail("incomeTypes takes total, debit, credit; not %q", side)
			}
		}
		if t.LowerValue == nil || t.UpperValue == nil || !realNumber(*t.LowerValue) || !realNumber(*t.UpperValue) {
			fail("an %s trigger needs both lowerValue and upperValue: the normal zone between them (a missing bound never fires)", t.ValueType)
		} else if *t.LowerValue > *t.UpperValue {
			fail("lowerValue %v is above upperValue %v", *t.LowerValue, *t.UpperValue)
		}
		if (t.PeriodName == "") != (t.PeriodValue == 0) || t.PeriodName != "" && !slices.Contains(triggerPeriods, t.PeriodName) || t.PeriodValue < 0 {
			fail("a period is periodName (day, month, quarter, year) with periodValue (a whole number above 0), or neither")
		}
		if t.Operator != "" || t.ComparisonValue != "" {
			fail("operator and comparisonValue belong to data triggers")
		}
	default:
		fail(`valueType is amount, count or data; not %q`, t.ValueType)
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

// realNumber: a threshold has no coordinate bound (finite's), only no NaN or infinity.
func realNumber(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

type triggerOption struct {
	Title string `json:"title"`
	Value string `json:"value"`
}

func triggerOptions(value string) []triggerOption {
	if value == "" {
		return []triggerOption{}
	}
	return []triggerOption{{Title: value, Value: value}}
}

// data is ui-kit's dataFromDraft: every key on every save, so a value cleared is cleared on the
// actor rather than left behind by actor/update's key-by-key merge.
func (t *TriggerConfig) data() map[string]any {
	isData := t.ValueType == "data"
	sides := []triggerOption{}
	lower, upper, period, periodValue := "", "", "", ""
	operator, comparison := "", ""
	if isData {
		operator, comparison = t.Operator, t.ComparisonValue
	} else {
		for _, side := range t.IncomeTypes {
			sides = append(sides, triggerOption{Title: triggerIncomeTitles[side], Value: side})
		}
		lower, upper = threshold(*t.LowerValue), threshold(*t.UpperValue)
		if t.PeriodName != "" {
			period, periodValue = t.PeriodName, strconv.FormatInt(t.PeriodValue, 10)
		}
	}
	params := ""
	if len(t.CustomParams) > 0 {
		kept := map[string]string{}
		for _, k := range slices.Sorted(maps.Keys(t.CustomParams)) {
			if key, value := strings.TrimSpace(k), strings.TrimSpace(t.CustomParams[k]); key != "" && value != "" {
				kept[key] = value
			}
		}
		if len(kept) > 0 {
			raw, _ := json.Marshal(kept)
			params = string(raw)
		}
	}
	end := map[string]any{}
	if t.EndDate > 0 {
		end = map[string]any{"startDate": t.EndDate, "endDate": t.EndDate}
	}
	return map[string]any{
		"valueType":         triggerOptions(t.ValueType),
		"accountIncomeType": sides,
		"lowerValue":        lower,
		"upperValue":        upper,
		"periodName":        triggerOptions(period),
		"periodValue":       periodValue,
		"operator":          triggerOptions(operator),
		"comparisonValue":   comparison,
		"customParams":      params,
		"endDate":           end,
	}
}

// threshold writes a bound as plain decimal digits, never in exponent form (ui-kit thresholdText:
// the form's numeric field misreads 1e-7).
func threshold(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
