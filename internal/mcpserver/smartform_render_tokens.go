package mcpserver

import (
	"encoding/json"
	"regexp"
	"strings"
)

// redactedToken stands in a whole render for an Onfido SDK token written into the page.
const redactedToken = "[redacted]"

// vmPathExpr is a binding to one view-model value by a plain dotted path: `{{ vm.kyc.token }}`.
var vmPathExpr = regexp.MustCompile(`^\{\{\s*vm((?:\.[A-Za-z_$][A-Za-z0-9_$]*)+)\s*\}\}$`)

// withholdOnfidoTokens keeps the Onfido SDK tokens of a whole render from the model: an applicant's
// token is the page backend's, filled into the view model at render. For every IntegrationWidget
// node of provider onfido (in the tree or its definitions) the value its initOptions.token binds is
// deleted from the view model; a token written into the page itself (or resolved into it) is
// replaced. A binding this cannot follow withholds the whole view model, with a warning. page is
// changed in place; the answer is whether anything was withheld.
func withholdOnfidoTokens(page map[string]json.RawMessage) bool {
	var paths [][]string
	opaque, changed := false, false
	for key, raw := range page {
		if key == "viewModel" || key == "integrations" {
			continue
		}
		var v any
		if json.Unmarshal(raw, &v) != nil {
			continue
		}
		found := false
		walkOnfidoTokens(v, func(options map[string]any) {
			token, ok := options["token"].(string)
			if !ok || token == "" {
				return
			}
			if m := vmPathExpr.FindStringSubmatch(token); m != nil {
				paths = append(paths, strings.Split(m[1][1:], "."))
				return
			}
			if strings.Contains(token, "{{") {
				opaque = true
				return
			}
			options["token"], found = redactedToken, true
		})
		if found {
			page[key], _ = json.Marshal(v)
			changed = true
		}
	}
	if len(paths) == 0 && !opaque {
		return changed
	}
	var vm map[string]any
	if raw, ok := page["viewModel"]; !ok || json.Unmarshal(raw, &vm) != nil || vm == nil {
		return changed
	}
	if opaque {
		page["viewModel"] = json.RawMessage(`{}`)
		appendWarning(page, "viewModel withheld: an Onfido token is bound by an expression the plugin cannot follow")
		return true
	}
	for _, path := range paths {
		changed = deletePath(vm, path) || changed
	}
	page["viewModel"], _ = json.Marshal(vm)
	return changed
}

// walkOnfidoTokens calls fn with the initOptions of every onfido IntegrationWidget node under v.
func walkOnfidoTokens(v any, fn func(options map[string]any)) {
	switch t := v.(type) {
	case []any:
		for _, item := range t {
			walkOnfidoTokens(item, fn)
		}
	case map[string]any:
		if t["type"] == "IntegrationWidget" {
			if props, ok := t["props"].(map[string]any); ok {
				config, _ := props["config"].(map[string]any)
				if props["provider"] == "onfido" || config["provider"] == "onfido" {
					if options, ok := config["initOptions"].(map[string]any); ok {
						fn(options)
					}
				}
			}
		}
		for _, child := range t {
			walkOnfidoTokens(child, fn)
		}
	}
}

// deletePath deletes the value at path from m: whether there was one.
func deletePath(m map[string]any, path []string) bool {
	for i, key := range path {
		if i == len(path)-1 {
			_, ok := m[key]
			delete(m, key)
			return ok
		}
		next, ok := m[key].(map[string]any)
		if !ok {
			return false
		}
		m = next
	}
	return false
}

// appendWarning adds a warning to a whole render's warnings, creating the list when absent.
func appendWarning(page map[string]json.RawMessage, warning string) {
	var warnings []any
	if raw, ok := page["warnings"]; ok && json.Unmarshal(raw, &warnings) != nil {
		warnings = nil
	}
	page["warnings"], _ = json.Marshal(append(warnings, warning))
}
