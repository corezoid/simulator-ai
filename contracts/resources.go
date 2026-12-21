package contracts

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Resources is the projection of the public Smart Form resources, release archive and install
// methods (application/resources/*, release/archive/*, application/install[/preview],
// application/upgrade), made by cmd/gen-graph-contract -profile resources from the public OpenRPC
// of the sim-api revision resources-source.json pins. The parity tools on these methods take their
// input schemas from it, as the other parity tools take theirs from Parity.
//
//go:embed resources-openrpc.json
var Resources []byte

// ResourcesPin records where Resources was projected from.
//
//go:embed resources-source.json
var ResourcesPin []byte

// resourcesMethod is the reviewed shape of one method: its scope, every param (accId is the
// host's) and every result field, sorted.
type resourcesMethod struct {
	scope          string
	params, result []string
}

var (
	taskResult    = []string{"task"}
	archiveResult = []string{"archiveReleaseId", "downloadUrl", "error", "fileName", "releaseId", "size", "state", "taskId"}
)

var resourcesMethods = map[string]resourcesMethod{
	"application/resources/check": {"actors.readonly", []string{"accId", "actorId", "env", "source", "sources"},
		[]string{"expressions", "fileError", "hasFile", "members", "numericIds", "truncated", "unlisted"}},
	"application/resources/resolve":  {"actors.readonly", []string{"accId", "actorId", "env", "paths", "source"}, []string{"keys", "values"}},
	"application/resources/recreate": {"actors.management", []string{"accId", "actorId", "keys", "releaseId"}, taskResult},
	"release/archive/get":            {"actors.readonly", []string{"accId", "actorId", "releaseId"}, archiveResult},
	"release/archive/retry":          {"actors.management", []string{"accId", "actorId", "releaseId"}, archiveResult},
	"application/install/preview": {"actors.readonly", []string{"accId", "actorId", "fileName", "rootRef"},
		[]string{"accounts", "candidates", "counts", "items", "release", "requires", "root", "rootMatches", "size", "truncated"}},
	"application/install": {"actors.management", []string{"accId", "authorize", "color", "description", "fileName", "members", "picture",
		"ref", "rootRef", "sharedWith", "template", "title"}, taskResult},
	"application/upgrade": {"actors.management", []string{"accId", "actorId", "dataPolicy", "fileName", "members", "rootRef"}, taskResult},
}

// ResourcesMethods are the projected method names, sorted.
func ResourcesMethods() []string { return slices.Sorted(maps.Keys(resourcesMethods)) }

// IsResourcesMethod says whether method is pinned by Resources rather than Parity.
func IsResourcesMethod(method string) bool {
	_, ok := resourcesMethods[method]
	return ok
}

var (
	resourcesOnce    sync.Once
	resourcesSchemas map[string]json.RawMessage
	resourcesErr     error
)

// loadResources checks the projection is the reviewed contract and derives each method's tool
// input schema (pinnedInputSchemas).
func loadResources() {
	resourcesSchemas, resourcesErr = pinnedInputSchemas(Resources, resourcesMethods, "smart form resources")
}

// pinnedInputSchemas checks a projection is the reviewed contract (exactly these public methods with
// their scopes, params and result fields) and derives each method's tool input schema the way
// loadParity does: accId left out, descriptions compacted, backend tags dropped. The array bounds
// the backend keeps only in its validation rules become minItems/maxItems. what names the pin in
// its drift errors.
func pinnedInputSchemas(raw []byte, reviewed map[string]resourcesMethod, what string) (map[string]json.RawMessage, error) {
	var source struct {
		Methods []struct {
			Method
			Result struct {
				Schema struct {
					Properties map[string]any `json:"properties"`
				} `json:"schema"`
			} `json:"result"`
		} `json:"methods"`
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		return nil, err
	}
	if len(source.Methods) != len(reviewed) {
		return nil, fmt.Errorf("unsupported %s contract", what)
	}
	schemas := map[string]json.RawMessage{}
	for _, m := range source.Methods {
		want, ok := reviewed[m.Name]
		if !ok || m.Audience != "public" || m.Scope != want.scope {
			return nil, fmt.Errorf("%s contract drift: %s", what, m.Name)
		}
		if !slices.Equal(slices.Sorted(maps.Keys(m.Result.Schema.Properties)), want.result) {
			return nil, fmt.Errorf("%s result drift: %s", what, m.Name)
		}
		properties, required, names := map[string]any{}, []string{}, []string{}
		for _, p := range m.Params {
			names = append(names, p.Name)
			if p.Name == "accId" {
				continue
			}
			schema := compact(withoutExtensions(p.Schema), 0).(map[string]any)
			boundArray(schema, validationRules(p.Schema))
			properties[p.Name] = schema
			if p.Required {
				required = append(required, p.Name)
			}
		}
		if slices.Sort(names); !slices.Equal(names, want.params) {
			return nil, fmt.Errorf("%s parameter drift: %s", what, m.Name)
		}
		s, err := json.Marshal(map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false})
		if err != nil {
			return nil, err
		}
		schemas[m.Name] = s
	}
	return schemas, nil
}

// boundArray copies an array param's validation rules into its schema: min=/max= before "dive"
// bound the array (minItems/maxItems), after it a string item (minLength/maxLength, oneof as enum).
func boundArray(schema map[string]any, rules []string) {
	if schema["type"] != "array" {
		return
	}
	item, _ := schema["items"].(map[string]any)
	dived := false
	for _, r := range rules {
		if r == "dive" {
			dived = true
			continue
		}
		key, value, ok := strings.Cut(r, "=")
		if !ok {
			continue
		}
		if dived && item != nil && item["type"] == "string" && key == "oneof" {
			item["enum"] = strings.Fields(value)
			continue
		}
		n, err := strconv.Atoi(value)
		if err != nil {
			continue
		}
		switch {
		case !dived && key == "min":
			schema["minItems"] = n
		case !dived && key == "max":
			schema["maxItems"] = n
		case dived && item != nil && item["type"] == "string" && key == "min":
			item["minLength"] = n
		case dived && item != nil && item["type"] == "string" && key == "max":
			item["maxLength"] = n
		}
	}
}

// ResourcesInputSchema is the tool input schema of one pinned Smart Form resources method.
func ResourcesInputSchema(method string) (json.RawMessage, error) {
	resourcesOnce.Do(loadResources)
	if resourcesErr != nil {
		return nil, resourcesErr
	}
	s, ok := resourcesSchemas[method]
	if !ok {
		return nil, fmt.Errorf("smart form resources method %s is not pinned", method)
	}
	return s, nil
}
