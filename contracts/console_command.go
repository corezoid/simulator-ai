package contracts

import (
	_ "embed"
	"encoding/json"
	"errors"
	"maps"
	"slices"
)

// ConsoleCommandSource is the generated projection of the reviewed public ai/console/command
// descriptor; console-command-source.json pins the sim-api revision it was projected from.
//
//go:embed console-command-openrpc.json
var ConsoleCommandSource []byte

// consoleCommandParams is the exact ai/console/command param set this tool was reviewed against;
// accId is host-owned, the rest are the tool's arguments under their backend names.
var consoleCommandParams = []string{"accId", "command", "parentActorId", "userId"}

// consoleCommandResult is the exact result field set; the first four are always present.
var consoleCommandResult = []string{"command", "commandId", "dialogId", "openTabs", "pending", "userId"}

// ConsoleCommands is the closed command set of ai/console/command this plugin teaches. The method is
// built to grow: a new verb is a re-pin that reviews its parameters, not a silent pass-through.
var ConsoleCommands = []string{"open", "close"}

// ConsoleCommandSchemas are the ai_console_command input and output schemas, derived from the
// projection after checking it is the reviewed contract.
func ConsoleCommandSchemas() (json.RawMessage, json.RawMessage, error) {
	var source struct {
		Methods []struct {
			Method
			Result struct {
				Schema map[string]any `json:"schema"`
			} `json:"result"`
		} `json:"methods"`
	}
	if err := json.Unmarshal(ConsoleCommandSource, &source); err != nil {
		return nil, nil, err
	}
	if len(source.Methods) != 1 {
		return nil, nil, errors.New("unsupported console command contract")
	}
	m := source.Methods[0]
	// management: an open creates the person's dialog Event and may grant the caller view on it.
	if m.Name != "ai/console/command" || m.Audience != "public" || m.Scope != "actors.management" {
		return nil, nil, errors.New("console command contract drift")
	}
	params := map[string]map[string]any{}
	for _, p := range m.Params {
		if p.Required != (p.Name != "userId") {
			return nil, nil, errors.New("console command required parameter drift")
		}
		params[p.Name] = withoutExtensions(p.Schema).(map[string]any)
	}
	if !slices.Equal(slices.Sorted(maps.Keys(params)), consoleCommandParams) {
		return nil, nil, errors.New("console command parameter drift")
	}
	command := params["command"]
	if enum, _ := command["enum"].([]any); !slices.Equal(enum, []any{ConsoleCommands[0], ConsoleCommands[1]}) {
		return nil, nil, errors.New("console command verb drift")
	}
	if user := params["userId"]; user["type"] != "integer" || user["minimum"] != float64(1) {
		return nil, nil, errors.New("console command userId drift")
	}
	page := params["parentActorId"]
	page["maxLength"] = 255
	input, err := json.Marshal(map[string]any{"type": "object", "additionalProperties": false,
		"required":   []string{"parentActorId", "command"},
		"properties": map[string]any{"parentActorId": page, "command": command, "userId": params["userId"]}})
	if err != nil {
		return nil, nil, err
	}
	output := withoutExtensions(m.Result.Schema).(map[string]any)
	props, _ := output["properties"].(map[string]any)
	if output["type"] != "object" || !slices.Equal(slices.Sorted(maps.Keys(props)), consoleCommandResult) {
		return nil, nil, errors.New("console command result drift")
	}
	output["required"] = []string{"commandId", "command", "userId", "pending"}
	raw, err := json.Marshal(output)
	return input, raw, err
}
