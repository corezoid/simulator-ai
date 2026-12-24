package publicapi

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/corezoid/simulator-ai/contracts"
)

// AI Console long tasks (sim-api ai/long_task/*, CE-16314): work that needs hours, the internet and
// many sources runs on a separate long Hermes, not in the console's own turn. The console agent only
// prepares a draft (an estimate and a card in its reply); the person starts the task with Confirm in
// that card, under their own session (ai/long_task/confirm is internal: a run token is refused).
// The agent then reads the task, sends it messages and sources, or cancels it.

// LongTaskSourceInput is one raw source: exactly one of Text, URL or AttachmentID, as Kind says.
type LongTaskSourceInput struct {
	Kind         string `json:"kind"`
	Text         string `json:"text,omitempty"`
	URL          string `json:"url,omitempty"`
	AttachmentID int64  `json:"attachmentId,omitempty"`
}

// LongTaskPrepareInput is the long_task_prepare input; Target nil: the kind's defaultTarget.
type LongTaskPrepareInput struct {
	Kind    string                `json:"kind"`
	Title   string                `json:"title"`
	Target  *LongTaskTargetIn     `json:"target,omitempty"`
	Sources []LongTaskSourceInput `json:"sources"`
	Params  LongTaskParams        `json:"params,omitempty"`
}

// LongTaskParams are the person's answers to the kind's typed clarify questions (its manifest's
// clarify[] items with a type, ai/long_task/kinds), by question id: a string (text, textarea, url,
// select: an option id), option ids (multiselect) or a bool (boolean). An explicit passthrough:
// which keys and values a kind takes is its manifest's, sim-api checks them against it and hands them
// to the kind's profile as they are; the client checks only their generic shape (longTaskParams).
type LongTaskParams map[string]any

// maxLongTaskParams is sim-api's bound on a task's params, compact JSON (service_ai_longtask params).
const maxLongTaskParams = 8 << 10

// longTaskParams checks params before any call, as far as no manifest is needed: each answer a
// string, a bool (never null) or distinct strings, never under sources or target (prepare's own
// fields), and all of them within 8 KiB of JSON as sent. The client sends json.Marshal's form (< > &
// escaped as \u003c…, six bytes each) and sim-api keeps each answer's bytes as they came, so that form
// is what sim-api measures. Which keys a kind takes, an option's id and which questions must be
// answered are the kind's manifest's, sim-api's check (invalidParams params.<id>).
func longTaskParams(params LongTaskParams) error {
	for key, v := range params {
		ok := key != "" && key != "sources" && key != "target"
		switch v := v.(type) {
		case string, bool:
		case []string:
			ok = ok && len(slices.Compact(slices.Sorted(slices.Values(v)))) == len(v)
		case []any:
			seen := map[string]bool{}
			for _, item := range v {
				s, isString := item.(string)
				ok = ok && isString && !seen[s]
				seen[s] = true
			}
		default:
			ok = false
		}
		if !ok {
			return errors.New("params." + key + ": the answer to a typed question of the kind (its clarify id; not sources or target): " +
				"a string for text, textarea, url and select (an option id), distinct option ids for multiselect, true or false for boolean (never null)")
		}
	}
	if b, err := json.Marshal(params); err != nil || len(b) > maxLongTaskParams {
		return errors.New("params: at most 8 KiB of JSON")
	}
	return nil
}

// LongTaskTargetIn is what a task writes into, one of its kind's targets (ai/long_task/kinds):
// template (a new layer from Template, a ref of the kind's templates; "" — its first), scratch (a new
// empty layer), layer (the layer LayerID) or none (no layer).
type LongTaskTargetIn struct {
	Mode     string `json:"mode"`
	Template string `json:"template,omitempty"`
	LayerID  string `json:"layerId,omitempty"`
}

