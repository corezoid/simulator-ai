package publicapi

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// LongTaskKind is one kind sim-api runs (ai/long_task/kinds): its generic knobs and its profile's
// own description of it. Manifest is the profile's kind.yaml, opaque to sim-api and passed through
// (null: none, or its pod did not answer); ReadLongTaskManifest reads what the agent is told of it.
type LongTaskKind struct {
	ID            string             `json:"id"`
	Title         string             `json:"title"`
	Targets       []string           `json:"targets"`
	DefaultTarget string             `json:"defaultTarget"`
	Templates     []LongTaskTemplate `json:"templates"`
	Estimate      bool               `json:"estimate"`
	Manifest      json.RawMessage    `json:"manifest"`
}

// LongTaskKindList is every kind the stand runs, in its order.
type LongTaskKindList struct {
	List []LongTaskKind `json:"list"`
}

// LongTaskKinds lists the kinds of long tasks the stand runs through public ai/long_task/kinds: each
// with its targets, default target, templates and its profile's manifest. What a kind is for is its
// profile's words; the plugin names no kind.
func (c *Client) LongTaskKinds(ctx context.Context) (LongTaskKindList, error) {
	if e := consoleOnly(c); e != nil {
		return LongTaskKindList{}, e
	}
	type request struct {
		AccID string `json:"accId"`
	}
	out, err := call[request, LongTaskKindList](ctx, c, "ai/long_task/kinds", request{c.workspace()})
	if err != nil {
		return LongTaskKindList{}, err
	}
	seen := map[string]bool{}
	for _, k := range out.List {
		if k.ID == "" || seen[k.ID] || len(k.Targets) == 0 || !slices.Contains(k.Targets, k.DefaultTarget) {
			return LongTaskKindList{}, errors.New("invalid ai/long_task/kinds result: a kind without id, repeated, or without its default among its targets")
		}
		seen[k.ID] = true
	}
	if out.List == nil {
		out.List = []LongTaskKind{}
	}
	return out, nil
}

// LongTaskManifest is what a kind's long Hermes profile says of it: its kind.yaml as the profile's
// gateway serves it (GET /v1/profile, as JSON). Its writer is long-hermes-profiles (kindManifest:
// inputs a map by name, clarify a list of {id, question, when, default, required}); sim-api's own
// sketch of it (the ai/long_task/kinds brief) lists inputs instead, so both are read. Keys outside
// these are not the agent's.
type LongTaskManifest struct {
	ID          string
	Title       string
	Description string
	I18n        map[string]LongTaskManifestLocale
	Inputs      []LongTaskManifestInput
	Clarify     []LongTaskClarification
}

// LongTaskManifestLocale is the kind's title and description in one language (i18n.<code>).
type LongTaskManifestLocale struct {
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
}

// LongTaskManifestInput is one input the kind takes (inputs.<name>).
type LongTaskManifestInput struct {
	Name        string `json:"name"`
	Required    bool   `json:"required"`
	Description string `json:"description,omitempty"`
}

// LongTaskClarification is one thing to ask the person before prepare: the question, when to ask it
// and what stands without an answer. Required nil: the profile did not say (asked when When holds).
type LongTaskClarification struct {
	ID       string `json:"id,omitempty"`
	Question string `json:"question"`
	When     string `json:"when,omitempty"`
	Default  string `json:"default,omitempty"`
	Required *bool  `json:"required,omitempty"`
}

// ReadLongTaskManifest reads a kind's manifest key by key: a key of another shape is left out
// rather than losing the rest, and a manifest that is not an object (null) reads as none.
func ReadLongTaskManifest(raw json.RawMessage) (LongTaskManifest, bool) {
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &keys) != nil || keys == nil {
		return LongTaskManifest{}, false
	}
	var m LongTaskManifest
	_ = json.Unmarshal(keys["id"], &m.ID)
	_ = json.Unmarshal(keys["title"], &m.Title)
	_ = json.Unmarshal(keys["description"], &m.Description)
	if json.Unmarshal(keys["i18n"], &m.I18n) != nil {
		m.I18n = nil
	}
	var byName map[string]LongTaskManifestInput
	if json.Unmarshal(keys["inputs"], &byName) == nil {
		for name, in := range byName {
			in.Name = name
			m.Inputs = append(m.Inputs, in)
		}
		slices.SortFunc(m.Inputs, func(a, b LongTaskManifestInput) int { return strings.Compare(a.Name, b.Name) })
	} else if json.Unmarshal(keys["inputs"], &m.Inputs) != nil {
		m.Inputs = nil
	}
	var clarify []json.RawMessage
	_ = json.Unmarshal(keys["clarify"], &clarify)
	for _, item := range clarify {
		var c LongTaskClarification
		if json.Unmarshal(item, &c.Question) != nil && json.Unmarshal(item, &c) != nil {
			continue
		}
		if strings.TrimSpace(c.Question) != "" {
			m.Clarify = append(m.Clarify, c)
		}
	}
	return m, true
}
