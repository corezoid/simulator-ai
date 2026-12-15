package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/corezoid/simulator-ai/internal/publicapi"
)

// graphTools are the legacy graph tools on single public methods (getEdge, updateEdge, deleteEdge,
// getEdgeTypes, getLayerActorsPaginated, getLayerActors, manageLayerActors, moveActors,
// cleanGraphLayer, existLayerElement, layerStats, searchLayerActors, getRelatedActors,
// getLinkedActors, getActorLinks). createLink, massLink, deleteEdgesByNodes, updateLayerPositions,
// getAllLayerPlacements, compactGraphLayout and pruneLongEdges have their own tools.
var graphTools = []parityTool{
	{Name: "edge_get", Method: "edge/get", Description: "Read one edge: type, source, target, label, linked actor, curve style, pinned."},
	{Name: "edge_exist", Method: "edge/by-node/get", Description: "Check whether an edge of a type joins two actors (legacy existLink): list holds the source -> target edge first, then with bidirected the target -> source one; an empty list means there is none."},
	{Name: "edge_update", Method: "edge/update", Around: moneyEdgeGuard, Description: "Change an edge's label (name), linked actor, curve style or pinned flag; only sent keys change. A money edge (transfersAmount_*) keeps its linked transfer."},
	{Name: "edge_endpoints_update", Method: "edge/endpoints/update", Around: moneyEdgeGuard, Description: "Re-point an edge to another source and/or target actor, keeping its id and placements. A money edge (transfersAmount_*) cannot be re-pointed."},
	{Name: "layer_edge_settings_save", Method: "graph/layer/edge_settings/save", Description: "Change how one edge placement looks on a layer (actorId the layer, laEdgeId the edge's laId from layer_get): lineStyle solid|dashed|dotted, width (integer from 1), color #RRGGBB, curveStyle, name (a label on this layer only), routingPoints. Sent keys merge into the stored ones; the edge and its other placements keep their look."},
	{Name: "edge_delete", Method: "edge/delete", Description: "Delete an edge and its placements on every layer; a formField edge is refused (clear its field). Destructive: confirm with the user first."},
	{Name: "edge_types_list", Method: "edge_type/list", Description: "List the workspace's edge types (id, name, isSystem, isTree) one page at a time; hierarchy is the usual one."},
	// The layer lists page by cursor only: offset pages shift while the layer is written (rows repeat
	// or go missing), so it is not offered.
	{Name: "layer_placements_list", Method: "graph/layer/actors/list", Defaults: rowFields, Local: fullLocal, Params: []string{"actorId", "limit", "cursor", "fields", "with"}, Describe: pageCursor, Shape: compactUnlessFull(placementRows), Description: "One page of a layer's node placements, newest first: laId, position, layerSettings (shape, picture, cellPosition with full) and the actor (id, title, formId unless you pass fields); a denied actor is a stub with accessDenied. Pass nextCursor as cursor until hasMore is false. Edges: layer_edges_list; all nodes: layer_placements_all."},
	{Name: "layer_edges_list", Method: "graph/layer/edges/list", Local: fullLocal, Params: []string{"actorId", "limit", "cursor"}, Describe: pageCursor, Shape: compactUnlessFull(edgeRows), Description: "One page of a layer's edge placements: laId, laIdSource, laIdTarget, layerSettings and the edge's type, ends and label (full: all its keys). Pass nextCursor as cursor until hasMore is false."},
	{Name: "layer_skeleton_get", Method: "graph/layer/skeleton/get", Local: fullLocal, Shape: compactUnlessFull(skeleton), Description: "Read a large layer's layout fast: node and edge placements (laId, id, position), optionally inside a box (x1,y1,x2,y2 graph units); at most 150 nodes and the edges between them, total and the nodes' box (truncated: read a region by box; full: all)."},
	{Name: "layer_placements_manage", Method: "graph/layer/actors/manage", Around: anchoredEdgeItems, Description: "Add or remove placements on a layer in one transaction (1-500 items, deletes first): create node {id, position}, create edge {id, laIdSource, laIdTarget}, delete node/edge {id, laId?}. For flowchart blocks use layer_placements_create, which keeps them on the grid."},
	{Name: "layer_actors_move", Method: "graph/layer/actors/move", Description: "Move placements from one layer to another, with their edges between moved nodes; 1-10 items name actors (and laId) with an optional new position."},
	{Name: "layer_clean", Method: "graph/layer/clean", Description: "Remove every placement from a layer; actors and edges themselves stay. Destructive: confirm with the user first."},
	{Name: "layer_element_exist", Method: "graph/layer/element/exist", Description: "Check whether an actor (type node) or edge (type edge) is already placed on a layer, before placing it again."},
	{Name: "layer_stats_get", Method: "graph/layer/stats/get", Description: "Count a layer's nodes, edges and holes."},
	{Name: "layer_actors_search", Method: "graph/layer/actors/search/list", Defaults: rowFields, Local: withFull(dialogsLocal), Around: withoutDialogRows, Shape: compactUnlessFull(placementRows), Description: "Search the actors placed on a layer by title (query); one page per call, id, title and formId per actor unless you pass fields. AI Console dialogs are left out (aiDialogsHidden) unless includeAiDialogs."},
	{Name: "graph_list", Method: "graph/list", Hierarchy: true, Defaults: rowFields, Description: "Walk one relation of an actor page by page (getRelatedActors): type children, parents or linked, along edgeTypeId (default hierarchy), filtered by the neighbours' formId/exceptFormId, title and dates, sorted by orderBy/orderValue; id, title, formId unless you pass fields. sysLinkTypes lists synthetic system relations instead of edges (type is still required but ignored; only search, limit and offset apply): layers, layerActors and actorsOwner are paged — page them by hasMore, not by the page length, since neighbours you cannot view are dropped after a page is cut, so a page can be short or empty while more follow; workspace, creator and owner are not paged and come back whole on every page, so ask for them in a call of their own. Over every edge type: graph_get."},
	{Name: "hole_conditions_get", Method: "actor/hole/conditions/get", Description: "Dry run of hole_close for actorId: matched/total of the hole's conditions, each with its values and verdict, structural issues (fatal even with forceMerge), modify rights."},
	{Name: "hole_reopen", Method: "actor/hole/revert", Description: "Undo hole_close: actorId is the CLOSER; the hole returns to its placements with the closer's current links and the closer leaves the layer (not deleted). layerId, holeActorId narrow it."},
	{Name: "edge_hole_reopen", Method: "edge/hole/revert", Description: "Undo edge_hole_close: edgeId is the CLOSING edge; the placeholder link returns. layerId, holeEdgeId narrow it."},
	{Name: "graph_get", Method: "graph/get", Defaults: rowFields, Around: graphMoney, Description: "One step of the graph around an actor (getActorLinks; over all edge types getLinkedActors): the edges touching it, either direction, and the actors at their ends, oldest first; edgeTypeIds and pinned filter edges; sysLinkTypes adds synthetic relations (workspace, creator, owner, layers, layerActors, actorsOwner). Nodes: id, title, formId unless you pass fields. edgeTypes names each edge type with its role; transfers lists the money edges (transfersAmount_*): from paid to, amount, transferId (transfer_get; transferActorId when you may not read the transfer's actor)."},
}