// check refuses what sim-api refuses before any call: an unknown mode, layerId with any mode but
// layer (and layer without one), template with any mode but template, and ids past their bounds.
func (t *LongTaskTargetIn) check() error {
	if t == nil {
		return nil
	}
	ok := slices.Contains(contracts.LongTaskTargetModes, t.Mode) && (t.Mode == "layer") == (t.LayerID != "") &&
		(t.Template == "" || t.Mode == "template") && len(t.Template) <= 128 && strings.TrimSpace(t.Template) == t.Template
	if ok && t.LayerID != "" {
		ok = validID(t.LayerID) && len(t.LayerID) <= 64 && strings.TrimSpace(t.LayerID) == t.LayerID
	}
	if !ok {
		return errors.New("target: {mode: template, template?: a ref of the kind's templates} | {mode: scratch} | " +
			"{mode: layer, layerId: an existing layer's id} | {mode: none}, one of the kind's targets (long_task_kinds); " +
			"leave it out for the kind's defaultTarget")
	}
	return nil
}

// LongTaskIDInput names one task (long_task_get, long_task_cancel).
type LongTaskIDInput struct {
	TaskID string `json:"taskId"`
}

// LongTaskListInput is one page of the caller's tasks. Status is ["active"] (the default: queued,
// preparing, running, waiting_input; not completed), ["all"], or distinct task statuses.
type LongTaskListInput struct {
	Status []string `json:"status,omitempty"`
	Limit  int64    `json:"limit,omitempty"`
	Offset int64    `json:"offset,omitempty"`
}

// validLongTaskStatus says the filter is active or all alone, or distinct task statuses (sim-api
// refuses active or all among statuses).
func validLongTaskStatus(status []string) bool {
	if len(status) == 1 && (status[0] == "active" || status[0] == "all") {
		return true
	}
	seen := map[string]bool{}
	for _, s := range status {
		if !slices.Contains(contracts.LongTaskStatuses, s) || seen[s] {
			return false
		}
		seen[s] = true
	}
	return len(status) > 0
}

// LongTaskMessageInput is a message for the task agent, with files that become sources.
type LongTaskMessageInput struct {
	TaskID        string  `json:"taskId"`
	Text          string  `json:"text"`
	AttachmentIDs []int64 `json:"attachmentIds,omitempty"`
}

// LongTaskSourcesInput adds sources to a task (long_task_add_source).
type LongTaskSourcesInput struct {
	TaskID  string                `json:"taskId"`
	Sources []LongTaskSourceInput `json:"sources"`
}

// LongTaskLayer is the layer a task works on.
type LongTaskLayer struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// GraphID is the graph the layer belongs to (open the layer under it); "" for a layer of no graph.
	GraphID string `json:"graphId,omitempty"`
}

// LongTaskResult is what a task produced so far: its layer and the actors it created or changed
// (newest first, at most 20; the totals count all).
type LongTaskResult struct {
	Layer        *LongTaskLayer        `json:"layer,omitempty"`
	Actors       []LongTaskResultActor `json:"actors,omitempty"`
	ActorsTotal  int64                 `json:"actorsTotal,omitempty"`
	CreatedTotal int64                 `json:"createdTotal,omitempty"`
	// Links: what the task made outside the platform, at most 10 — kind pull_request, a pull or merge
	// request its git tool opened in the repository the person named.
	Links []LongTaskResultLink `json:"links,omitempty"`
}

// LongTaskResultLink is one thing a task made outside the platform: kind (pull_request), its https
// address and title.
type LongTaskResultLink struct {
	Kind  string `json:"kind"`
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

// LongTaskResultActor is one actor a task created (change created) or changed (updated).
type LongTaskResultActor struct {
	ID     string `json:"id"`
	Title  string `json:"title,omitempty"`
	FormID int64  `json:"formId,omitempty"`
	Change string `json:"change,omitempty"`
}

// LongTaskSource is one source of a draft or task as sim-api tracks it.
type LongTaskSource struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Status      string `json:"status"`
	DuplicateOf string `json:"duplicateOf,omitempty"`
}

