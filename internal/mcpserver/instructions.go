package mcpserver

import (
	"github.com/corezoid/simulator-ai/internal/publicapi"
)

// The server's MCP instructions: what a graph is and that its edges are drawn by default. The
// simulator-ai-graph skill holds the detailed rule. The hosted AI Console relay answers initialize
// itself and does not pass these on; there the guide skill it loads carries the rule.
const (
	graphDefinition = "A graph on a layer is its actors (nodes) and the edges between them, both placed there; nodes without edges are a list, not a graph. A Graphs actor is only the folder of its layers."
	graphLinkRule   = "Create and place the edges of actors you put on a layer where the user states their relationships or the content makes them plain (steps of a process, a parent and its parts), unless the user asks otherwise; an actor-typed field already made its edge: name the pair in the field's direction as usual (edge_create and graph_build edges return that edge) and place it, never a second one; ask when a relationship is unclear. Details: the simulator-ai-graph skill."
)

// instructionsFor is the profile's instructions: the rule where edges can be created (console,
// console-full, graph-create), the definition alone in graph-read, nothing elsewhere (an empty
// string sends no instructions member).
func instructionsFor(c *publicapi.Client) string {
	switch {
	case c.ConsoleEnabled() || c.GraphCreatesEnabled():
		return graphDefinition + " " + graphLinkRule
	case c.GraphReadsEnabled() && !c.LayerStatsActorBound():
		return graphDefinition
	}
	return ""
}
