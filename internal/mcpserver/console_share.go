package mcpserver

import (
	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// shareInput is what the graph share tools take: the root, the grantee and the privileges a share
// of a graph carries (sign, ds and execute never cascade, so they are not offered).
const shareInput = `"rootId":{"type":"string","minLength":1,"maxLength":255,"description":"A Graphs actor or a layer actor"},"userId":{"type":"integer","minimum":1,"description":"The grantee, from users_search"},"privs":{"type":"object","properties":{"view":{"type":"boolean"},"modify":{"type":"boolean"},"remove":{"type":"boolean"}},"additionalProperties":false},"allowGroup":{"type":"boolean","description":"true only after the user agreed to share with every member of a group"}`

// addConsoleShare registers the graph share forecast. It is console-full and the people group
// only: the plain console catalog has no room for it (see TestSmartFormSchemaBudgets).
func addConsoleShare(s *server.MCPServer, c *publicapi.Client) {
	addConsoleTool(s, mcp.WithOutputSchema[publicapi.GraphSharePlan](), "graph_share_plan", "Forecast sharing a graph with what is inside it; read-only. rootId: a Graphs actor (its layers and the actors placed on them) or one layer; userId: the grantee (a group only with allowGroup true); privs: view, modify, remove. sim-api copies a share of such a root onto its layers and placed actors in the background and e-mails the owner of every changed actor somebody else owns (\"Access changed\"; isNotify does not switch that off). Returns layers, nodeCount, wouldChange and alreadyShared, ownerEmails per owner (an upper bound: what cannot be read counts as somebody else's change), notCovered (actors you may not view, layers or graphs placed as nodes) and neverCovered, parentGraphs of a layer root (the grantee needs view there to open the layer), incomplete, refusal (why this share should not be made; by default any owner e-mail, which only the operator's SIMULATOR_AI_SHARE_EMAILS=ask allows) and a confirmToken valid 10 minutes for this forecast. At most 2000 objects.",
		`{"type":"object","properties":{`+shareInput+`},"required":["rootId","userId","privs"],"additionalProperties":false}`, false, c.PlanGraphShare)
}