// LongTaskEstimate is the draft's estimate. sim-api knows no kind: what is counted is the kind's
// estimate profile's. Rough: a guess — a size heuristic (the profile was not available) or the
// profile's own rough estimate.
type LongTaskEstimate struct {
	Seconds int64 `json:"seconds"`
	Rough   bool  `json:"rough"`
	// Entities: what the sources hold by kind, in the profile's order, in all and fitting the layer;
	// absent when a source was estimated by the heuristic.
	Entities []LongTaskEstimateEntity `json:"entities,omitempty"`
	// Notes: what the estimate profile says of its estimate, short.
	Notes string `json:"notes,omitempty"`
}

// LongTaskEstimateEntity is one kind of entity in a task's sources, as the kind's estimate profile
// names it (e.g. holes, forms, actors, accounts, transactions) with an optional Label for the
// person: how many there are and how many fit the layer.
type LongTaskEstimateEntity struct {
	Kind    string `json:"kind"`
	Label   string `json:"label,omitempty"`
	Total   int64  `json:"total"`
	Matched int64  `json:"matched"`
}

// LongTaskTemplate is a graph-installer template of a kind: its ref and title (the ref while
// graph-installer has not named it).
type LongTaskTemplate struct {
	Ref   string `json:"ref"`
	Title string `json:"title"`
}

// LongTaskTarget is what a draft writes into: the mode, the template (mode template) and the layer
// (the named one, or the new one once it is made; absent until then and for mode none).
type LongTaskTarget struct {
	Mode     string            `json:"mode"`
	Template *LongTaskTemplate `json:"template,omitempty"`
	Layer    *LongTaskLayer    `json:"layer,omitempty"`
}

// LongTaskDraft follows the brief's LongTaskDraft: nothing runs until the person confirms it.
type LongTaskDraft struct {
	DraftID  string           `json:"draftId"`
	Kind     string           `json:"kind"`
	Title    string           `json:"title"`
	Target   LongTaskTarget   `json:"target"`
	Sources  []LongTaskSource `json:"sources"`
	Estimate LongTaskEstimate `json:"estimate"`
	CapUSD   float64          `json:"capUsd"`
	// BudgetLeftUSD is what the person's own AI budget has left: the task spends it and stops when it
	// is used up, even below CapUSD. Absent: no limit, or not known now.
	BudgetLeftUSD *float64 `json:"budgetLeftUsd,omitempty"`
	ExpiresAt     int64    `json:"expiresAt"`
	// Estimating: Estimate is preliminary (the sources' size heuristic) while the kind's estimate
	// profile works on them in the background; its estimate comes to the card, not to this answer.
	// EstimateUntil (Unix ms) is how long the card waits for it.
	Estimating    bool  `json:"estimating,omitempty"`
	EstimateUntil int64 `json:"estimateUntil,omitempty"`
	// Params are the answers the draft took (absent: none).
	Params LongTaskParams `json:"params,omitempty"`
	// SecretsGiven are the ids of the kind's secret questions the person answered on the card; their
	// values are never returned. A required one not here is asked on the draft card before Confirm.
	SecretsGiven []string `json:"secretsGiven,omitempty"`
}

// LongTaskUsage is what the task has spent so far.
type LongTaskUsage struct {
	CostUSD float64 `json:"costUsd"`
}

// LongTask follows the brief's LongTask.
type LongTask struct {
	ID          string           `json:"id"`
	Kind        string           `json:"kind"`
	Title       string           `json:"title"`
	Status      string           `json:"status"`
	Stage       string           `json:"stage"`
	Percent     int64            `json:"percent"`
	Layer       *LongTaskLayer   `json:"layer,omitempty"`
	Result      *LongTaskResult  `json:"result,omitempty"`
	TaskActorID string           `json:"taskActorId"`
	Sources     []LongTaskSource `json:"sources"`
	Question    string           `json:"question,omitempty"`
	Usage       LongTaskUsage    `json:"usage"`
	CapUSD      float64          `json:"capUsd"`
	Report      string           `json:"report,omitempty"`
	Error       string           `json:"error,omitempty"`
	CreatedAt   int64            `json:"createdAt"`
	UpdatedAt   int64            `json:"updatedAt"`
	CanCancel   bool             `json:"canCancel"`
	// Params are the answers to the kind's questions the task was prepared or launched with (absent: none).
	Params LongTaskParams `json:"params,omitempty"`
}

