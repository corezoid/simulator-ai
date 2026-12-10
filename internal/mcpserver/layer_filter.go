package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/corezoid/simulator-ai/contracts"
	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const histogramDescription = "How the actors of a WHOLE layer spread, in one call — the answer to \"what is on this layer, how does it split\" " +
	"without paging placements. facets (1-16): form (account template; values carry the title), status (verified/pending/rejected/none, always all four), " +
	"created / changed (actor dates), placed (put on the layer), field (formId + fieldId of a form field). Date facets and number fields come " +
	"as dense buckets [from, to) with min/max/median (dates in unix seconds; step day/week/month/year, auto by default, on timeZoneOffset minutes, " +
	"JavaScript sign: Kyiv summer -180; an explicit day/week/month over 400 bars is refused, auto or year always answers); number fields aim at " +
	"buckets bars (default 20); other facets as values — form and option values most actors first, status/check/text in their fixed order " +
	"(at most 50, moreValues counts the rest). A field's class comes from the " +
	"form: number, date, values (select/multiSelect/radio), check (true/false), text (filled/empty); a label/button/link/image or password field is " +
	"invalid. total and every count are the WHOLE layer: filter never narrows them, it only drives the matched numbers. filter: forms, statuses, " +
	"created/changed/placed {from, to}, fields (up to 8 conditions, as layer_filter_match). total = actors the caller may see (an actor placed twice " +
	"counts once; holes, text, images, drawings, State and flowchart nodes — placements with a blockId — do not count, so a flowchart layer reads " +
	"as empty: use layer_digest / layer_stats_get there); matched = those passing the whole " +
	"filter; each facet's matched applies every condition EXCEPT its own (crossfilter: what choosing there would give). Hidden actors are neither " +
	"counted nor matched. Arguments at most 32 KB. Read-only; layer View and actors.readonly. Skill simulator-ai-graph, Layer analysis."

const matchDescription = "Which actor placements (laId) of a layer pass up to 8 conditions on form fields, ANDed: range {min, max} as [min, max) " +
	"on a number or date field (dates in unix seconds), values [1-100 option values; a checkbox takes \"true\"/\"false\"], filled true|false on any field. " +
	"A condition names its template (formId): an actor of another template never passes. mode says which side laIds is — the shorter: pass " +
	"(these pass, every other actor placement fails) or fail (these fail, every other passes); count is that side's size. laIds holds at most 500: " +
	"truncated means more, and then a placement not listed may be on either side. maxLaId is the newest placement the answer decided: one with a " +
	"greater laId was placed later and is on neither side. An actor placed twice has two laIds. A placement the caller may not see FAILS (it is on the fail side, not left out); " +
	"decoration (holes, text, images, drawings, flowchart nodes) is in neither side. Arguments at most 32 KB. Read the placements with layer_placements_list; for how many ACTORS pass use " +
	"layer_histogram_get matched. A layer too large for one skeleton read is refused. Read-only; layer View and actors.readonly."

const timelineDescription = "What LEFT a layer and when: the actor and edge placements removed from it, each as an interval addedAt → removedAt " +
	"(unix seconds), the most recently removed first. Placements still on the layer are not here (layer_placements_list / layer_edges_list); an " +
	"actor placed and removed twice has two intervals. from/to keep the intervals overlapping [from, to): removed after from, added before to. " +
	"addedAt is absent when the placement predates the history journal; title, formId and an edge's sourceId/targetId are as the journal recorded " +
	"them; a title is empty when not recorded or withheld (the actor still exists and the caller may not see it). State/FlowchartBlock actors and " +
	"edges with an unknown end are left out. limit (default 100, at most 500) bounds the rows of each kind; actorCount/edgeCount are the intervals " +
	"the backend returned (it keeps the newest 20000 of each) and truncated says rows were left out. Read-only; layer View and actors.readonly."

