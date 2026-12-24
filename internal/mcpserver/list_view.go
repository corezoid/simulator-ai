package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// The list view: what tools/list shows of the console tools. Every schema a run gets rides in the
// model context on every step, so the list leaves out what tells the model nothing. The registered
// tool is untouched: a call is validated against the full pinned schema, and a param the list does
// not show is still accepted.

// methodSuffix is the public method a description ends with: for the reader of the catalog
// (docs/tool-catalog.md), the model never calls it.
var methodSuffix = regexp.MustCompile(` Public [a-z_]+(?:[/-][a-z_]+)+\.$`)

// legacyName is the tool's or method's name in the legacy plugin, for the same reader.
var legacyName = regexp.MustCompile(` \((?:legacy )?(?:existLink|finalizeTransaction|createTransferTwoStep|createAccountPair|getAllLayerPlacements)\)`)

// listHidden are the params of a tool the list does not show (a dot path, array items implied):
// they do nothing in this tool, or are editor state no request asks for.
var listHidden = map[string][]string{
	"transfers_filter_count":    {"cursor", "limit", "offset"},
	"transactions_filter_count": {"cursor", "limit", "offset"}, // orderBy stays: it picks the date from and to bound
	// They describe the account createAccount opens; a read opens none.
	"counter_get":           {"actorId", "data", "precision", "tagName", "title"},
	"counter_by_period_get": {"actorId", "data", "precision", "tagName", "title"},
	"accounts_list":         {"fields"}, // accepted, not applied by the backend
	"accounts_by_ref_list":  {"fields"},
	"layer_placements_manage": {"contextGraphId",
		"items.data.layerSettings.anisotropy", "items.data.layerSettings.baseline", "items.data.layerSettings.flaskView",
		"items.data.layerSettings.ganttOrder", "items.data.layerSettings.ganttPhase", "items.data.layerSettings.neighbors",
		"items.data.layerSettings.profile",
		"items.data.layerSettings.userId", "items.data.layerSettings.userNick"},
}

// listTerse replaces param descriptions, by their exact text: an empty one goes, when the param's
// name, type and enum (or the tool's description) already say it. TestListViewTextsAreUsed fails for
// a text the pinned contracts no longer have.
var listTerse = map[string]string{
	"Account name identifier":                             "",
	"Account template identifier":                         "",
	"Account type":                                        "",
	"Account type (default fact)":                         "",
	"Actor identifier":                                    "",
	"Currency identifier":                                 "",
	"Free-text comment":                                   "",
	"Income side":                                         "",
	"Income side (default debit)":                         "",
	"Maximum number of items to return":                   "",
	"Number of items to skip":                             "",
	"Sort direction":                                      "",
	"Sort direction (ASC, DESC)":                          "",
	"Sort field":                                          "",
	"Page size (default 50)":                              "Default 50",
	"Offset paging (legacy compatibility; prefer cursor)": "Prefer cursor",
	"Relation type: parents, children or linked":          "",
	"Transfer type: completed, authorized, declined, canceled or reversed":                                                                                   "",
	"Transaction type: completed, authorized, declined, canceled, reversed, minLimitChanged or maxLimitChanged":                                              "",
	"Several account types at once (fact, plan, min, max, avg); mutually exclusive with accountType.":                                                        "fact, plan, min, max, avg; not with accountType",
	"Only the accounts under any of these account names; mutually exclusive with nameId.":                                                                    "Any of these account names; not with nameId",
	"Account name identifier; mutually exclusive with nameIds":                                                                                               "Not with nameIds",
	"Lower bound (inclusive) on the STORED available balance (amount minus hold).":                                                                           "Lowest stored balance less hold, inclusive",
	"Upper bound (inclusive) on the STORED available balance (amount minus hold).":                                                                           "Highest stored balance less hold, inclusive",
	"Case-insensitive substring of the account NAME (legacy query); LIKE metacharacters are matched literally":                                               "Substring of the account name",
	"Account type: fact or plan, or an aggregate (min, max, avg) — a separate row legacy keeps next to the fact pair, whose balance is a counter aggregate.": "fact, plan, or an aggregate row (min, max, avg)",
	// The counter tools: counter_get's description says how a counter is addressed.
	"Account name given by its name, not its nameId":                                                                                  "",
	"Currency given by its name, not its currencyId":                                                                                  "",
	"Income side the counter belongs to: debit or credit":                                                                             "",
	"Account template of the actor the counter belongs to":                                                                            "",
	"Ref of the actor within formId":                                                                                                  "",
	"With createAccount: precision of the currency when it has to be created":                                                         "With createAccount: precision of a new currency",
	"With createAccount: title of the actor created when formId has no actor with actorRef yet":                                       "With createAccount: title of a new actor",
	"With createAccount: data (template field values) of the actor created when formId has no actor with actorRef yet":                "With createAccount: field values of a new actor",
	"With createAccount: open the account on this actor (of this workspace) instead of finding or creating it by formId and actorRef": "With createAccount: this actor instead of formId and actorRef",
}

