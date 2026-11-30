package publicapi

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/corezoid/simulator-ai/contracts"
)

// AI Console long tasks (sim-api ai/long_task/*, CE-16314): work that needs hours, the internet and
// many sources runs on a separate long Hermes, not in the console's own turn. The console agent only
// prepares a draft (an estimate and a card in its reply); the person starts the task with Confirm in
// that card, under their own session (ai/long_task/confirm is internal: a run token gets forbidden).
// The agent then reads the task, sends it messages and sources, or cancels it.

// LongTaskSourceInput is one raw source: exactly one of Text, URL or AttachmentID, as Kind says.
type LongTaskSourceInput struct {
	Kind         string `json:"kind"`
	Text         string `json:"text,omitempty"`
	URL          string `json:"url,omitempty"`
	AttachmentID int64  `json:"attachmentId,omitempty"`
}

// LongTaskPrepareInput is the long_task_prepare input; LayerID empty: a new layer from the template.
type LongTaskPrepareInput struct {
	Kind    string                `json:"kind"`
	Title   string                `json:"title"`
	LayerID string                `json:"layerId,omitempty"`
	Sources []LongTaskSourceInput `json:"sources"`
}

// LongTaskIDInput names one task (long_task_get, long_task_cancel).
type LongTaskIDInput struct {
	TaskID string `json:"taskId"`
}

// LongTaskListInput is one page of the caller's tasks. Status is "active" (the default), "all", or
// a list of statuses.
type LongTaskListInput struct {
	Status any   `json:"status,omitempty"`
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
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

// LongTaskLayer is the target layer; nil (absent) on a draft: a new layer from the kind's template.
type LongTaskLayer struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// LongTaskSource is one source of a draft or task as sim-api tracks it.
type LongTaskSource struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Status      string `json:"status"`
	DuplicateOf string `json:"duplicateOf,omitempty"`
}

// LongTaskEstimate is the draft's estimate; Rough: a size heuristic, not an estimation run.
type LongTaskEstimate struct {
	Seconds      int64   `json:"seconds"`
	USD          float64 `json:"usd"`
	Rough        bool    `json:"rough"`
	Holes        *int64  `json:"holes,omitempty"`
	Actors       *int64  `json:"actors,omitempty"`
	Accounts     *int64  `json:"accounts,omitempty"`
	Transactions *int64  `json:"transactions,omitempty"`
}

// LongTaskDraft follows the brief's LongTaskDraft: nothing runs until the person confirms it.
type LongTaskDraft struct {
	DraftID   string           `json:"draftId"`
	Kind      string           `json:"kind"`
	Title     string           `json:"title"`
	Layer     *LongTaskLayer   `json:"layer,omitempty"`
	Sources   []LongTaskSource `json:"sources"`
	Estimate  LongTaskEstimate `json:"estimate"`
	CapUSD    float64          `json:"capUsd"`
	ExpiresAt int64            `json:"expiresAt"`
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
}

// LongTaskList is one page of tasks.
type LongTaskList struct {
	List []LongTask `json:"list"`
}

// LongTaskMessageResult says how the message reached the task: steer (into the running segment) or
// inbox (at the next one); Sources are the task's sources after the message's files.
type LongTaskMessageResult struct {
	Delivered string           `json:"delivered"`
	Sources   []LongTaskSource `json:"sources"`
}

// LongTaskSourcesResult are the task's sources after an add; a duplicate is skipped with duplicateOf.
type LongTaskSourcesResult struct {
	Sources []LongTaskSource `json:"sources"`
}

// longTaskStatuses are the task statuses a list may name.
var longTaskStatuses = []string{"queued", "preparing", "running", "waiting_input", "completed", "failed", "canceled", "expired"}

const maxLongTaskSources = 20

