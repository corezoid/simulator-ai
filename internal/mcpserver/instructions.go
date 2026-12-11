package mcpserver

import (
	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/mark3labs/mcp-go/server"
)

// The server's MCP instructions: what a graph is and that its edges are drawn by default. The
// simulator-ai-graph skill holds the detailed rule. The hosted AI Console relay answers initialize
// itself and does not pass these on; there the guide skill it loads carries the rule.
const (
	graphDefinition = "A graph is actors (nodes) and the edges between them, placed on a layer; nodes without edges are a list, not a graph. A Graphs actor is only the folder of its layers."
	graphLinkRule   = "When you put related actors on a layer, create and place the edges between them too, unless the user asks otherwise or an actor-typed field already draws that edge. Edges stay in the workspace and a hierarchy edge allows one parent: ask when the relationship is not stated. Details: the simulator-ai-graph skill."
)

// instructionsFor is the profile's instructions: the rule where edges can be created (console,
// console-full, graph-create), the definition alone in graph-read, nothing elsewhere.
func instructionsFor(c *publicapi.Client) string {
	switch {
	case c.ConsoleEnabled() || c.GraphCreatesEnabled():
		return graphDefinition + " " + graphLinkRule
	case c.GraphReadsEnabled() && !c.LayerStatsActorBound():
		return graphDefinition
	}
	return ""
}

// setInstructions gives the server its profile's instructions; a profile without any sends none.
func setInstructions(s *server.MCPServer, c *publicapi.Client) {
	if text := instructionsFor(c); text != "" {
		server.WithInstructions(text)(s)
	}
}
