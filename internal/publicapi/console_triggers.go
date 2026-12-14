package publicapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// TriggerTarget is what a trigger is bound to: an account pair as a whole (kind pair: nameId,
// currencyId), one actor's own account of a pair (account: actorId, nameId, currencyId) or one data
// field of an actor (field: actorId, dataField). Each kind is one public binding set, replaced whole
// by its update method; the tools below change one trigger in it.
type TriggerTarget struct {
	Kind       string `json:"kind"`
	ActorID    string `json:"actorId,omitempty"`
	NameID     string `json:"nameId,omitempty"`
	CurrencyID int64  `json:"currencyId,omitempty"`
	DataField  string `json:"dataField,omitempty"`
}

// bindingSet is the list and update method of a target's binding set and the params naming it.
func (t TriggerTarget) bindingSet(workspace string) (list, update string, params map[string]any, err error) {
	params = map[string]any{"accId": workspace}
	switch t.Kind {
	case "pair", "account":
		if !validID(t.NameID) || t.CurrencyID < 1 {
			return "", "", nil, fmt.Errorf("a %s target needs nameId and currencyId", t.Kind)
		}
		params["nameId"], params["currencyId"] = t.NameID, t.CurrencyID
		if t.Kind == "pair" {
			if t.ActorID != "" || t.DataField != "" {
				return "", "", nil, errors.New("a pair target takes nameId and currencyId only (the pair as a whole, every actor's account of it)")
			}
			return "account/triggers/list", "account/triggers/update", params, nil
		}
		if !validID(t.ActorID) || t.DataField != "" {
			return "", "", nil, errors.New("an account target takes actorId, nameId and currencyId")
		}
		params["actorId"] = t.ActorID
		return "account_actor/triggers/list", "account_actor/triggers/update", params, nil
	case "field":
		if !validID(t.ActorID) || !validID(t.DataField) || t.NameID != "" || t.CurrencyID != 0 {
			return "", "", nil, errors.New("a field target takes actorId and dataField (the field's id in the template)")
		}
		params["actorId"], params["dataField"] = t.ActorID, t.DataField
		return "actor/field/triggers/list", "actor/field/triggers/update", params, nil
	}
	return "", "", nil, fmt.Errorf("target kind is pair, account or field; not %q", t.Kind)
}

// boundTriggers reads the ids of a binding set.
func (c *Client) boundTriggers(ctx context.Context, method string, params map[string]any) ([]string, error) {
	page, err := call[map[string]any, pageWire[struct {
		ID string `json:"id"`
	}]](ctx, c, method, params)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	ids := make([]string, 0, len(page.List))
	for _, t := range page.List {
		ids = append(ids, t.ID)
	}
	return ids, nil
}

// TriggerBinding is a binding set as read back after a write. Lost names triggers that were bound
// when the write started and are not now: someone replaced the set at the same time.
type TriggerBinding struct {
	Target   TriggerTarget `json:"target"`
	Triggers []string      `json:"triggers"`
	Changed  bool          `json:"changed"`
	Lost     []string      `json:"lost,omitempty"`
}

// readBack re-reads a binding set after a write and names the triggers it lost on the way.
func (c *Client) readBack(ctx context.Context, target TriggerTarget, list string, params map[string]any, before []string, removed string) (TriggerBinding, error) {
	after, err := c.boundTriggers(ctx, list, params)
	if err != nil {
		return TriggerBinding{}, fmt.Errorf("the binding was written; reading it back failed, read it before retrying: %w", err)
	}
	out := TriggerBinding{Target: target, Triggers: after, Changed: true}
	for _, id := range before {
		if id != removed && !slices.Contains(after, id) {
			out.Lost = append(out.Lost, id)
		}
	}
	return out, nil
}

// TriggerCreateInput is a new trigger: its configuration, optionally a target to bind it to and an
// API user to share it with — a trigger calls only the API users that can see it.
type TriggerCreateInput struct {
	TriggerConfig
	Target    *TriggerTarget `json:"target,omitempty"`
	APIUserID int64          `json:"apiUserId,omitempty"`
}

// TriggerCreated is the new trigger, its binding as read back and the API user it was shared with.
type TriggerCreated struct {
	ID         string          `json:"id"`
	Title      string          `json:"title"`
	Binding    *TriggerBinding `json:"binding,omitempty"`
	SharedWith int64           `json:"sharedWith,omitempty"`
}