// pageCursor leaves the layer lists' cursor param to the tool description, which says how to page.
var pageCursor = map[string]string{"cursor": ""}

// anchoredEdgeItems is the Around of layer_placements_manage. sim-api stores a create-edge
// placement without laIdSource/laIdTarget and counts it, but the graph editor does not draw it: such
// an item is refused before anything is sent. The items are read as sim-api decodes them
// (encoding/json, *int anchors) and go on unchanged.
func anchoredEdgeItems(ctx context.Context, c *publicapi.Client, method string, args, _ map[string]json.RawMessage) (json.RawMessage, error) {
	var items []struct {
		Action string `json:"action"`
		Data   struct {
			ID         string `json:"id"`
			Type       string `json:"type"`
			LaIDSource *int64 `json:"laIdSource"`
			LaIDTarget *int64 `json:"laIdTarget"`
		} `json:"data"`
	}
	if json.Unmarshal(args["items"], &items) == nil { // unreadable items are the backend's to refuse
		for i, it := range items {
			d := it.Data
			if it.Action == "create" && d.Type == "edge" && (d.LaIDSource == nil || *d.LaIDSource == 0 || d.LaIDTarget == nil || *d.LaIDTarget == 0) {
				return nil, fmt.Errorf("items[%d]: edge %s needs laIdSource and laIdTarget, the laId of each end's node placement on this layer "+
					"(the answer that placed the node, or layer_placements_list); without both it is stored but not drawn. Nothing was sent", i, d.ID)
			}
		}
	}
	return c.Pass(ctx, method, args)
}
