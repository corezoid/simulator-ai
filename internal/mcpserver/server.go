// Package mcpserver exposes closed public API profiles to the host agent.
package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/corezoid/simulator-ai/internal/version"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const Version = version.Current

type ActorArgs struct {
	ActorID string `json:"actorId"`
}
type FormArgs struct {
	FormID int64 `json:"formId"`
}
type LayerArgs struct {
	LayerID string `json:"layerId"`
	Limit   *int64 `json:"limit,omitempty"`
	Offset  int64  `json:"offset,omitempty"`
	Cursor  string `json:"cursor,omitempty"`
}

// New builds the profile's catalog; a process that may sign in as a person (see Client.Account)
// also gets login, logout, whoami, workspaces_list and workspace_set. Actor-bound profiles keep
// their single tool.
func New(c *publicapi.Client) *server.MCPServer {
	s := build(c)
	if c.Account() != nil && !c.ReactionActorBound() && !c.LayerStatsActorBound() {
		addAccount(s, c)
	}
	return s
}

func build(c *publicapi.Client) *server.MCPServer {
	s := server.NewMCPServer("simulator-ai", Version, server.WithToolCapabilities(false), server.WithInputSchemaValidation(), server.WithRecovery(),
		server.WithInstructions(instructionsFor(c)))
	if c.ReactionActorBound() {
		addReactionReads(s, c)
		return s
	}
	if c.LayerStatsActorBound() {
		addLayerStats(s, c)
		return s
	}
	if c.ParityAllowed("actor/get") {
		addParity(s, c, actorTools)
		addActorEngines(s, c)
	} else {
		s.AddTool(tool[publicapi.Actor]("actor_get", "Read actor metadata in the configured workspace. Returns id/title/description/formId/status/ref only; no data fields or related objects. Public actor/get; actors.readonly scope and actor View required.", `{"type":"object","properties":{"actorId":{"type":"string","minLength":1,"maxLength":255}},"required":["actorId"],"additionalProperties":false}`), func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			a, e := decode[ActorArgs](r)
			if e != nil {
				return failure(e), nil
			}
			v, e := c.GetActor(ctx, a.ActorID)
			return result(v, e), nil
		})
	}
	if c.ConsoleEnabled() {
		addConsole(s, c)
		addParity(s, c, formTools)
		addFormEngines(s, c)
		addParity(s, c, graphTools)
		addGraphEngines(s, c)
		addParity(s, c, knowledgeTools)
		addParity(s, c, reactionTools)
		addParity(s, c, accessRequestTools)
		addParity(s, c, accountTools)
		addParity(s, c, ledgerTools)
		addParity(s, c, accountExtraTools)
		addConsoleFinance(s, c)
		addParity(s, c, triggerCallTools)
		addConsoleTriggers(s, c)
		addParity(s, c, userTools)
		addParity(s, c, attachmentTools)
		addParity(s, c, corezoidTools)
		addConsoleTasks(s, c)
		addParity(s, c, meetingTools)
		addConsoleAccess(s, c)
		addConsoleFiles(s, c)
		addConsoleRegistry(s, c)
		addSimulation(s, c)
		addConsoleCharts(s, c)
		addDashboard(s, c)
		addLayerCollapse(s, c)
		addLayerFilter(s, c)
		addConsoleCommand(s, c)
		addLongTasks(s, c)
		tagGroups(s)
		addListView(s)
		if c.ConsoleCore() {
			keepConsoleCore(s)
		}
		return s
	}
	if c.ParityAllowed("form/get") {
		addParity(s, c, formTools)
		addFormEngines(s, c)
	} else {
		s.AddTool(tool[publicapi.Form]("form_get", "Read account template metadata in the configured workspace. Returns id/title/description/type/parentId only, NOT the form field schema or editor token. Public form/get; forms.readonly scope and template View required.", `{"type":"object","properties":{"formId":{"type":"integer","minimum":1}},"required":["formId"],"additionalProperties":false}`), func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			a, e := decode[FormArgs](r)
			if e != nil {
				return failure(e), nil
			}
			v, e := c.GetForm(ctx, a.FormID)
			return result(v, e), nil
		})
	}
	if c.DelegatedReadEnabled() {
		return s
	}
	s.AddTool(tool[publicapi.LayerResult]("layer_actors_list", "Read ONE page of node placements and permitted actor metadata, newest first. No edges or total. Layer View and per-actor ACL apply. Default/maximum limit 50. To read on, pass nextCursor as cursor until hasMore is false: a short or empty page does not prove completion (deleted actors are dropped after the page is cut). A cursor page does not shift under concurrent edits; a placement added meanwhile is not in later pages. offset is legacy (it shifts under edits) and cannot be sent with cursor.", `{"type":"object","properties":{"layerId":{"type":"string","minLength":1,"maxLength":255},"limit":{"type":"integer","minimum":1,"maximum":50},"cursor":{"type":"string","minLength":1,"maxLength":256},"offset":{"type":"integer","minimum":0}},"required":["layerId"],"additionalProperties":false}`), func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		a, e := decode[LayerArgs](r)
		if e != nil {
			return failure(e), nil
		}
		limit := int64(50)
		if a.Limit != nil {
			limit = *a.Limit
		}
		v, e := c.ListLayerActors(ctx, a.LayerID, limit, a.Offset, a.Cursor)
		return result(v, e), nil
	})
	if c.SmartFormsEnabled() {
		addSmartForms(s, c)
	}
	if c.GraphCreatesEnabled() {
		addGraphCreates(s, c)
	}
	if c.GraphReadsEnabled() {
		addGraphReads(s, c)
		// graph_edge_types_list and graph_layer_stats_get already cover these two here; the hole dry
		// run belongs with the console's hole_close.
		addParity(s, c, without(graphTools, "edge_types_list", "layer_stats_get", "hole_conditions_get"))
		addGraphEngines(s, c)
		if c.DashboardReadsEnabled() {
			addDashboard(s, c)
		}
		if c.CollapseReadsEnabled() {
			addLayerCollapse(s, c)
		}
		if c.LayerFilterReadsEnabled() {
			addLayerFilter(s, c)
		}
	}
	if c.ReactionReadsEnabled() {
		addReactionReads(s, c)
	}
	return s
}
func tool[T any](name, description, schema string) mcp.Tool {
	return mcp.NewTool(name, mcp.WithDescription(description), mcp.WithRawInputSchema(json.RawMessage(schema)), mcp.WithOutputSchema[T](), mcp.WithReadOnlyHintAnnotation(true), mcp.WithDestructiveHintAnnotation(false), mcp.WithIdempotentHintAnnotation(true))
}
func decode[T any](r mcp.CallToolRequest) (T, error) {
	return decodeLimit[T](r, 4096)
}
func decodeLimit[T any](r mcp.CallToolRequest, limit int) (T, error) {
	var a T
	b, e := json.Marshal(r.GetRawArguments())
	if e != nil || len(b) > limit {
		return a, errors.New("invalid or oversized tool arguments")
	}
	if len(b) == 0 || b[0] != '{' {
		return a, errors.New("tool arguments must be an object")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(&a); e != nil {
		return a, errors.New("invalid tool arguments: use the declared input schema")
	}
	var extra json.RawMessage
	if d.Decode(&extra) != io.EOF {
		return a, errors.New("trailing tool arguments")
	}
	return a, nil
}
func failure(e error) *mcp.CallToolResult { return mcp.NewToolResultError(e.Error()) }
func result[T any](v T, e error) *mcp.CallToolResult {
	if e != nil {
		return failure(e)
	}
	return mcp.NewToolResultStructuredOnly(v)
}

func without(tools []parityTool, names ...string) []parityTool {
	out := []parityTool{}
	for _, t := range tools {
		skip := false
		for _, n := range names {
			skip = skip || t.Name == n
		}
		if !skip {
			out = append(out, t)
		}
	}
	return out
}