// longTaskSources checks the raw sources before any call: 1..20 of them, each with exactly the field its
// kind names.
func longTaskSources(in []LongTaskSourceInput) error {
	if len(in) == 0 || len(in) > maxLongTaskSources {
		return errors.New("sources: 1..20 raw sources required (text, url or attachment)")
	}
	for _, s := range in {
		set := 0
		for _, v := range []bool{s.Text != "", s.URL != "", s.AttachmentID != 0} {
			if v {
				set++
			}
		}
		ok := set == 1
		switch s.Kind {
		case "text":
			ok = ok && strings.TrimSpace(s.Text) != "" && utf8.RuneCountInString(s.Text) <= 100000
		case "url":
			u, err := url.Parse(s.URL)
			ok = ok && err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && len(s.URL) <= 2048
		case "attachment":
			ok = ok && s.AttachmentID > 0
		default:
			ok = false
		}
		if !ok {
			return errors.New("each source is {kind: text, text} (at most 100000 characters), {kind: url, url} (http or https) " +
				"or {kind: attachment, attachmentId} (attachment_upload gives it), with only that field")
		}
	}
	return nil
}

func longTaskID(id string) error {
	if !validID(id) {
		return errors.New("taskId required: long_task_list gives it")
	}
	return nil
}

// PrepareLongTask creates a draft through public ai/long_task/prepare: an estimate and a card with
// Confirm in the reply of the console turn. Only a console run token may prepare (forbidden
// otherwise); nothing runs and nothing is paid until the person confirms the card.
func (c *Client) PrepareLongTask(ctx context.Context, in LongTaskPrepareInput) (LongTaskDraft, error) {
	if e := consoleOnly(c); e != nil {
		return LongTaskDraft{}, e
	}
	if !slices.Contains(contracts.LongTaskKinds, in.Kind) {
		return LongTaskDraft{}, errors.New("kind must be one of long_task_kinds: " + strings.Join(contracts.LongTaskKinds, ", "))
	}
	if !validTitle(in.Title, false) {
		return LongTaskDraft{}, errors.New("title: 1..1000 characters required")
	}
	if in.LayerID != "" && !validID(in.LayerID) {
		return LongTaskDraft{}, errors.New("layerId: an existing layer's id, or leave it out for a new layer from the template")
	}
	if e := longTaskSources(in.Sources); e != nil {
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
		return LongTaskDraft{}, errors.New("invalid ai/long_task/prepare result: no draft for the kind sent")
	}
	return out, nil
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
	switch s := in.Status.(type) {
	case nil:
	case string:
		if s != "active" && s != "all" {
			return LongTaskList{}, errors.New("status: active, all or a list of statuses")
		}
	case []any:
		names := make([]string, 0, len(s))
		for _, v := range s {
			name, _ := v.(string)
			if !slices.Contains(longTaskStatuses, name) {
				return LongTaskList{}, errors.New("status list: " + strings.Join(longTaskStatuses, ", "))
			}
			names = append(names, name)
		}
		if len(names) == 0 {
			return LongTaskList{}, errors.New("status list: at least one status")
		}
		in.Status = names
	default:
		return LongTaskList{}, errors.New("status: active, all or a list of statuses")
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
	if out.List == nil {
		out.List = []LongTask{}
	}
	return out, err
}

// MessageLongTask sends the task agent a message through public ai/long_task/message: into the
// running segment (steer) or at the next one (inbox); attached files become sources.
func (c *Client) MessageLongTask(ctx context.Context, in LongTaskMessageInput) (LongTaskMessageResult, error) {
	if e := consoleOnly(c); e != nil {
		return LongTaskMessageResult{}, e
	}
	if e := longTaskID(in.TaskID); e != nil {
		return LongTaskMessageResult{}, e
	}
	if strings.TrimSpace(in.Text) == "" || utf8.RuneCountInString(in.Text) > 10000 {
		return LongTaskMessageResult{}, errors.New("text: the message, 1..10000 characters")
	}
	if len(in.AttachmentIDs) > maxLongTaskSources || slices.ContainsFunc(in.AttachmentIDs, func(id int64) bool { return id < 1 }) {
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
