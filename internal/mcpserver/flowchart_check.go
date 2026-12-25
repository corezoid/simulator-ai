package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// maxFlowchartCheckInput: the approved items are a part of a list that is itself at most 40 KiB.
const maxFlowchartCheckInput = 64 << 10

const flowchartCheckDescription = "Check the flowcharts of a WHOLE layer against the rules of flowcharts, in one call, with the steps that fix each broken rule. " +
	"Use it instead of judging Start/End, dead ends, unreachable blocks, loops, branches and labels yourself: it is exact and repeatable. Three uses. " +
	"(1) layerId: kindResult with the broken rules. " +
	"(2) with suggestions — your own improvements: each that fits joins kindResult.items with ready steps (id s<its place>); dropped tells why another did not: " +
	"stale (a block or link it names is not there, stands twice, or cannot be changed so), duplicate (the list has the same steps), breaks (the flowchart would get an error it does not have), " +
	"invalid (unknown kind or a missing field). kindResult is complete and at most 40 KB: pass it on UNCHANGED, never retyped, shortened or merged with another. " +
	"(3) with approved [{id, steps}] as kindResult gave them, before the first write: holds: false — write nothing; conflicts are the pairs that undo each other, newIssues the errors all of them together would leave " +
	"(layer.empty: no flowchart); stale items no longer fit the layer or are done already and are left out, the rest was judged without them; with neither, nothing is left to apply. " +
	"actorIds narrows any of them to the flowcharts those blocks belong to (one block of each is enough). Blocks in steps are actor ids, a new block its key; laId is the placement. " +
	"items: conflictsWith — not to be approved together; steps [] — no automatic fix. counts.leftOut — items that did not fit by size. partial: true — some block is closed to the caller or the layer " +
	"is over 20000 placements: no steps, nothing may be fixed. " +
	"Suggestion kinds: merge {keep, drops, title, description?}, rename {actor, title, description?}, remove {actor}, retype {actor, role}, redirect {from, to, newTo}, insert {from, to, title, role}, " +
	"rework {steps: 1-16 of {op: link|unlink|label|rename|remove, …}, all or none}; each with id, headline (required), why, changesBehaviour; role: process, decision, io, start, call. Arguments at most 64 KB. Read-only; layer View, actors.readonly, and forms.readonly for the titles of the workspace's own blocks."

// Written by hand: the reflected schemas would carry every step twice. A suggestion's fields are in
// the description only: the server refuses a whole call for one value the schema does not take, and a
// suggestion that is not understood is to be dropped alone.
const (
	flowchartCheckInput = `{"type":"object","properties":{"layerId":{"type":"string","minLength":1,"maxLength":255},` +
		`"actorIds":{"type":"array","maxItems":50,"items":{"type":"string"}},` +
		`"suggestions":{"type":"array","maxItems":20,"items":{"type":"object"}},` +
		`"approved":{"type":"array","maxItems":200,"items":{"type":"object","properties":{"id":{"type":"string"},"steps":{"type":"array","minItems":1,"items":{"type":"object","properties":{"op":{"type":"string"}},"required":["op"]}}},"required":["id","steps"],"additionalProperties":false}}},` +
		`"required":["layerId"],"additionalProperties":false}`
	flowchartCheckOutput = `{"type":"object","properties":{"kindResult":{"type":"object","properties":{"version":{"type":"integer"},"counts":{"type":"object"},"partial":{"type":"boolean"},` +
		`"starts":{"type":"array","items":{"type":"integer"}},"ends":{"type":"array","items":{"type":"integer"}},"skipLinks":{"type":"array","items":{"type":"integer"}},` +
		`"items":{"type":"array","items":{"type":"object"}}}},"dropped":{"type":"array","items":{"type":"object","properties":{"id":{"type":"string"},"reason":{"type":"string"}}}},` +
		`"holds":{"type":"boolean"},"partial":{"type":"boolean"},"stale":{"type":"array","items":{"type":"string"}},"conflicts":{"type":"array","items":{"type":"array","items":{"type":"string"}}},"newIssues":{"type":"array","items":{"type":"object"}}}}`
)

// addFlowchartCheck registers flowchart_check.
func addFlowchartCheck(s *server.MCPServer, c *publicapi.Client) {
	s.AddTool(mcp.NewTool("flowchart_check", mcp.WithDescription(flowchartCheckDescription), mcp.WithRawInputSchema(json.RawMessage(flowchartCheckInput)),
		mcp.WithRawOutputSchema(json.RawMessage(flowchartCheckOutput)), mcp.WithReadOnlyHintAnnotation(true), mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true)), func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		in, err := decodeLimit[publicapi.FlowchartCheckInput](r, maxFlowchartCheckInput)
		if err != nil {
			return failure(err), nil
		}
		v, err := c.CheckFlowchart(ctx, in)
		return result(v, err), nil
	})
}
