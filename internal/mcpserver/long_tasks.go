package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/corezoid/simulator-ai/contracts"
	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// AI Console long tasks (sim-api ai/long_task/*, CE-16314), console-full only, group long_tasks:
// the console agent recognises work for hours (a migration of raw company sources into the digital
// twin), prepares a draft and leaves the start to the person's Confirm in the card. Skill
// simulator-ai-long-tasks.

const longTaskNotStarted = " Nothing runs and nothing is paid until the PERSON clicks Confirm («Підтвердити») in the card " +
	"of your reply: never say the task is started, running or queued before long_task_list or long_task_get shows it."

var longTaskDescriptions = map[string]string{
	"long_task_kinds": "The long task kinds an AI Console can delegate to the long-running agent (hours, the internet, many sources), " +
		"each with what it does, its inputs and what to clarify first. Read before long_task_prepare. Skill simulator-ai-long-tasks.",
	"long_task_prepare": "Prepare a long task for the person to start (\"migrate the company from its site and these files\", \"перенеси " +
		"компанію\"): kind from long_task_kinds, a short title, layerId (an existing DTO layer from the context) or none (a new layer " +
		"from the kind's template), sources (1..50; a task has at most 50 in all): {kind: url, url} | {kind: text, text} (≤ 200000 bytes; all sources of a call together under ~900 KiB: ask the person to attach a long " +
		"text as a file) | " +
		"{kind: attachment, attachmentId} (a file the person attached: its id from the request's attachments). Creates only a DRAFT: " +
		"sim-api estimates it (seconds, usd, rough: a guess; entities by kind — {kind, label?, total, matched}: what the sources " +
		"hold, in all and fitting the layer, in the kind's own terms; notes: the estimator's short remark) and puts a card with " +
		"Confirm and Cancel into your reply; the draft expires at expiresAt (Unix ms; short-lived — about half an hour by default — " +
		"and the card shows that time to the person: never name the draft's lifetime yourself, such as \"until the end of the day\"). It answers at once: with estimating true the estimate " +
		"is preliminary (rough, by the sources' size) — the estimator reads the sources in the background and its estimate " +
		"appears on the card by itself (until estimateUntil); do not wait or call again for it: give the person the rough " +
		"figures as preliminary and say the card will show the exact estimate. ONE prepare per turn: the reply holds one card and a second " +
		"prepare replaces it (all sources of one request go into one draft). Tell the person the estimate and the cap (capUsd) and ask " +
		"them to click Confirm in the card." + longTaskNotStarted + " Only an AI Console turn may prepare: accessDenied saying so means " +
		"the request came from elsewhere; any other accessDenied: relay its message (the layer, or this turn's run); notConfigured: long tasks are not set up on this stand (methodNotFound: an older sim-api without them). A task on the same layer gets the sources " +
		"instead (long_task_add_source), not a second draft.",
	"long_task_get": "Read one of the person's long tasks: status (queued, preparing, running, waiting_input: the agent asks question, " +
		"completed: all sources done, failed, canceled, expired), stage, percent, layer, sources, usage.costUsd against capUsd, report, " +
		"error and taskActorId (the task's thread). For \"how is the migration going\".",
	"long_task_list": "The person's long tasks, newest first: status [\"active\"] (default: queued, preparing, running, " +
		"waiting_input — NOT completed), [\"all\"], or distinct statuses; limit 1..50 (20), offset. Find the task a request is about before get, message, " +
		"add_source or cancel; include completed when looking for a task on a layer or asking how one went.",
	"long_task_message": "Send the long task's agent a message from the person (\"also look at the price list\", an answer to its " +
		"question): text (≤ 16384 bytes: about 8000 Cyrillic letters) and attachmentIds (files the person attached, by their ids). Every " +
		"http(s) link in the text and every file becomes a new source (sources: those the message added), refused whole past the task's " +
		"50; a completed task wakes up for a paid follow-up step. So, like long_task_add_source, unless the person asked for this very " +
		"task, name it and its capUsd and get their yes first. delivered steer: into the running step; inbox: at the next step. " +
		"Only for the task's agent, not a question to you.",
	"long_task_add_source": "Add raw sources to an existing long task (\"додай ще файл / сайт\"): sources as in long_task_prepare; a task holds at most 50 " +
		"sources in all, so an add over that total is refused. " +
		"New sources are more paid work under the cap the person confirmed, with no new card: unless the person asked for this very " +
		"task, name it and its capUsd and get their yes first. A source with the same content as one the task has comes back skipped " +
		"with duplicateOf; a completed task wakes up for new sources. Use this rather than a second task on the same layer.",
	"long_task_cancel": "Cancel one of the person's long tasks: its run stops and its credentials are revoked; what it already wrote " +
		"stays. Destructive: only when the person asked to stop that task, after naming it back to them. Judge the outcome by status: " +
		"canceled (or failed, expired) has ended; a running or preparing status with canCancel false means the cancel is under way " +
		"(its run stops within seconds: long_task_get shows canceled).",
}