// LongTaskList is one page of tasks.
type LongTaskList struct {
	List []LongTask `json:"list"`
}

// LongTaskMessageResult says how the message reached the task: steer (into the running iteration) or
// inbox (at the next one); Sources are only the sources this message added (its links and files).
type LongTaskMessageResult struct {
	Delivered string           `json:"delivered"`
	Sources   []LongTaskSource `json:"sources"`
}

// LongTaskSourcesResult are the task's sources after an add; a duplicate is skipped with duplicateOf.
type LongTaskSourcesResult struct {
	Sources []LongTaskSource `json:"sources"`
}

// maxLongTaskSources and maxLongTaskText are sim-api's bounds (service_ai_longtask/sources.go): a
// task's sources, and a text source's bytes after trimming.
const (
	maxLongTaskSources = 50
	maxLongTaskText    = 200000
)

// maxLongTaskAttachments bounds a message's files; maxLongTaskMessage is sim-api's bound on a
// message's bytes after trimming (service_ai_longtask Message).
const (
	maxLongTaskAttachments = 20
	maxLongTaskMessage     = 16 << 10
)

// longTaskSources checks the raw sources before any call, as sim-api does: 1..50 of them, each with
// exactly the field its kind names. It trims a text or url in place, as sim-api does, so the value
// sent is the one checked.
func longTaskSources(in []LongTaskSourceInput) error {
	if len(in) == 0 || len(in) > maxLongTaskSources {
		return errors.New("sources: 1..50 raw sources required (text, url or attachment)")
	}
	for i := range in {
		s := &in[i]
		s.Text, s.URL = strings.TrimSpace(s.Text), strings.TrimSpace(s.URL)
		set := 0
		for _, v := range []bool{s.Text != "", s.URL != "", s.AttachmentID != 0} {
			if v {
				set++
			}
		}
		ok := set == 1
		switch s.Kind {
		case "text":
			ok = ok && s.Text != "" && len(s.Text) <= maxLongTaskText && utf8.ValidString(s.Text)
		case "url":
			u, err := url.Parse(s.URL)
			ok = ok && err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && len(s.URL) <= 2048
		case "attachment":
			ok = ok && s.AttachmentID > 0
		default:
			ok = false
		}
		if !ok {
			return errors.New("sources[" + strconv.Itoa(i) + "]: each source is {kind: text, text} (at most 200000 bytes; all of a call under ~900 KiB: a longer text goes as a file the person attaches), {kind: url, url} " +
				"(http or https, no user info) or {kind: attachment, attachmentId} (a file of the request: its id from the request's " +
				"attachments), with only that field")
		}
	}
	return nil
}

// longTaskID accepts only a task id as sim-api writes it (a positive decimal, no sign or leading
// zero): sim-api reads the id as a number and answers with its canonical form, so "07" would act on
// task 7 and then fail the answer's identity check.
func longTaskID(id string) error {
	if n, err := strconv.ParseInt(id, 10, 64); err != nil || n < 1 || strconv.FormatInt(n, 10) != id {
		return errors.New("taskId required, exactly as long_task_list gives it (a number such as 7)")
	}
	return nil
}

// longTaskBadDraft starts the refusal of a prepare answer that is not the draft asked for: sim-api
// may already have put its card into the reply, so the person is told not to confirm it.
const longTaskBadDraft = "invalid ai/long_task/prepare result (a card may already be in the reply: tell the person not to " +
	"confirm it): "

