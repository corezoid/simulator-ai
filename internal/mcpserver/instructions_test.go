package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/internal/publicapi"
)

// maxInstructionBytes bounds the instructions: a host puts them into every session's context.
const maxInstructionBytes = 900

// initializeInstructions is the instructions member of the profile's initialize result.
func initializeInstructions(t *testing.T, cfg publicapi.Config) string {
	t.Helper()
	cfg.Origin, cfg.Workspace = "http://127.0.0.1:1", "ws"
	c, err := publicapi.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(New(c).HandleMessage(context.Background(), json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`)))
	if err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Result struct {
			ServerInfo   map[string]any `json:"serverInfo"`
			Instructions *string        `json:"instructions"`
		} `json:"result"`
	}
	if err = json.Unmarshal(raw, &reply); err != nil || reply.Result.ServerInfo == nil {
		t.Fatal(string(raw), err)
	}
	if reply.Result.Instructions == nil {
		return ""
	}
	if *reply.Result.Instructions == "" {
		t.Error("initialize sends empty instructions")
	}
	return *reply.Result.Instructions
}

// The rule to link reaches the profiles that create edges, the definition alone graph-read, and
// every other profile no instructions at all.
func TestInstructionsByProfile(t *testing.T) {
	full := graphDefinition + " " + graphLinkRule
	if len(full) > maxInstructionBytes {
		t.Errorf("instructions are %d bytes, over %d", len(full), maxInstructionBytes)
	}
	key, token := "fixture", strings.Repeat("A", 43)
	for _, tc := range []struct {
		name string
		cfg  publicapi.Config
		want string
	}{
		{"console", publicapi.Config{Profile: "console", Authorization: "Bearer user"}, full},
		{"console-full", publicapi.Config{Profile: "console-full", Authorization: "Bearer user"}, full},
		{"graph-create", publicapi.Config{Profile: "graph-create", APIKey: key}, full},
		{"graph-read", publicapi.Config{Profile: "graph-read", APIKey: key}, graphDefinition},
		{"graph-read actor-bound", publicapi.Config{Profile: "graph-read", APIKey: key, ActorID: "layer"}, ""},
		{"default", publicapi.Config{APIKey: key}, ""},
		{"read", publicapi.Config{Profile: "read", APIKey: key}, ""},
		{"delegated-read", publicapi.Config{Profile: "delegated-read", DelegatedToken: token}, ""},
		{"reactions-read", publicapi.Config{Profile: "reactions-read", APIKey: key}, ""},
		{"reactions-read actor-bound", publicapi.Config{Profile: "reactions-read", APIKey: key, ActorID: "actor"}, ""},
		{"smart-forms", publicapi.Config{Profile: "smart-forms", APIKey: key}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := initializeInstructions(t, tc.cfg); got != tc.want {
				t.Errorf("instructions %q, want %q", got, tc.want)
			}
		})
	}
}