// longTaskKind is one kind as long_task_kinds describes it.
type longTaskKind struct {
	ID      string          `json:"id"`
	Title   string          `json:"title"`
	Does    string          `json:"does"`
	Inputs  []longTaskInput `json:"inputs"`
	Clarify []string        `json:"clarify"`
}

type longTaskInput struct {
	Name        string `json:"name"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

type longTaskKinds struct {
	Kinds []longTaskKind `json:"kinds"`
}

// longTaskKindList describes contracts.LongTaskKinds, in that order (TestLongTaskKinds).
var longTaskKindList = []longTaskKind{{
	ID:    "migration",
	Title: "Migration into the digital twin",
	Does: "Reads a company's raw sources (its site, documents, pasted text) and builds its digital twin on a DTO layer made from " +
		"the Adam & Eve template: closes the template's holes, creates actors, accounts and transactions, and reports source " +
		"coverage, holes closed or unresolvable and spending. Tens of minutes to hours; uses the internet.",
	Inputs: []longTaskInput{
		{"title", true, "Short title (≤ 200 characters), e.g. the company's name"},
		{"layerId", false, "An existing DTO layer to fill (the layer in the context); none: a new layer from the Adam & Eve template"},
		{"sources", true, "1..50 raw sources: url (a site or page), text (pasted), attachment (a file the person attached, by its id)"},
	},
	Clarify: []string{
		"Target: the DTO layer in the context, or a new one from the Adam & Eve template",
		"Sources: every site, file and text the person wants read (more can be added later)",
	},
}}

func addLongTasks(s *server.MCPServer, c *publicapi.Client) {
	schemas, err := contracts.LongTaskSchemas()
	if err != nil {
		panic(err)
	}
	kinds := mcp.NewTool("long_task_kinds", mcp.WithDescription(longTaskDescriptions["long_task_kinds"]),
		mcp.WithRawInputSchema(json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)),
		mcp.WithOutputSchema[longTaskKinds](), mcp.WithReadOnlyHintAnnotation(true), mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true))
	s.AddTool(kinds, func(_ context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if _, err := decode[struct{}](r); err != nil {
			return failure(err), nil
		}
		return mcp.NewToolResultStructuredOnly(longTaskKinds{longTaskKindList}), nil
	})
	// Sources may carry pasted text: those inputs get the console's request-sized bound.
	addLongTaskTool(s, "long_task_prepare", schemas["ai/long_task/prepare"], longTaskHints{}, maxConsoleInput, c.PrepareLongTask)
	addLongTaskTool(s, "long_task_get", schemas["ai/long_task/get"], longTaskHints{read: true}, 4096, c.GetLongTask)
	addLongTaskTool(s, "long_task_list", schemas["ai/long_task/list"], longTaskHints{read: true}, 4096, c.ListLongTasks)
	addLongTaskTool(s, "long_task_message", schemas["ai/long_task/message"], longTaskHints{}, 128<<10, c.MessageLongTask)
	addLongTaskTool(s, "long_task_add_source", schemas["ai/long_task/source/add"], longTaskHints{}, maxConsoleInput, c.AddLongTaskSources)
	// Cancelling twice leaves the task canceled as once did.
	addLongTaskTool(s, "long_task_cancel", schemas["ai/long_task/cancel"], longTaskHints{destructive: true, idempotent: true}, 4096, c.CancelLongTask)
}

type longTaskHints struct{ read, destructive, idempotent bool }

func addLongTaskTool[In, Out any](s *server.MCPServer, name string, schema contracts.LongTaskSchema, h longTaskHints, limit int,
	run func(context.Context, In) (Out, error)) {
	// As addConsoleTool: AddTool silently replaces a tool of the same name, so a second registration is a bug.
	if s.GetTool(name) != nil {
		panic("long task tool registered twice: " + name)
	}
	t := mcp.NewTool(name, mcp.WithDescription(longTaskDescriptions[name]), mcp.WithRawInputSchema(schema.Input),
		mcp.WithOutputSchema[Out](), mcp.WithReadOnlyHintAnnotation(h.read), mcp.WithDestructiveHintAnnotation(h.destructive),
		mcp.WithIdempotentHintAnnotation(h.read || h.idempotent))
	looseOutput(&t)
	s.AddTool(t, func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		in, err := decodeLimit[In](r, limit)
		if err != nil {
			return failure(err), nil
		}
		v, err := run(ctx, in)
		return result(v, err), nil
	})
}
