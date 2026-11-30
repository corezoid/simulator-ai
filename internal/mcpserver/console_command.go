package mcpserver

import (
	"context"

	"github.com/corezoid/simulator-ai/contracts"
	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const consoleCommandDescription = "Drive a person's AI Console on one page from outside (\"open the AI console for N on this layer\", " +
	"\"show N a form in the console\"): parentActorId is the page, a layer (the Graph Editor's console) or a Smart Form (its main " +
	"menu's console); userId the person (users_search), by default you. Another person's console only with an API key or as the " +
	"workspace owner (accessDenied otherwise: a member drives only their own); an API key has no console and must name userId. " +
	"command open opens the console on the person's own dialog under the page and returns dialogId: the same id on every call while " +
	"that dialog is open, so a repeated open never makes a second console. Put messages and forms into it with reaction_create " +
	"{rootActorId: dialogId}; you are given view on the dialog for that, nothing more. command close closes the console on the page. " +
	"Only the person's tabs that show the page react. A layer answers openTabs (their tabs on it now); with none the open is pending " +
	"and applies when they open the layer, while the dialog lasts (a later close takes it back). A Smart Form reports no tabs: only " +
	"tabs open at the time get it. Needs view on the page (a Smart Form by its visibility); a userId that is not an active member " +
	"who can open the page gets one accessDenied, whatever the reason; notAvailable: the workspace has the AI Console off. Skill " +
	"simulator-ai-chat."

// addConsoleCommand registers ai_console_command over public ai/console/command (console-full,
// people group): an external agent or a backend opening a person's console, not a run's own. sim-api
// lets only an API key, the system user or the workspace owner drive another person's console.
func addConsoleCommand(s *server.MCPServer, c *publicapi.Client) {
	input, output, err := contracts.ConsoleCommandSchemas()
	if err != nil {
		panic(err)
	}
	// A write (an open may create the person's dialog and share it with you), not destructive: close
	// only hides the console. The same command twice leaves the console as one call did.
	t := mcp.NewTool("ai_console_command", mcp.WithDescription(consoleCommandDescription), mcp.WithRawInputSchema(input),
		mcp.WithRawOutputSchema(output), mcp.WithReadOnlyHintAnnotation(false), mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true))
	s.AddTool(t, func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		in, err := decode[publicapi.ConsoleCommandInput](r)
		if err != nil {
			return failure(err), nil
		}
		v, err := c.SendConsoleCommand(ctx, in)
		return result(v, err), nil
	})
}
