package publicapi

import (
	"context"
	"errors"
	"slices"

	"github.com/corezoid/simulator-ai/contracts"
)

// The AI Console's remote control (sim-api ai/console/command, CE-16273): a backend or an external
// agent names a person and a page (a layer or a Smart Form) and the person's console opens on that
// page, on their own dialog there, or closes. Messages and forms go into the console as reactions on
// the dialog the open answers; the caller is given view on it for that.

// ConsoleCommandInput is the ai_console_command tool input. UserID 0 is the caller.
type ConsoleCommandInput struct {
	ParentActorID string `json:"parentActorId"`
	Command       string `json:"command"`
	UserID        int64  `json:"userId,omitempty"`
}

type consoleCommandRequest struct {
	AccID string `json:"accId"`
	ConsoleCommandInput
}

// ConsoleCommandResult follows sim-api rpc_ai.aiConsoleCommandRes.
type ConsoleCommandResult struct {
	CommandID string `json:"commandId"`
	Command   string `json:"command"`
	UserID    int64  `json:"userId"`
	// DialogID (open) is the dialog Event the console shows: the same id while it stays open.
	DialogID string `json:"dialogId,omitempty"`
	// OpenTabs (a layer) counts the person's tabs that show it now; absent for a Smart Form.
	OpenTabs *int64 `json:"openTabs,omitempty"`
	// Pending: no tab of the person shows the layer; the open applies when they open it.
	Pending bool `json:"pending"`
}

// errConsoleCommandAPIKey: with an API key the caller is the API user, never a person with a console.
var errConsoleCommandAPIKey = errors.New("userId is required: an API key has no AI Console of its own " +
	"(name the person with userId; users_search gives it)")

// apiKeyCredential says the process calls as an API user (its own key, or a host-supplied ApiKey header).
func (c *Client) apiKeyCredential() bool { return c.collapseOwner() == "apiUser" }

// SendConsoleCommand opens or closes a person's AI Console on one page through public
// ai/console/command (actors.management; the caller needs the page, the person must be able to open
// it; another person's console only with an API key, the system user or the workspace owner). Access,
// the page kind and the AI Console switch are the backend's: its error says which.
func (c *Client) SendConsoleCommand(ctx context.Context, in ConsoleCommandInput) (ConsoleCommandResult, error) {
	if e := consoleOnly(c); e != nil {
		return ConsoleCommandResult{}, e
	}
	if !validID(in.ParentActorID) {
		return ConsoleCommandResult{}, errors.New("parentActorId required: the layer or Smart Form actor whose console it is")
	}
	if !slices.Contains(contracts.ConsoleCommands, in.Command) {
		return ConsoleCommandResult{}, errors.New("command must be open or close")
	}
	if in.UserID < 0 {
		return ConsoleCommandResult{}, errors.New("userId must be a positive user id")
	}
	if in.UserID == 0 && c.apiKeyCredential() {
		return ConsoleCommandResult{}, errConsoleCommandAPIKey
	}
	out, err := call[consoleCommandRequest, ConsoleCommandResult](ctx, c, "ai/console/command",
		consoleCommandRequest{AccID: c.workspace(), ConsoleCommandInput: in})
	if err != nil {
		return ConsoleCommandResult{}, err
	}
	if out.CommandID == "" || out.Command != in.Command || out.UserID < 1 || (in.UserID != 0 && out.UserID != in.UserID) {
		return ConsoleCommandResult{}, errors.New("invalid ai/console/command result: not the command sent")
	}
	if in.Command == "open" && out.DialogID == "" {
		return ConsoleCommandResult{}, errors.New("invalid ai/console/command result: open without its dialogId")
	}
	return out, nil
}
