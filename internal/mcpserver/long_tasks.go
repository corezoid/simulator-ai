package mcpserver

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/corezoid/simulator-ai/contracts"
	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// AI Console long tasks (sim-api ai/long_task/*, CE-16314), console-full only, group long_tasks:
// the console agent recognises work for hours among the kinds the stand runs (long_task_kinds: what
// each is for is its profile's own description), prepares a draft and leaves the start to the
// person's Confirm in the card. Skill simulator-ai-long-tasks.

const longTaskNotStarted = " Nothing runs and nothing is paid until the PERSON clicks Confirm («Підтвердити») in the card " +
	"of your reply: never say the task is started, running or queued before long_task_list or long_task_get shows it."

var longTaskDescriptions = map[string]string{
	"long_task_kinds": "The kinds of long task an AI Console can delegate to the long-running agent (hours, the internet, many sources) " +
		"on this stand, each as its profile describes it: id, title, description (what it is for: offer a kind only when the request " +
		"matches it), intro (what the person is told of it before it starts), inputs, clarify (what to ask the person before prepare, " +
		"when, and what stands without an answer), targets (what a " +
		"task of it may write into: template — a new layer from one of its templates; scratch — a new empty layer, the agent builds the " +
		"structure; layer — an existing layer the person names; none — no layer), defaultTarget and templates ({ref, title}, the default " +
		"first). A clarify item with a type is a field whose answer goes into long_task_prepare params under its id: text, textarea, " +
		"url — a string; select — the id of one of its options; multiselect — an array of its options' ids; boolean — true or false; " +
		"its default is the value when the person does not care. A typed item with required true and no default must be answered " +
		"before prepare (\"\" or [] is no answer); one with a default may be left out. A clarify item of type secret (an access token, " +
		"a password) is NEVER asked, named or put into params by you: the person types it into a password field of the draft card " +
		"before Confirm, and the task gets it sealed — if the person pastes one into the chat, do not repeat it and tell them to " +
		"type it on the card instead. A clarify item without a type is asked in words, its answer goes into " +
		"the sources, target or title. lang (the person's language, a two-letter code) gives the title, description, intro, questions " +
		"and option labels in it where the profile has them. " +
		"Read before long_task_prepare; an empty list: no long tasks here. Read it too before you move the facts of files, statements " +
		"or sites into the graph yourself: a request that names a kind (its title, in any language, or the work it names) or one of " +
		"its targets (a new layer from a template, a new empty layer) is a long task whatever the size of its sources — prepare it, " +
		"never do that work in the turn. Skill simulator-ai-long-tasks.",
	"long_task_prepare": "Prepare a long task for the person to start: kind (an id of long_task_kinds whose description fits the " +
		"request), title (a short name of what the task is about, in the person's language and words: the subject and its main " +
		"source — a site or a file name — when there is one, e.g. \"Order processing — shop.example\"; never a product, project or " +
		"code name of your own, nor just the kind's title: the card is headed by the kind's title and this title goes under it), " +
		"target — one of the kind's targets: {mode: template, template: a ref of its templates} | " +
		"{mode: scratch} | {mode: layer, layerId: an existing layer the person named (check it with layer_get)} | {mode: none}; " +
		"leave target out when the person did not choose: the kind's defaultTarget — and sources (1..50; a task has at most 50 in all): " +
		"{kind: url, url} | {kind: text, text} (≤ 200000 bytes; all sources of a call together under ~900 KiB: ask the person to attach a long " +
		"text as a file) | " +
		"{kind: attachment, attachmentId} (a file the person attached: its id from the request's attachments). params: the answers to the " +
		"kind's typed clarify questions (long_task_kinds), by question id — text, textarea, url: a string; select: an option id; " +
		"multiselect: an array of option ids; boolean: true or false, never null (≤ 8 KiB); a required typed question without a " +
		"default must be answered; one with a default the person does not care about takes it or is left out; questions without a " +
		"type, and secret questions (the card asks those), have no params key. Creates only a DRAFT: " +
		"sim-api estimates how long it takes (seconds, rough: a guess; the cost is not forecast; entities by kind — {kind, label?, total, matched}: what the sources " +
		"hold, in all and fitting the target, in the kind's own terms; notes: the estimator's short remark) and puts a card with " +
		"Confirm and Cancel into your reply; the draft's target names the mode, the template and the layer. The draft expires at expiresAt (Unix ms; short-lived — about half an hour by default — " +
		"and the card shows that time to the person: never name the draft's lifetime yourself, such as \"until the end of the day\"). It answers at once: with estimating true the estimate " +
		"is preliminary (rough, by the sources' size) — the estimator reads the sources in the background and its estimate " +
		"appears on the card by itself (until estimateUntil); do not wait or call again for it: give the person the rough " +
		"figures as preliminary and say the card will show the exact estimate. ONE prepare per turn: the reply holds one card and a second " +
		"prepare replaces it (all sources of one request go into one draft). Tell the person the estimate and the cap (capUsd: the most the task may spend; it is paid from " +
		"the person's own AI budget, so when budgetLeftUsd is below capUsd say the task stops once that is used up) and ask " +
		"them to click Confirm in the card." + longTaskNotStarted + " Only an AI Console turn may prepare: accessDenied saying so means " +
		"the request came from elsewhere; any other accessDenied: relay its message (the layer, or this turn's run); invalidParams: a kind, " +
		"target, template or params answer the stand does not take (params.<id>: required — ask the person that question) — read " +
		"long_task_kinds again; notAvailable: the kind's questions cannot be read right now — prepare again in a moment with the same " +
		"params (never drop the answers to get past it); notConfigured: long tasks are not set up on this stand (methodNotFound: an older sim-api without them). A task on the same layer gets the sources " +
		"instead (long_task_add_source), not a second draft.",
	"long_task_get": "Read one of the person's long tasks: status (queued, preparing, running, waiting_input: the agent asks question, " +
		"completed: all sources done, failed, canceled, expired), stage, percent, layer, sources, params (the answers to the kind's " +
		"questions it started with), usage.costUsd against capUsd, report, " +
		"error and taskActorId (the task's thread). For \"how is the task going\".",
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

// longTaskKind is one kind as long_task_kinds tells the agent of it: sim-api's knobs and what its
// profile's manifest says (description, inputs, clarify; none without a manifest).
type longTaskKind struct {
	ID            string                            `json:"id"`
	Title         string                            `json:"title"`
	Description   string                            `json:"description,omitempty"`
	Intro         string                            `json:"intro,omitempty"`
	Inputs        []publicapi.LongTaskManifestInput `json:"inputs,omitempty"`
	Clarify       []publicapi.LongTaskClarification `json:"clarify,omitempty"`
	Targets       []string                          `json:"targets"`
	DefaultTarget string                            `json:"defaultTarget"`
	Templates     []publicapi.LongTaskTemplate      `json:"templates,omitempty"`
}

type longTaskKinds struct {
	Kinds []longTaskKind `json:"kinds"`
}

type longTaskKindsInput struct {
	Lang string `json:"lang"`
}

const longTaskKindsInputSchema = `{"type":"object","additionalProperties":false,"properties":{"lang":{"type":"string",` +
	`"pattern":"^[a-z]{2}$","description":"The person's language, a two-letter code (uk, en): the title, description, intro, questions and option labels in it where the kind's profile has them"}}}`

// describeLongTaskKinds tells the agent of each kind: its title, description, intro and questions in
// lang where the manifest has them, else sim-api's title and the manifest's own words. A manifest of
// another kind's id is not this kind's and is left out.
func describeLongTaskKinds(list publicapi.LongTaskKindList, lang string) longTaskKinds {
	out := longTaskKinds{Kinds: make([]longTaskKind, 0, len(list.List))}
	for _, k := range list.List {
		v := longTaskKind{ID: k.ID, Title: k.Title, Targets: k.Targets, DefaultTarget: k.DefaultTarget, Templates: k.Templates}
		if m, ok := publicapi.ReadLongTaskManifest(k.Manifest); ok && (m.ID == "" || m.ID == k.ID) {
			v.Description, v.Intro, v.Inputs, v.Clarify = m.Description, m.Intro, m.Inputs, m.Clarify
			if v.Title == "" {
				v.Title = m.Title
			}
			if local, ok := m.I18n[lang]; ok && lang != "" {
				v.Title = cmp.Or(local.Title, v.Title)
				v.Description = cmp.Or(local.Description, v.Description)
				v.Intro = cmp.Or(local.Intro, v.Intro)
				localizeClarify(v.Clarify, local.Clarify)
			}
		}
		v.Title = cmp.Or(v.Title, k.ID)
		out.Kinds = append(out.Kinds, v)
	}
	return out
}

// localizeClarify puts each question and its options' labels in the language of words, where words
// have them; ids, types and defaults stay as they are.
func localizeClarify(clarify []publicapi.LongTaskClarification, words map[string]publicapi.LongTaskClarifyWords) {
	for i := range clarify {
		w, ok := words[clarify[i].ID]
		if !ok || clarify[i].ID == "" {
			continue
		}
		clarify[i].Question = cmp.Or(w.Question, clarify[i].Question)
		if len(clarify[i].Options) > 0 && len(w.Options) > 0 {
			options := slices.Clone(clarify[i].Options)
			for j := range options {
				options[j].Label = cmp.Or(w.Options[options[j].ID], options[j].Label)
			}
			clarify[i].Options = options
		}
	}
}

func addLongTasks(s *server.MCPServer, c *publicapi.Client) {
	schemas, err := contracts.LongTaskSchemas()
	if err != nil {
		panic(err)
	}
	if _, ok := schemas["ai/long_task/kinds"]; !ok {
		panic("long task contract lacks ai/long_task/kinds")
	}
	kinds := mcp.NewTool("long_task_kinds", mcp.WithDescription(longTaskDescriptions["long_task_kinds"]),
		mcp.WithRawInputSchema(json.RawMessage(longTaskKindsInputSchema)),
		mcp.WithOutputSchema[longTaskKinds](), mcp.WithReadOnlyHintAnnotation(true), mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true))
	s.AddTool(kinds, func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		in, err := decode[longTaskKindsInput](r)
		if err != nil {
			return failure(err), nil
		}
		if in.Lang != "" && !validLang(in.Lang) {
			return failure(errors.New("lang: a two-letter language code such as uk or en")), nil
		}
		list, err := c.LongTaskKinds(ctx)
		if err != nil {
			return result(list, err), nil
		}
		return mcp.NewToolResultStructuredOnly(describeLongTaskKinds(list, in.Lang)), nil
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

func validLang(lang string) bool {
	return len(lang) == 2 && lang[0] >= 'a' && lang[0] <= 'z' && lang[1] >= 'a' && lang[1] <= 'z'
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
