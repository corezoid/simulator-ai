package mcpserver

import (
	"context"
	"time"

	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// shareInput is what the graph share tools take: the root, the grantee and the privileges a share
// of a graph carries (sign, ds and execute never cascade, so they are not offered).
const shareInput = `"rootId":{"type":"string","minLength":1,"maxLength":255,"description":"A Graphs actor or a layer actor"},"userId":{"type":"integer","minimum":1,"description":"The grantee, from users_search"},"privs":{"type":"object","properties":{"view":{"type":"boolean"},"modify":{"type":"boolean"},"remove":{"type":"boolean"}},"additionalProperties":false},"allowGroup":{"type":"boolean","description":"true only after the user agreed to share with every member of a group"}`

// addConsoleShare registers the graph share forecast and its apply. They are console-full and the
// people group only: the plain console catalog has no room for them (see
// TestSmartFormSchemaBudgets).
func addConsoleShare(s *server.MCPServer, c *publicapi.Client) {
	addConsoleTool(s, mcp.WithOutputSchema[publicapi.GraphSharePlan](), "graph_share_plan", "Forecast sharing a graph with what is inside it; read-only. rootId: a Graphs actor (its layers and the actors placed on them) or one layer; userId: the grantee (a group only with allowGroup true); privs: view, modify, remove. sim-api copies a share of such a root onto its layers and placed actors in the background and e-mails the owner of every changed actor somebody else owns (\"Access changed\"; isNotify does not switch that off). Returns layers, nodeCount, wouldChange and alreadyShared, ownerEmails per owner (an upper bound: what cannot be read counts as somebody else's change), notCovered (actors you may not view, layers or graphs placed as nodes) and neverCovered, parentGraphs of a layer root (the grantee needs view there to open the layer), incomplete, refusal (why this share should not be made; by default any owner e-mail, which only the operator's SIMULATOR_AI_SHARE_EMAILS=ask allows) and a confirmToken valid 10 minutes for this forecast. At most 2000 objects.",
		`{"type":"object","properties":{`+shareInput+`},"required":["rootId","userId","privs"],"additionalProperties":false}`, false, c.PlanGraphShare)
	addConsoleTool(s, mcp.WithOutputSchema[publicapi.GraphShareApplied](), "graph_share_apply", "Share a graph or a layer with what is inside it, as graph_share_plan forecast it: the same arguments and that plan's confirmToken. It plans again and writes only when the forecast is still the one shown; otherwise applied is false, refusal says why and plan is a fresh forecast. With no owner e-mail expected it shares. With any it refuses by default, naming the numbers: this server does not send such e-mails, and the share is for a person to make in the Simulator UI. Only where the operator set SIMULATOR_AI_SHARE_EMAILS=ask, the user is asked by the client to confirm the e-mails (they cannot be switched off) and the share is made only on their yes and an unchanged forecast; a client that cannot ask (the hosted AI Console among them) gets a refusal with the numbers, and the share is then for a person to make in the Simulator UI. No argument bypasses that; do not fall back to access_rules_save, which sends the same e-mails. Also refused: a group without allowGroup, an unread part of the graph, a root you may not modify, a share that would lower what the grantee holds. One access_rule/actor/share on the root (quiet, recursive), never retried; for a layer root also a view rule on its graph, without a cascade. Then coverage is read back for up to 20 s: the cascade runs in the background, so timedOut means read it later with graph_share_plan, never send again.",
		`{"type":"object","properties":{`+shareInput+`,"confirmToken":{"type":"string","maxLength":128,"description":"From graph_share_plan with the same arguments"}},"required":["rootId","userId","privs","confirmToken"],"additionalProperties":false}`, true,
		func(ctx context.Context, in publicapi.GraphShareApplyInput) (publicapi.GraphShareApplied, error) {
			return c.ApplyGraphShare(ctx, in, shareAsker(s))
		})
}

// shareAskWait bounds how long a confirmation waits for the person: 45 s, as login waits, under
// the 60 s tool-call timeout of common MCP clients, so the answer still belongs to a call that is
// waiting for it. Tests shorten it.
var shareAskWait = 45 * time.Second

// shareAsker asks the person at the client through MCP elicitation: one checkbox. Unasked when the
// client did not declare the capability or the request failed (mcp-go also refuses a
// server-initiated request to a client on the multi round-trip protocol); timed out when no answer
// came within shareAskWait, after which a late answer reaches nobody; accepted only on an explicit
// accept with the box ticked. Nothing the model sends reaches this answer.
func shareAsker(s *server.MCPServer) publicapi.ShareAsk {
	return func(ctx context.Context, prompt string) publicapi.ShareAnswer {
		session, ok := server.ClientSessionFromContext(ctx).(server.SessionWithClientInfo)
		if !ok || session.GetClientCapabilities().Elicitation == nil {
			return publicapi.ShareUnasked
		}
		ctx, cancel := context.WithTimeout(ctx, shareAskWait)
		defer cancel()
		answer, err := s.RequestElicitation(ctx, mcp.ElicitationRequest{Params: mcp.ElicitationParams{Message: prompt, RequestedSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{"shareAndSendEmails": map[string]any{"type": "boolean", "title": "Share and send these e-mails",
				"description": "Tick to confirm. Unticked, declined or cancelled changes nothing.", "default": false}},
			"required": []string{"shareAndSendEmails"},
		}}})
		if ctx.Err() != nil {
			return publicapi.ShareTimedOut
		}
		if err != nil || answer == nil {
			return publicapi.ShareUnasked
		}
		content, _ := answer.Content.(map[string]any)
		if yes, _ := content["shareAndSendEmails"].(bool); answer.Action == mcp.ElicitationResponseActionAccept && yes {
			return publicapi.ShareAccepted
		}
		return publicapi.ShareDeclined
	}
}