// CreateTrigger is ui-kit's create-and-bind: one atomic batch creates the trigger actor, adds it to
// the target's binding set (the set read just before, plus the new id) and, with apiUserId, gives
// that API user view on it. Any refusal stores nothing.
func (c *Client) CreateTrigger(ctx context.Context, in TriggerCreateInput) (TriggerCreated, error) {
	if e := consoleOnly(c); e != nil {
		return TriggerCreated{}, e
	}
	in.normalize()
	if err := in.validate(time.Now()); err != nil {
		return TriggerCreated{}, err
	}
	if in.APIUserID < 0 {
		return TriggerCreated{}, errors.New("apiUserId is an API user's id")
	}
	ws := c.workspace()
	var list, update string
	var params map[string]any
	var before []string
	if in.Target != nil {
		if !slices.Contains(triggerTargetKinds[in.ValueType], in.Target.Kind) {
			return TriggerCreated{}, fmt.Errorf("a %s trigger binds to %v, not to a %s", in.ValueType, triggerTargetKinds[in.ValueType], in.Target.Kind)
		}
		var err error
		if list, update, params, err = in.Target.bindingSet(ws); err != nil {
			return TriggerCreated{}, err
		}
		if before, err = c.boundTriggers(ctx, list, params); err != nil {
			return TriggerCreated{}, err
		}
	}
	formID, err := c.systemFormID(ctx, "AccountTriggers")
	if err != nil {
		return TriggerCreated{}, err
	}
	items := []atomicItem{{Method: "actor/create", Params: map[string]any{"accId": ws, "formId": formID, "title": in.Title, "data": in.data(), "fields": []string{"id", "title"}}}}
	if in.Target != nil {
		bind := map[string]any{"triggers": append(slices.Clone(before), "$0.id")}
		for k, v := range params {
			bind[k] = v
		}
		items = append(items, atomicItem{Method: update, Params: bind, UseRefs: true})
	}
	if in.APIUserID > 0 {
		share := []accessAction{{Action: "create", UserID: in.APIUserID, Privs: json.RawMessage(`{"view":true}`)}}
		items = append(items, atomicItem{Method: "access_rule/actor/share", Params: map[string]any{"accId": ws, "actorId": "$0.id", "actions": share}, UseRefs: true})
	}
	results, err := c.atomicItems(ctx, items)
	if item := (*atomicItemError)(nil); err != nil && in.Target != nil && errors.As(err, &item) && item.Index == 1 {
		return TriggerCreated{}, bindingRefused(err)
	} else if err != nil {
		return TriggerCreated{}, err
	}
	var created struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	if json.Unmarshal(results[0], &created) != nil || !validID(created.ID) {
		return TriggerCreated{}, errors.New("batch committed but actor/create returned no trigger id; find the trigger by its title before retrying")
	}
	out := TriggerCreated{ID: created.ID, Title: created.Title, SharedWith: in.APIUserID}
	if in.Target != nil {
		binding, err := c.readBack(ctx, *in.Target, list, params, before, "")
		if err != nil {
			// The tool answers only the error: name the trigger, so a retry does not make a second one.
			return out, fmt.Errorf("trigger %s was created, bound and shared; do not create it again: %w", out.ID, err)
		}
		out.Binding = &binding
	}
	return out, nil
}

// TriggerUpdateInput replaces a trigger's whole configuration.
type TriggerUpdateInput struct {
	TriggerConfig
	TriggerID string `json:"triggerId"`
}

// TriggerUpdated is the trigger as written.
type TriggerUpdated struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// UpdateTrigger writes a trigger's whole configuration (every key, as ui-kit's dialog does); its
// bindings and sharing stay as they are.
func (c *Client) UpdateTrigger(ctx context.Context, in TriggerUpdateInput) (TriggerUpdated, error) {
	if e := consoleOnly(c); e != nil {
		return TriggerUpdated{}, e
	}
	if !validID(in.TriggerID) {
		return TriggerUpdated{}, errors.New("triggerId required")
	}
	in.normalize()
	if err := in.validate(time.Now()); err != nil {
		return TriggerUpdated{}, err
	}
	if err := c.checkTrigger(ctx, in.TriggerID, in.ValueType); err != nil {
		return TriggerUpdated{}, err
	}
	params := map[string]any{"accId": c.workspace(), "actorId": in.TriggerID, "title": in.Title, "data": in.data(), "fields": []string{"id", "title"}}
	out, err := call[map[string]any, TriggerUpdated](ctx, c, "actor/update", params)
	if err != nil {
		return TriggerUpdated{}, err
	}
	return out, nil
}