// PrepareLongTask creates a draft through public ai/long_task/prepare: an estimate and a card with
// Confirm in the reply of the console turn. Only a console run token may prepare (refused
// otherwise); nothing runs and nothing is paid until the person confirms the card.
func (c *Client) PrepareLongTask(ctx context.Context, in LongTaskPrepareInput) (LongTaskDraft, error) {
	if e := consoleOnly(c); e != nil {
		return LongTaskDraft{}, e
	}
	if in.Kind == "" || len(in.Kind) > 64 || strings.TrimSpace(in.Kind) != in.Kind {
		return LongTaskDraft{}, errors.New("kind: the id of one of long_task_kinds")
	}
	if strings.TrimSpace(in.Title) == "" || utf8.RuneCountInString(in.Title) > 200 {
		return LongTaskDraft{}, errors.New("title: 1..200 characters required")
	}
	if e := in.Target.check(); e != nil {
		return LongTaskDraft{}, e
	}
	if e := longTaskSources(in.Sources); e != nil {
		return LongTaskDraft{}, e
	}
	if e := longTaskParams(in.Params); e != nil {
		return LongTaskDraft{}, e
	}
	type request struct {
		AccID string `json:"accId"`
		LongTaskPrepareInput
	}
	out, err := call[request, LongTaskDraft](ctx, c, "ai/long_task/prepare", request{c.workspace(), in})
	if err != nil {
		return LongTaskDraft{}, err
	}
	if out.DraftID == "" || out.Kind != in.Kind || len(out.Sources) == 0 {
		return LongTaskDraft{}, errors.New(longTaskBadDraft + "no draft for the kind sent")
	}
	if e := draftTarget(in.Target, out.Target); e != "" {
		return LongTaskDraft{}, errors.New(longTaskBadDraft + e)
	}
	if e := draftParams(in.Params, out.Params); e != "" {
		return LongTaskDraft{}, errors.New(longTaskBadDraft + e)
	}
	return out, nil
}

// draftTarget says how a draft's target is not the one sent ("" when it is): its mode, its template
// and its layer. Without one sent it is the kind's default, of a known mode.
func draftTarget(sent *LongTaskTargetIn, got LongTaskTarget) string {
	if !slices.Contains(contracts.LongTaskTargetModes, got.Mode) {
		return "no target of a known mode"
	}
	if sent == nil {
		return ""
	}
	if got.Mode != sent.Mode {
		return "not the target sent"
	}
	if sent.Template != "" && (got.Template == nil || got.Template.Ref != sent.Template) {
		return "not the template sent"
	}
	if sent.LayerID != "" && (got.Layer == nil || got.Layer.ID != sent.LayerID) {
		return "not the layer sent"
	}
	return ""
}

// draftParams says how a draft did not keep the answers sent ("" when it did): a sim-api before
// CE-16514 ignores params it does not know, so its draft would run on the kind's defaults instead
// of the person's answers. Only the keys are compared: sim-api keeps the values as checked.
func draftParams(sent, got LongTaskParams) string {
	if len(sent) == 0 {
		return ""
	}
	if !slices.Equal(slices.Sorted(maps.Keys(sent)), slices.Sorted(maps.Keys(got))) {
		return "the draft does not hold the answers sent (params): this Simulator does not take a function's answers yet " +
			"(a task from that card would run on the kind's defaults); ask the person whether the defaults will do before " +
			"preparing it again without params"
	}
	return ""
}

// GetLongTask reads one of the caller's tasks through public ai/long_task/get.
func (c *Client) GetLongTask(ctx context.Context, in LongTaskIDInput) (LongTask, error) {
	return c.longTaskByID(ctx, "ai/long_task/get", in)
}

// CancelLongTask cancels one of the caller's tasks through public ai/long_task/cancel: the run stops
// and its delegated credentials are revoked. What the task already wrote stays.
func (c *Client) CancelLongTask(ctx context.Context, in LongTaskIDInput) (LongTask, error) {
	return c.longTaskByID(ctx, "ai/long_task/cancel", in)
}

func (c *Client) longTaskByID(ctx context.Context, method string, in LongTaskIDInput) (LongTask, error) {
	if e := consoleOnly(c); e != nil {
		return LongTask{}, e
	}
	if e := longTaskID(in.TaskID); e != nil {
		return LongTask{}, e
	}
	type request struct {
		AccID string `json:"accId"`
		LongTaskIDInput
	}
	out, err := call[request, LongTask](ctx, c, method, request{c.workspace(), in})
	if err != nil {
		return LongTask{}, err
	}
	if out.ID != in.TaskID {
		return LongTask{}, errors.New("invalid " + method + " result: not the task asked for")
	}
	return out, nil
}