// The output schemas are written by hand: the reflected ones carry every nested type in full.
const (
	histogramOutput = `{"type":"object","properties":{"layerId":{"type":"string"},"total":{"type":"integer"},"matched":{"type":"integer"},"facets":{"type":"array","items":{"type":"object","properties":{"facet":{"type":"string"},"formId":{"type":"integer"},"fieldId":{"type":"string"},"class":{"type":"string"},"step":{"type":"string"},"count":{"type":"integer"},"min":{"type":"number"},"max":{"type":"number"},"median":{"type":"number"},"buckets":{"type":"array","items":{"type":"object"}},"values":{"type":"array","items":{"type":"object"}},"moreValues":{"type":"integer"}},"required":["facet","count"]}}},"required":["layerId","total","matched","facets"]}`
	matchOutput     = `{"type":"object","properties":{"layerId":{"type":"string"},"mode":{"type":"string","enum":["pass","fail"]},"count":{"type":"integer"},"laIds":{"type":"array","items":{"type":"integer"}},"truncated":{"type":"boolean"},"maxLaId":{"type":"integer"}},"required":["layerId","mode","count","laIds","truncated","maxLaId"]}`
	timelineOutput  = `{"type":"object","properties":{"layerId":{"type":"string"},"actorCount":{"type":"integer"},"edgeCount":{"type":"integer"},"actors":{"type":"array","items":{"type":"object","properties":{"actorId":{"type":"string"},"title":{"type":"string"},"formId":{"type":"integer"},"laId":{"type":"integer"},"addedAt":{"type":"integer"},"removedAt":{"type":"integer"}},"required":["actorId","removedAt"]}},"edges":{"type":"array","items":{"type":"object","properties":{"edgeId":{"type":"string"},"sourceId":{"type":"string"},"targetId":{"type":"string"},"laId":{"type":"integer"},"addedAt":{"type":"integer"},"removedAt":{"type":"integer"}},"required":["edgeId","sourceId","targetId","removedAt"]}},"truncated":{"type":"boolean"}},"required":["layerId","actorCount","edgeCount","actors","edges","truncated"]}`
)

// addLayerFilter registers the layer analysis reads wherever the collapse reads are.
func addLayerFilter(s *server.MCPServer, c *publicapi.Client) {
	histogram, match, timeline, err := contracts.LayerFilterSchemas()
	if err != nil {
		panic(err)
	}
	readOnly := []mcp.ToolOption{mcp.WithReadOnlyHintAnnotation(true), mcp.WithDestructiveHintAnnotation(false), mcp.WithIdempotentHintAnnotation(true)}
	s.AddTool(mcp.NewTool("layer_histogram_get", append([]mcp.ToolOption{mcp.WithDescription(histogramDescription), mcp.WithRawInputSchema(histogram),
		mcp.WithRawOutputSchema(json.RawMessage(histogramOutput))}, readOnly...)...), func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		in, err := decodeLimit[publicapi.LayerHistogramInput](r, 32<<10)
		if err != nil {
			return failure(err), nil
		}
		v, err := c.GetLayerHistogram(ctx, in)
		return result(v, err), nil
	})
	s.AddTool(mcp.NewTool("layer_filter_match", append([]mcp.ToolOption{mcp.WithDescription(matchDescription), mcp.WithRawInputSchema(match),
		mcp.WithRawOutputSchema(json.RawMessage(matchOutput))}, readOnly...)...), func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		in, err := decodeLimit[publicapi.LayerFilterMatchInput](r, 32<<10)
		if err != nil {
			return failure(err), nil
		}
		v, err := c.MatchLayerFilter(ctx, in)
		return result(v, err), nil
	})
	s.AddTool(mcp.NewTool("layer_timeline_get", append([]mcp.ToolOption{mcp.WithDescription(timelineDescription), mcp.WithRawInputSchema(timeline),
		mcp.WithRawOutputSchema(json.RawMessage(timelineOutput))}, readOnly...)...), func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		in, err := decodeLimit[publicapi.LayerTimelineInput](r, 4<<10)
		if err != nil {
			return failure(err), nil
		}
		v, err := c.GetLayerTimeline(ctx, in)
		return result(v, err), nil
	})
}