// checkTrigger refuses to write a trigger's configuration over an actor that is no trigger (a
// watched actor's id taken for the trigger's would lose its title and data) and to move a bound
// trigger between an account and a field: its bindings stay, and sim-api checks the kind only when
// a binding set is written, so it would silently never fire.
func (c *Client) checkTrigger(ctx context.Context, id, valueType string) error {
	actor, err := call[map[string]any, struct {
		FormID int64 `json:"formId"`
		Data   struct {
			ValueType json.RawMessage `json:"valueType"`
		} `json:"data"`
	}](ctx, c, "actor/get", map[string]any{"accId": c.workspace(), "actorId": id, "fields": []string{"id", "formId", "data"}})
	if err != nil {
		return err
	}
	formID, err := c.systemFormID(ctx, "AccountTriggers")
	if err != nil {
		return err
	}
	if actor.FormID != formID {
		return fmt.Errorf("actor %s is not a trigger (an actor of the AccountTriggers template); a call's trigger is its actorIdInit", id)
	}
	if was := optionValue(actor.Data.ValueType); was != "" && triggerWatches(was) != triggerWatches(valueType) {
		return fmt.Errorf("trigger %s is a %s trigger, which watches %s, and keeps that kind (its bindings would never fire a %s trigger): create a new one instead", id, was, triggerWatches(was), valueType)
	}
	return nil
}

// optionValue reads a select value as pong-front-end writes it ([{title, value}]) or as a plain string.
func optionValue(raw json.RawMessage) string {
	var options []triggerOption
	if json.Unmarshal(raw, &options) == nil && len(options) > 0 {
		return options[0].Value
	}
	var value string
	_ = json.Unmarshal(raw, &value)
	return value
}

// bindingRefused explains an access refusal of a binding write. Besides the rights on the target,
// the write sends back every trigger already bound there and sim-api checks view on each, so one the
// caller cannot see blocks every change of that target.
func bindingRefused(err error) error {
	var api *APIError
	if errors.As(err, &api) && api.Reason == "accessDenied" {
		return fmt.Errorf("%w (either the rights on the target are missing — modify on the pair, view on the actor — or a trigger already "+
			"bound to the target is one you cannot view: the write sends back every one, so its owner must share it with you)", err)
	}
	return err
}

// TriggerBindInput names one trigger and one target.
type TriggerBindInput struct {
	TriggerID string        `json:"triggerId"`
	Target    TriggerTarget `json:"target"`
}

// BindTrigger adds one trigger to a target's binding set and leaves the others bound: read, add,
// write the whole set, read back. A trigger already bound changes nothing.
func (c *Client) BindTrigger(ctx context.Context, in TriggerBindInput) (TriggerBinding, error) {
	return c.changeBinding(ctx, in, true)
}

// UnbindTrigger takes one trigger out of a target's binding set and leaves the others bound.
func (c *Client) UnbindTrigger(ctx context.Context, in TriggerBindInput) (TriggerBinding, error) {
	return c.changeBinding(ctx, in, false)
}

func (c *Client) changeBinding(ctx context.Context, in TriggerBindInput, bind bool) (TriggerBinding, error) {
	if e := consoleOnly(c); e != nil {
		return TriggerBinding{}, e
	}
	if !validID(in.TriggerID) {
		return TriggerBinding{}, errors.New("triggerId required")
	}
	list, update, params, err := in.Target.bindingSet(c.workspace())
	if err != nil {
		return TriggerBinding{}, err
	}
	before, err := c.boundTriggers(ctx, list, params)
	if err != nil {
		return TriggerBinding{}, err
	}
	if slices.Contains(before, in.TriggerID) == bind {
		return TriggerBinding{Target: in.Target, Triggers: before}, nil
	}
	next := slices.DeleteFunc(slices.Clone(before), func(id string) bool { return id == in.TriggerID })
	removed := in.TriggerID
	if bind {
		next, removed = append(next, in.TriggerID), ""
	}
	write := map[string]any{"triggers": next}
	for k, v := range params {
		write[k] = v
	}
	if _, err := call[map[string]any, json.RawMessage](ctx, c, update, write); err != nil {
		return TriggerBinding{}, bindingRefused(fmt.Errorf("%s: %w", update, err))
	}
	return c.readBack(ctx, in.Target, list, params, before, removed)
}