// addListView makes tools/list of s answer the list view.
func addListView(s *server.MCPServer) {
	server.WithToolFilter(func(_ context.Context, tools []mcp.Tool) []mcp.Tool {
		out := make([]mcp.Tool, len(tools))
		for i := range tools {
			out[i] = listed(tools[i])
		}
		return out
	})(s)
}

// listed is one tool as tools/list shows it.
func listed(t mcp.Tool) mcp.Tool {
	t.Description = legacyName.ReplaceAllString(methodSuffix.ReplaceAllString(t.Description, ""), "")
	if t.RawInputSchema == nil {
		return t
	}
	dec := json.NewDecoder(bytes.NewReader(t.RawInputSchema))
	dec.UseNumber()
	var schema map[string]any
	if dec.Decode(&schema) != nil {
		return t
	}
	for _, path := range listHidden[t.Name] {
		hideParam(schema, strings.Split(path, "."))
	}
	terse(schema)
	if raw, err := json.Marshal(schema); err == nil {
		t.RawInputSchema = raw
	}
	return t
}

// hideParam removes the param at path from an object schema; a required param is never hidden.
func hideParam(schema map[string]any, path []string) {
	if items, ok := schema["items"].(map[string]any); ok {
		schema = items
	}
	props, _ := schema["properties"].(map[string]any)
	if len(path) == 1 {
		if required, _ := schema["required"].([]any); !containsAny(required, path[0]) {
			delete(props, path[0])
		}
		return
	}
	if inner, ok := props[path[0]].(map[string]any); ok {
		hideParam(inner, path[1:])
	}
}

func containsAny(list []any, name string) bool {
	for _, v := range list {
		if v == name {
			return true
		}
	}
	return false
}

// rulesToKeywords keeps what only the validator's rules say of an array: its longest length, and the
// values of its items (the rules after dive).
func rulesToKeywords(schema map[string]any) {
	items, isArray := schema["items"].(map[string]any)
	if !isArray {
		return
	}
	rules, _ := schema["x-validation-rules"].([]any)
	dived := false
	for _, r := range rules {
		rule, _ := r.(string)
		name, value, _ := strings.Cut(rule, "=")
		switch {
		case name == "dive":
			dived = true
		case name == "max" && !dived && schema["maxItems"] == nil:
			schema["maxItems"] = json.Number(value)
		case name == "oneof" && dived && items["enum"] == nil:
			items["enum"] = strings.Fields(value)
		}
	}
}

// terse walks a schema and drops its noise: the validator's own rules (what only they say of an array
// becomes its keywords), the bounds no caller comes near, and the descriptions of listTerse.
func terse(schema map[string]any) {
	rulesToKeywords(schema)
	delete(schema, "x-validation-rules")
	for key, idle := range map[string][]string{"minLength": {"1"}, "minimum": {"0", "1"}, "maxLength": {"255", "256"}} {
		if n, ok := schema[key].(json.Number); ok {
			for _, v := range idle {
				if n.String() == v {
					delete(schema, key)
				}
			}
		}
	}
	if d, ok := schema["description"].(string); ok {
		if short, known := listTerse[d]; known && short == "" {
			delete(schema, "description")
		} else if known {
			schema["description"] = short
		}
	}
	for _, key := range []string{"properties", "$defs"} {
		if named, ok := schema[key].(map[string]any); ok {
			for _, v := range named {
				if s, ok := v.(map[string]any); ok {
					terse(s)
				}
			}
		}
	}
	for _, key := range []string{"items", "additionalProperties"} {
		if s, ok := schema[key].(map[string]any); ok {
			terse(s)
		}
	}
	for _, key := range []string{"oneOf", "anyOf", "allOf"} {
		if list, ok := schema[key].([]any); ok {
			for _, v := range list {
				if s, ok := v.(map[string]any); ok {
					terse(s)
				}
			}
		}
	}
}
