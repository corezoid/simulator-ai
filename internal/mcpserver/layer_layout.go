package mcpserver

import (
	"encoding/json"

	"github.com/corezoid/simulator-ai/contracts"
	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const layerLayoutDescription = "Lay out a layer into one block per group, nothing overlapping. groupBy kind: form (the template), " +
	"status (verified, pending, rejected, none) or field (formId + key: one field of one template; only its actors move). " +
	"scope.laIds: only these placements; density compact (3x2 cells an actor) or comfortable (4x3); arrange keep (each block near its " +
	"actors) or rows (by group name). Plain actors and holes move; pinned, open, inside-a-State, pictures, text, shapes, drawings, " +
	"flowchart blocks and actors you cannot view stay (fixed). Default is a dry run, nothing moves: plan {planHash, total, moved, " +
	"fixed, groups [{key, label, count}]}. Show the user the groups, then call again with apply true and that planHash (required): exactly " +
	"that plan is written, or, if the layer changed since, nothing (conflict true with the fresh plan: review it, call again). " +
	"Applied: layoutId (layer_layout_revert undoes it for 24 h) and moved. Never on a flowchart layer; clusters by incoming " +
	"links: layer_compact. layoutBusy: another layout of the layer is being written, retry. Skill simulator-ai-graph, Edit."

const layerLayoutRevertDescription = "Undo a layer_layout within 24 hours: placements still where it put them go back, ones " +
	"moved or removed since stay (skipped). Returns restored, skipped and a new layoutId: layer_layout_revert with that one redoes " +
	"the layout (undo/redo). notFound: unknown, older than 24 hours or of another layer."

// The outputs are written by hand: a group rides in the model context whole (maxGroupBytes).
const (
	layerLayoutOutput = `{"type":"object","properties":{"applied":{"type":"boolean"},"conflict":{"type":"boolean"},"layoutId":{"type":"string"},` +
		`"moved":{"type":"integer"},"plan":{"type":"object","properties":{"planHash":{"type":"string"},"total":{"type":"integer"},` +
		`"moved":{"type":"integer"},"fixed":{"type":"integer"},"groups":{"type":"array","items":{"type":"object","properties":` +
		`{"key":{"type":"string"},"label":{"type":"string"},"count":{"type":"integer"}}}}}},"note":{"type":"string"}},"required":["applied","moved","note"]}`
	layerLayoutRevertOutput = `{"type":"object","properties":{"layoutId":{"type":"string"},"restored":{"type":"integer"},"skipped":{"type":"integer"}},` +
		`"required":["layoutId","restored","skipped"]}`
)

// addLayerLayout registers the group layout tools where the layer writes are. Both move placements
// reversibly: writes, not destructive, not idempotent (a second apply of a stale plan is refused, a
// second revert restores nothing).
func addLayerLayout(s *server.MCPServer, c *publicapi.Client) {
	layout, revert, err := contracts.LayoutSchemas()
	if err != nil {
		panic(err) // pinned build artifact, never remote input
	}
	if c.ParityAllowed("graph/layer/layout/apply") {
		addConsoleTool(s, mcp.WithRawOutputSchema(json.RawMessage(layerLayoutOutput)), "layer_layout", layerLayoutDescription,
			string(layout), true, c.LayerLayout)
	}
	if c.ParityAllowed("graph/layer/layout/revert") {
		addConsoleTool(s, mcp.WithRawOutputSchema(json.RawMessage(layerLayoutRevertOutput)), "layer_layout_revert", layerLayoutRevertDescription,
			string(revert), true, c.RevertLayerLayout)
	}
}
