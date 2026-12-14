package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

type triggerBinding struct {
	Triggers []string `json:"triggers"`
	Changed  bool     `json:"changed"`
	Lost     []string `json:"lost"`
}

// triggers (console-full, sim-api with the trigger call methods public): a trigger made on an
// actor's account in one step and read back bound, bound to the pair and unbound again with the
// account's binding kept, given an end date, a data trigger bound to a field, and the call
// history of the last day read and counted. Nothing is re-sent: that calls external webhooks.
func triggers(c *client, stamp string) error {
	var pair struct {
		NameID     string `json:"nameId"`
		CurrencyID int64  `json:"currencyId"`
	}
	if err := c.tool("account_pair_create", map[string]any{"accountName": "AI smoke trigger " + stamp, "currencyName": "AI smoke tunit " + stamp, "precision": 2}, &pair); err != nil {
		return err
	}
	var actor id
	if err := c.tool("layer_create", map[string]any{"title": "AI smoke trigger " + stamp}, &actor); err != nil {
		return err
	}
	if err := c.tool("account_create", map[string]any{"actorId": actor.ID, "nameId": pair.NameID, "currencyId": pair.CurrencyID}, new(json.RawMessage)); err != nil {
		return err
	}
	account := map[string]any{"kind": "account", "actorId": actor.ID, "nameId": pair.NameID, "currencyId": pair.CurrencyID}
	var made struct {
		ID      string          `json:"id"`
		Binding *triggerBinding `json:"binding"`
	}
	if err := c.tool("trigger_create", map[string]any{"title": "AI smoke low balance " + stamp, "valueType": "amount", "lowerValue": 100, "upperValue": 1e9,
		"customParams": map[string]string{"smoke": stamp}, "target": account}, &made); err != nil {
		return err
	}
	if made.ID == "" || made.Binding == nil || !slices.Contains(made.Binding.Triggers, made.ID) {
		return fmt.Errorf("trigger_create answered %+v, want the trigger bound to the account", made)
	}
	pairTarget := map[string]any{"kind": "pair", "nameId": pair.NameID, "currencyId": pair.CurrencyID}
	for _, step := range []struct {
		tool    string
		target  map[string]any
		bound   bool
		changed bool
	}{
		{"trigger_bind", pairTarget, true, true},
		{"trigger_bind", pairTarget, true, false}, // already bound: nothing written
		{"trigger_unbind", pairTarget, false, true},
	} {
		var b triggerBinding
		if err := c.tool(step.tool, map[string]any{"triggerId": made.ID, "target": step.target}, &b); err != nil {
			return err
		}
		if slices.Contains(b.Triggers, made.ID) != step.bound || b.Changed != step.changed {
			return fmt.Errorf("%s on the pair answered %+v", step.tool, b)
		}
	}
	var kept struct {
		List []id `json:"list"`
	}
	if err := c.tool("account_actor_triggers_list", map[string]any{"actorId": actor.ID, "nameId": pair.NameID, "currencyId": pair.CurrencyID}, &kept); err != nil {
		return err
	}
	if !slices.ContainsFunc(kept.List, func(t id) bool { return t.ID == made.ID }) {
		return fmt.Errorf("the account lost its trigger after the pair's unbind: %v", kept.List)
	}
	end := time.Now().Add(30 * 24 * time.Hour).UnixMilli() // the unit the tools teach
	if err := c.tool("trigger_update", map[string]any{"triggerId": made.ID, "title": "AI smoke low balance " + stamp, "valueType": "amount",
		"lowerValue": 50, "upperValue": 1e9, "endDate": end}, new(json.RawMessage)); err != nil {
		return err
	}
	var field struct {
		ID      string          `json:"id"`
		Binding *triggerBinding `json:"binding"`
	}
	if err := c.tool("trigger_create", map[string]any{"title": "AI smoke done " + stamp, "valueType": "data", "operator": "=", "comparisonValue": "done",
		"target": map[string]any{"kind": "field", "actorId": actor.ID, "dataField": "description"}}, &field); err != nil {
		return err
	}
	if field.Binding == nil || !slices.Contains(field.Binding.Triggers, field.ID) {
		return fmt.Errorf("the data trigger is not bound to the field: %+v", field)
	}
	to := time.Now().UnixMilli()
	window := map[string]any{"from": to - 24*time.Hour.Milliseconds(), "to": to, "actorIdInit": made.ID}
	var count struct {
		Count *int `json:"count"`
	}
	if err := c.tool("trigger_calls_list", window, new(json.RawMessage)); err != nil {
		return err
	}
	if err := c.tool("trigger_calls_count", window, &count); err != nil {
		return err
	}
	if count.Count == nil {
		return fmt.Errorf("trigger_calls_count answered no count")
	}
	fmt.Println("OK triggers", made.ID, field.ID, "calls", *count.Count)
	return nil
}
