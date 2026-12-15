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
// gateway serves it (GET /v1/profile, as JSON). Its writer is long-hermes-profiles (kind.schema.json,
// schemaVersion 2: inputs a map by name, clarify a list of {id, question, when, default, required,
// type, options}); sim-api's own sketch of it (the ai/long_task/kinds brief) lists inputs instead, so
// both are read. Keys outside these (schemaVersion, ui, toolGroups) are not the agent's.
type LongTaskManifest struct {
	ID          string
	Title       string
	Description string
	// Intro is what the person is told of the kind before it starts (the launch card's words).
	Intro   string
	I18n    map[string]LongTaskManifestLocale
	Inputs  []LongTaskManifestInput
	Clarify []LongTaskClarification
}

// LongTaskManifestLocale is the kind's words in one language (i18n.<code>): its title, description,
// intro and its questions' words by question id.
type LongTaskManifestLocale struct {
	Title       string                          `json:"title,omitempty"`
	Description string                          `json:"description,omitempty"`
	Intro       string                          `json:"intro,omitempty"`
	Clarify     map[string]LongTaskClarifyWords `json:"clarify,omitempty"`
}

// LongTaskClarifyWords are one question's words in a language: the question and its options' labels
// by option id (i18n.<code>.clarify.<id>).
type LongTaskClarifyWords struct {
	Question string            `json:"question,omitempty"`
	Options  map[string]string `json:"options,omitempty"`
}

// LongTaskManifestInput is one input the kind takes (inputs.<name>): for sources what the launch card
// offers to add (accepts: url, file, text), for target the mode it picks first (prefer).
type LongTaskManifestInput struct {
	Name        string   `json:"name"`
	Required    bool     `json:"required"`
	Description string   `json:"description,omitempty"`
	Accepts     []string `json:"accepts,omitempty"`
	Prefer      string   `json:"prefer,omitempty"`
}

// clarifyTypes are the field types of a typed clarify question (kind.schema.json
// clarification.type, sim-api service_ai_longtask params): the answer to one goes into prepare's
// params under the question's id — text, textarea, url and select a string (select: an option id),
// multiselect an array of option ids, boolean true or false. secret (CE-16514) is typed but never a
// param: the person types it into a password field of the card (sim-api takes it as secrets on launch
// or confirm, seals it for the task's life and never shows it again) — an agent never asks for it.
var clarifyTypes = []string{"text", "textarea", "url", "select", "multiselect", "boolean", clarifySecret}

// clarifySecret is the type of a question the person answers on the card only (a token).
const clarifySecret = "secret"

// LongTaskClarification is one thing to ask the person before prepare: the question, when to ask it
// and what stands without an answer. Required nil: the profile did not say (an untyped question is
// asked when When holds). Type set: a typed question whose answer goes into prepare's params by ID —
// its required absent reads as true, as kind.schema.json, the launch card and sim-api take it: a
// required typed question without a default must be answered (sim-api refuses prepare without it,
// and an empty "" or [] is no answer); one with a default may be left out. Options are a select's
// or multiselect's choices. Default is a string (an untyped question's words, or a text, textarea,
// url or select field's value), a bool (boolean) or option ids (multiselect): the union the kind's
// schema allows, read so (any other shape is left out).
type LongTaskClarification struct {
	ID       string                  `json:"id,omitempty"`
	Question string                  `json:"question"`
	When     string                  `json:"when,omitempty"`
	Type     string                  `json:"type,omitempty"`
	Options  []LongTaskClarifyOption `json:"options,omitempty"`
	Default  any                     `json:"default,omitempty"`
	Required *bool                   `json:"required,omitempty"`
}

// LongTaskClarifyOption is one choice of a select or multiselect question: its id (the answer) and label.
type LongTaskClarifyOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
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
	_ = json.Unmarshal(keys["intro"], &m.Intro)
	m.I18n = readManifestLocales(keys["i18n"])
	m.Inputs = readManifestInputs(keys["inputs"])
	var clarify []json.RawMessage
	_ = json.Unmarshal(keys["clarify"], &clarify)
	typed := map[string]bool{}
	for _, item := range clarify {
		if c, ok := readClarification(item, typed); ok {
			m.Clarify = append(m.Clarify, c)
		}
	}
	return m, true
}

