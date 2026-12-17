package contracts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"testing"
)

// smartFormsSource is smartforms-source.json: the projection's pin, and the sim-api baseline its
// environments' integrations come from.
type smartFormsSource struct {
	Digest       string `json:"projectionSha256"`
	Methods      int    `json:"methods"`
	Integrations struct {
		Source   string   `json:"source"`
		Revision string   `json:"revision"`
		Document string   `json:"documentSha256"`
		Methods  []string `json:"methods"`
	} `json:"integrations"`
	ReleaseArchive struct {
		Source   string   `json:"source"`
		Revision string   `json:"revision"`
		Document string   `json:"documentSha256"`
		Methods  []string `json:"methods"`
	} `json:"releaseArchive"`
}

func readSmartFormsSource(t *testing.T) smartFormsSource {
	t.Helper()
	raw, err := os.ReadFile("smartforms-source.json")
	if err != nil {
		t.Fatal(err)
	}
	var source smartFormsSource
	if err = json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	return source
}

var (
	gitRevision = regexp.MustCompile(`^[0-9a-f]{40}$`)
	sha256Hex   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// The projection matches its pin, and the integrations record names a sim-api revision, the hash of
// the baseline document there and only methods the projection has.
func TestSmartFormsSourcePin(t *testing.T) {
	source := readSmartFormsSource(t)
	var document Document
	if err := json.Unmarshal(SmartForms, &document); err != nil {
		t.Fatal(err)
	}
	if source.Digest != fmt.Sprintf("%x", sha256.Sum256(SmartForms)) || source.Methods != len(document.Methods) {
		t.Fatal("smart forms contract source pin drift")
	}
	integrations := source.Integrations
	if integrations.Source == "" || !gitRevision.MatchString(integrations.Revision) || !sha256Hex.MatchString(integrations.Document) || len(integrations.Methods) == 0 {
		t.Fatalf("smart forms integrations source names no sim-api revision and document hash: %+v", integrations)
	}
	names := map[string]bool{}
	for _, m := range document.Methods {
		names[m.Name] = true
	}
	for _, name := range integrations.Methods {
		if !names[name] {
			t.Fatalf("smart forms integrations source names %s, which the projection does not have", name)
		}
	}
}

// The results the integrations record names carry each environment's integrations, keyed by
// provider and credentials included, under one schema. Which providers there are is the backend's
// to extend: none is named here.
func TestSmartFormsEnvironmentResultsCarryIntegrations(t *testing.T) {
	want := map[string]bool{}
	for _, name := range readSmartFormsSource(t).Integrations.Methods {
		want[name] = true
	}
	// The record may grow, never drop the results the Smart Forms tools read environments from.
	for _, name := range []string{"application/create", "application/env/list"} {
		if !want[name] {
			t.Fatalf("smart forms integrations source no longer names %s", name)
		}
	}
	var document struct {
		Methods []struct {
			Name   string `json:"name"`
			Result struct {
				Schema struct {
					Properties struct {
						Envs struct {
							Items struct {
								Properties struct {
									Integrations json.RawMessage `json:"integrations"`
								} `json:"properties"`
							} `json:"items"`
						} `json:"envs"`
					} `json:"properties"`
				} `json:"schema"`
			} `json:"result"`
		} `json:"methods"`
	}
	if err := json.Unmarshal(SmartForms, &document); err != nil {
		t.Fatal(err)
	}
	schemas := map[string]any{}
	for _, m := range document.Methods {
		if !want[m.Name] {
			continue
		}
		var schema struct {
			Type       string `json:"type"`
			Properties map[string]struct {
				Type string `json:"type"`
			} `json:"properties"`
		}
		var whole any
		if json.Unmarshal(m.Result.Schema.Properties.Envs.Items.Properties.Integrations, &schema) != nil || schema.Type != "object" || len(schema.Properties) == 0 {
			t.Fatalf("%s: envs[].integrations is not an object of providers", m.Name)
		}
		for provider, p := range schema.Properties {
			if p.Type != "object" {
				t.Fatalf("%s: integrations.%s is not an object", m.Name, provider)
			}
		}
		_ = json.Unmarshal(m.Result.Schema.Properties.Envs.Items.Properties.Integrations, &whole)
		schemas[m.Name] = whole
	}
	if len(want) == 0 || len(schemas) != len(want) {
		t.Fatalf("envs[].integrations must be pinned in every result the source names: %d of %d found", len(schemas), len(want))
	}
	var pinned any
	for name, schema := range schemas {
		if pinned == nil {
			pinned = schema
		} else if !reflect.DeepEqual(pinned, schema) {
			t.Fatalf("%s: envs[].integrations differs from the other results'", name)
		}
	}
}

// release/create takes a title and a description, and it and release/get report the release's
// archive, from the baseline the releaseArchive record names; the receipt params stay pinned.
func TestSmartFormsReleaseArchivePin(t *testing.T) {
	record := readSmartFormsSource(t).ReleaseArchive
	if record.Source == "" || !gitRevision.MatchString(record.Revision) || !sha256Hex.MatchString(record.Document) ||
		fmt.Sprint(record.Methods) != "[release/create release/get]" {
		t.Fatalf("release archive record: %+v", record)
	}
	var document struct {
		Methods []struct {
			Name   string `json:"name"`
			Params []struct {
				Name string `json:"name"`
			} `json:"params"`
			Result struct {
				Schema struct {
					Properties map[string]struct {
						Properties map[string]json.RawMessage `json:"properties"`
					} `json:"properties"`
				} `json:"schema"`
			} `json:"result"`
		} `json:"methods"`
	}
	if err := json.Unmarshal(SmartForms, &document); err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, m := range document.Methods {
		if m.Name != "release/create" && m.Name != "release/get" {
			continue
		}
		found++
		if fmt.Sprint(len(m.Result.Schema.Properties["archive"].Properties)) != "5" || m.Result.Schema.Properties["archive"].Properties["state"] == nil {
			t.Errorf("%s result has no archive {state, taskId, size, error, archiveReleaseId}", m.Name)
		}
		if m.Name != "release/create" {
			continue
		}
		params := map[string]bool{}
		for _, p := range m.Params {
			params[p.Name] = true
		}
		for _, name := range []string{"title", "description", "operationId", "expectedSourceEnvironmentHash", "expectedTargetEnvironmentHash"} {
			if !params[name] {
				t.Errorf("release/create lost param %s", name)
			}
		}
	}
	if found != 2 {
		t.Fatalf("found %d of release/create and release/get", found)
	}
}
