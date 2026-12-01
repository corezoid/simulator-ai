package contracts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
)

func TestSmartFormsSourcePin(t *testing.T) {
	raw, err := os.ReadFile("smartforms-source.json")
	if err != nil {
		t.Fatal(err)
	}
	var source struct {
		Digest  string `json:"projectionSha256"`
		Methods int    `json:"methods"`
	}
	if err = json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	var document Document
	if err = json.Unmarshal(SmartForms, &document); err != nil {
		t.Fatal(err)
	}
	if source.Digest != fmt.Sprintf("%x", sha256.Sum256(SmartForms)) || source.Methods != len(document.Methods) {
		t.Fatal("smart forms contract source pin drift")
	}
}

// Both results carry each environment's integrations, keyed by provider and credentials included,
// under one schema. Which providers there are is the backend's to extend: none is named here.
func TestSmartFormsEnvironmentResultsCarryIntegrations(t *testing.T) {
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
		if m.Name != "application/create" && m.Name != "application/env/list" {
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
	if len(schemas) != 2 || !reflect.DeepEqual(schemas["application/create"], schemas["application/env/list"]) {
		t.Fatalf("envs[].integrations must be pinned, alike, in both results: %d found", len(schemas))
	}
}