// readManifestLocales reads i18n language by language and key by key: a language that is not an
// object is left out, as is a word, a question's words or an option's label of another shape.
func readManifestLocales(raw json.RawMessage) map[string]LongTaskManifestLocale {
	var langs map[string]json.RawMessage
	_ = json.Unmarshal(raw, &langs)
	out := map[string]LongTaskManifestLocale{}
	for lang, v := range langs {
		keys := readObject(v)
		if keys == nil {
			continue
		}
		var l LongTaskManifestLocale
		_ = json.Unmarshal(keys["title"], &l.Title)
		_ = json.Unmarshal(keys["description"], &l.Description)
		_ = json.Unmarshal(keys["intro"], &l.Intro)
		for id, q := range readObject(keys["clarify"]) {
			words := readObject(q)
			var w LongTaskClarifyWords
			_ = json.Unmarshal(words["question"], &w.Question)
			for option, label := range readObject(words["options"]) {
				var l string
				if json.Unmarshal(label, &l) == nil && l != "" {
					if w.Options == nil {
						w.Options = map[string]string{}
					}
					w.Options[option] = l
				}
			}
			if w.Question != "" || len(w.Options) > 0 {
				if l.Clarify == nil {
					l.Clarify = map[string]LongTaskClarifyWords{}
				}
				l.Clarify[id] = w
			}
		}
		out[lang] = l
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// readObject reads a JSON object's keys; nil when raw is not an object.
func readObject(raw json.RawMessage) map[string]json.RawMessage {
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &keys) != nil {
		return nil
	}
	return keys
}

// readManifestInputs reads inputs as a map by name (the profiles' kind.yaml) or as a list (sim-api's
// sketch), each input key by key.
func readManifestInputs(raw json.RawMessage) []LongTaskManifestInput {
	var inputs []LongTaskManifestInput
	var byName map[string]json.RawMessage
	var list []json.RawMessage
	if json.Unmarshal(raw, &byName) == nil {
		for name, v := range byName {
			if in, ok := readManifestInput(v); ok {
				in.Name = name
				inputs = append(inputs, in)
			}
		}
		slices.SortFunc(inputs, func(a, b LongTaskManifestInput) int { return strings.Compare(a.Name, b.Name) })
	} else if json.Unmarshal(raw, &list) == nil {
		for _, v := range list {
			if in, ok := readManifestInput(v); ok && in.Name != "" {
				inputs = append(inputs, in)
			}
		}
	}
	return inputs
}

func readManifestInput(raw json.RawMessage) (LongTaskManifestInput, bool) {
	keys := readObject(raw)
	if keys == nil {
		return LongTaskManifestInput{}, false
	}
	var in LongTaskManifestInput
	_ = json.Unmarshal(keys["name"], &in.Name)
	_ = json.Unmarshal(keys["required"], &in.Required)
	_ = json.Unmarshal(keys["description"], &in.Description)
	if json.Unmarshal(keys["accepts"], &in.Accepts) != nil {
		in.Accepts = nil
	}
	_ = json.Unmarshal(keys["prefer"], &in.Prefer)
	return in, true
}

// clarifyField is a clarify item as sim-api decodes it to check params (service_ai_longtask
// paramField): an item that does not decode so is no field there, its answers refused as unknown keys.
type clarifyField struct {
	ID       string                  `json:"id"`
	Question string                  `json:"question"`
	Type     string                  `json:"type"`
	Options  []LongTaskClarifyOption `json:"options"`
	Required *bool                   `json:"required"`
	Default  json.RawMessage         `json:"default"`
}

// readClarification reads one clarify item: a bare string is its question; an object is read key by
// key. It is typed (its answer goes into params) only as sim-api takes it for a field: it decodes as
// one (clarifyField), has an id that is not sources or target and is the first item of that id with a
// type (typed holds the ids taken, by any type, as sim-api's fields do), and a type the plugin knows. Any other item is asked in words: no type
// or options. A required that is not a bool reads as absent; a default of another shape than its type
// takes is left out.
func readClarification(raw json.RawMessage, typed map[string]bool) (LongTaskClarification, bool) {
	var c LongTaskClarification
	if json.Unmarshal(raw, &c.Question) == nil {
		return c, strings.TrimSpace(c.Question) != ""
	}
	keys := readObject(raw)
	if keys == nil {
		return c, false
	}
	_ = json.Unmarshal(keys["id"], &c.ID)
	_ = json.Unmarshal(keys["question"], &c.Question)
	_ = json.Unmarshal(keys["when"], &c.When)
	var required *bool
	if json.Unmarshal(keys["required"], &required) == nil {
		c.Required = required
	}
	var field clarifyField
	// sim-api takes any item that decodes with a type for a field, a type it does not know too: that
	// item claims its id, so a later item of the id is no field even when its own type is known.
	first := false
	if json.Unmarshal(raw, &field) == nil && field.ID != "" && field.ID != "sources" && field.ID != "target" &&
		field.Type != "" && !typed[field.ID] {
		typed[field.ID], first = true, true
	}
	if first && slices.Contains(clarifyTypes, field.Type) {
		c.Type = field.Type
		if c.Type == "select" || c.Type == "multiselect" {
			if c.Options = slices.DeleteFunc(field.Options, func(o LongTaskClarifyOption) bool { return o.ID == "" }); len(c.Options) == 0 {
				c.Options = nil
			}
		}
		if c.Required == nil {
			required := true
			c.Required = &required
		}
	}
	if c.Type == clarifySecret {
		// A secret has no default (kind.schema.json refuses one): none is read, none is offered.
		return c, strings.TrimSpace(c.Question) != ""
	}
	c.Default = readClarifyDefault(c.Type, keys["default"])
	return c, strings.TrimSpace(c.Question) != ""
}

// readClarifyDefault reads a question's default as its type takes it: option ids for multiselect,
// a bool for boolean, else a string — "" and [] too: sim-api counts any default present as one, so a
// required question with an empty default need not be answered. nil when absent or of another shape.
func readClarifyDefault(typ string, raw json.RawMessage) any {
	if raw == nil {
		return nil
	}
	switch typ {
	case "multiselect":
		var ids []string
		if json.Unmarshal(raw, &ids) == nil && ids != nil {
			return ids
		}
	case "boolean":
		var b *bool
		if json.Unmarshal(raw, &b) == nil && b != nil {
			return *b
		}
	default:
		var s *string
		if json.Unmarshal(raw, &s) == nil && s != nil {
			return *s
		}
	}
	return nil
}