// ListLongTasks reads one page of the caller's tasks through public ai/long_task/list.
func (c *Client) ListLongTasks(ctx context.Context, in LongTaskListInput) (LongTaskList, error) {
	if e := consoleOnly(c); e != nil {
		return LongTaskList{}, e
	}
	if in.Status != nil && !validLongTaskStatus(in.Status) {
		return LongTaskList{}, errors.New(`status: ["active"], ["all"], or distinct statuses: ` + strings.Join(contracts.LongTaskStatuses, ", "))
	}
	if in.Limit == 0 {
		in.Limit = 20
	}
	if in.Limit < 1 || in.Limit > 50 || in.Offset < 0 {
		return LongTaskList{}, errors.New("limit 1..50 and a non-negative offset")
	}
	type request struct {
		AccID string `json:"accId"`
		LongTaskListInput
	}
	out, err := call[request, LongTaskList](ctx, c, "ai/long_task/list", request{c.workspace(), in})
	if err != nil {
		return LongTaskList{}, err
	}
	if int64(len(out.List)) > in.Limit || slices.ContainsFunc(out.List, func(t LongTask) bool { return t.ID == "" }) {
		return LongTaskList{}, errors.New("invalid ai/long_task/list result: more rows than limit, or a task without id")
	}
	if out.List == nil {
		out.List = []LongTask{}
	}
	return out, nil
}

// MessageLongTask sends the task agent a message through public ai/long_task/message: into the
// running iteration (steer) or at the next one (inbox); attached files become sources.
func (c *Client) MessageLongTask(ctx context.Context, in LongTaskMessageInput) (LongTaskMessageResult, error) {
	if e := consoleOnly(c); e != nil {
		return LongTaskMessageResult{}, e
	}
	if e := longTaskID(in.TaskID); e != nil {
		return LongTaskMessageResult{}, e
	}
	// sim-api counts the trimmed text's bytes (a Cyrillic letter is two): send it trimmed, checked so.
	if in.Text = strings.TrimSpace(in.Text); in.Text == "" || len(in.Text) > maxLongTaskMessage {
		return LongTaskMessageResult{}, errors.New("text: the message, 1..16384 bytes (UTF-8: about 8000 Cyrillic letters)")
	}
	if len(in.AttachmentIDs) > maxLongTaskAttachments || slices.ContainsFunc(in.AttachmentIDs, func(id int64) bool { return id < 1 }) {
		return LongTaskMessageResult{}, errors.New("attachmentIds: at most 20 uploaded file ids")
	}
	type request struct {
		AccID string `json:"accId"`
		LongTaskMessageInput
	}
	out, err := call[request, LongTaskMessageResult](ctx, c, "ai/long_task/message", request{c.workspace(), in})
	if err != nil {
		return LongTaskMessageResult{}, err
	}
	if out.Delivered != "steer" && out.Delivered != "inbox" {
		return LongTaskMessageResult{}, errors.New("invalid ai/long_task/message result: delivered is neither steer nor inbox")
	}
	return out, nil
}

// AddLongTaskSources adds raw sources to a task through public ai/long_task/source/add; a source
// with the same content as one the task has comes back skipped, with duplicateOf.
func (c *Client) AddLongTaskSources(ctx context.Context, in LongTaskSourcesInput) (LongTaskSourcesResult, error) {
	if e := consoleOnly(c); e != nil {
		return LongTaskSourcesResult{}, e
	}
	if e := longTaskID(in.TaskID); e != nil {
		return LongTaskSourcesResult{}, e
	}
	if e := longTaskSources(in.Sources); e != nil {
		return LongTaskSourcesResult{}, e
	}
	type request struct {
		AccID string `json:"accId"`
		LongTaskSourcesInput
	}
	out, err := call[request, LongTaskSourcesResult](ctx, c, "ai/long_task/source/add", request{c.workspace(), in})
	if err != nil {
		return LongTaskSourcesResult{}, err
	}
	if len(out.Sources) == 0 {
		return LongTaskSourcesResult{}, errors.New("invalid ai/long_task/source/add result: no sources")
	}
	return out, nil
}
