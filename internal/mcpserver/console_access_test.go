package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
)

// access_rules_save takes a boolean dryRun in both console profiles (CE-16522).
func TestAccessRulesSaveTakesDryRun(t *testing.T) {
	for _, profile := range []string{"console", "console-full"} {
		tool, ok := consoleTools(t, profile).ListTools()["access_rules_save"]
		if !ok {
			t.Fatalf("%s has no access_rules_save", profile)
		}
		b, _ := json.Marshal(tool.Tool)
		if !strings.Contains(string(b), `"dryRun":{"type":"boolean"}`) {
			t.Errorf("%s access_rules_save: %s", profile, b)
		}
	}
}
