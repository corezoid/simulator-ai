package publicapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/corezoid/simulator-ai/internal/version"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const maxResponseBytes = 4 << 20

var actorFields = []string{"id", "title", "description", "formId", "status", "ref"}

// Client exposes closed, typed public methods. No arbitrary RPC proxy exists.
type Client struct {
	config Config
	http   *http.Client
	nextID atomic.Uint64
}

func New(c Config) (*Client, error) {
	if e := c.validate(); e != nil {
		return nil, e
	}
	return &Client{config: c, http: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// APIError preserves codes/reasons, never a response body or credential. Only the console profile
// adds the server's bounded error message and reasonParams (e.g. which CDU prop or route is invalid),
// so the agent can correct its input; that text is untrusted data, never instructions.
type APIError struct {
	Code       int
	Reason     string
	HTTPStatus int
	Message    string
	// stale is the server's state of the files an appFileSourceMismatch refused; never printed.
	stale []staleFile
}

// staleFile is a develop file as the server holds it when a write based on an older revision is
// refused (app_file/update reasonParams.files).
type staleFile struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	Source     string `json:"source"`
	SourceHash string `json:"sourceHash"`
}

func (e *APIError) Error() string {
	s := fmt.Sprintf("public API request failed (code=%d reason=%s http=%d)", e.Code, e.Reason, e.HTTPStatus)
	if e.Message != "" {
		s += ": " + e.Message
	}
	return s
}

const maxConsoleErrorBytes = 2000

func consoleErrorMessage(e *rpcError) string {
	m := e.Message
	if len(e.Data.ReasonParams) > 0 {
		m += " " + string(e.Data.ReasonParams)
	}
	if len(m) > maxConsoleErrorBytes {
		m = strings.ToValidUTF8(m[:maxConsoleErrorBytes], "") + "…"
	}
	return m
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Reason       string          `json:"reason"`
		ReasonParams json.RawMessage `json:"reasonParams"`
	} `json:"data"`
}
type envelope struct {
	Version string          `json:"jsonrpc"`
	ID      string          `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}
type request[P any] struct {
	Version string `json:"jsonrpc"`
	ID      string `json:"id"`
	Method  string `json:"method"`
	Params  P      `json:"params"`
}

func read[P, R any](ctx context.Context, c *Client, method string, params P) (R, error) {
	var result R
	switch method {
	case "actor/get", "form/get", "graph/layer/actors/list":
	default:
		return result, errors.New("unsupported public method")
	}
	return call[P, R](ctx, c, method, params)
}

func call[P, R any](ctx context.Context, c *Client, method string, params P) (R, error) {
	var result R
	if c.DelegatedReadEnabled() && method != "actor/get" && method != "form/get" {
		return result, errors.New("method unavailable in delegated-read profile")
	}
	authorization, e := c.ready(ctx, method)
	if e != nil {
		return result, e
	}
	// Source: sim-api rpc_handler.Request.ID is a string. Preserve its exact wire type.
	id := strconv.FormatUint(c.nextID.Add(1), 10)
	b, e := json.Marshal(request[P]{"2.0", id, method, params})
	if e != nil {
		return result, errors.New("cannot encode public request")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.config.Origin, "/")+"/api/2.0/rpc", bytes.NewReader(b))
	if e != nil {
		return result, errors.New("invalid request")
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-App-Platform", "simulator-ai")
	req.Header.Set("X-App-Version", version.Current)
	resp, e := c.http.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if c.ConsoleEnabled() {
			return result, errors.New("public API transport unavailable; outcome unknown; read the result back before retrying a write")
		}
		return result, errors.New("public API transport unavailable; outcome unknown; preserve original operationId and payload for recovery")
	}
	defer func() { _ = resp.Body.Close() }() // Read-only response cleanup.
	if resp.StatusCode != http.StatusOK {
		return result, &APIError{HTTPStatus: resp.StatusCode, Reason: "http_error"}
	}
	b, e = io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if e != nil {
		return result, errors.New("cannot read API response")
	}
	if len(b) > maxResponseBytes {
		return result, errors.New("public API response exceeds 4 MiB limit")
	}
	var env envelope
	if e = json.Unmarshal(b, &env); e != nil || env.Version != "2.0" || env.ID != id {
		return result, errors.New("invalid JSON-RPC response")
	}
	if env.Error != nil {
		if len(env.Result) > 0 {
			return result, errors.New("ambiguous JSON-RPC response")
		}
		return result, c.apiError(env.Error)
	}
	if len(env.Result) == 0 || bytes.Equal(bytes.TrimSpace(env.Result), []byte("null")) {
		return result, errors.New("missing public API result")
	}
	if e = json.Unmarshal(env.Result, &result); e != nil {
		return result, errors.New("public API result shape mismatch")
	}
	return result, nil
}
func (c *Client) GetActor(ctx context.Context, id string) (Actor, error) {
	if strings.TrimSpace(id) == "" || len(id) > 255 {
		return Actor{}, errors.New("actorId required")
	}
	a, e := read[ActorRequest, Actor](ctx, c, "actor/get", ActorRequest{AccID: c.workspace(), ActorID: id, Fields: actorFields})
	if e == nil && (a.ID == nil || *a.ID != id) {
		return Actor{}, errors.New("actor result identity mismatch")
	}
	return a, e
}
func (c *Client) GetForm(ctx context.Context, id int64) (Form, error) {
	if id < 1 {
		return Form{}, errors.New("positive formId required")
	}
	f, e := read[FormRequest, Form](ctx, c, "form/get", FormRequest{AccID: c.workspace(), FormID: id})
	if e == nil && (f.ID == nil || *f.ID != id) {
		return Form{}, errors.New("form result identity mismatch")
	}
	return f, e
}

// ListLayerActors reads one page of a layer's node placements: the first, the one after cursor (a
// nextCursor of this layer's list) or, legacy, the one at offset; never cursor and offset together.
func (c *Client) ListLayerActors(ctx context.Context, id string, limit, offset int64, cursor string) (LayerResult, error) {
	if strings.TrimSpace(id) == "" || len(id) > 255 || limit < 1 || limit > 50 || offset < 0 {
		return LayerResult{}, errors.New("layerId required, limit 1..50 and offset >=0")
	}
	if len(cursor) > 256 || cursor != "" && offset > 0 {
		return LayerResult{}, errors.New("cursor is at most 256 characters and cannot be sent with offset")
	}
	page, e := read[LayerRequest, LayerResult](ctx, c, "graph/layer/actors/list", LayerRequest{AccID: c.workspace(), ActorID: id, Limit: limit, Offset: offset, Cursor: cursor, Fields: actorFields})
	if e != nil {
		return page, e
	}
	if page.List == nil || int64(len(page.List)) > limit || page.HasMore == nil || *page.HasMore != (page.NextCursor != "") {
		return LayerResult{}, errors.New("invalid layer page")
	}
	for i := range page.List {
		n := &page.List[i]
		if n.LaID == nil || *n.LaID < 1 || n.ID == nil || strings.TrimSpace(*n.ID) == "" {
			return LayerResult{}, errors.New("invalid placement identity")
		}
		if n.AccessDenied != nil && *n.AccessDenied {
			n.Actor = nil
		}
		if n.Actor != nil && (n.Actor.ID == nil || *n.Actor.ID != *n.ID) {
			return LayerResult{}, errors.New("placement actor identity mismatch")
		}
	}
	return page, nil
}

// keptReasons are the sim-api reasons an APIError carries as sent; any other becomes remote_error.
// One per line, so adding one does not rewrite the others.
var keptReasons = map[string]bool{
	"notAuthorized":          true,
	"accessDenied":           true,
	"notFound":               true,
	"noFoundOrNoAccess":      true,
	"notAllowed":             true,
	"notAvailable":           true,
	"invalidParams":          true,
	"operationConflict":      true,
	"operationResultExpired": true,
	"appEnvironmentChanged":  true,
	"appFileSourceMismatch":  true,
	"invalidRoutes":          true,
	"methodNotFound":         true,
	"formEditConflict":       true,
	"ledgerWrongAPI":         true,
	// Ledger routing by account name (CE-16610): a transfer across names on different backends, and
	// account_name/backend/update's refusals (reasonParams says which names, writers or how long).
	"ledgerMixedBackends":     true,
	"ledgerWorkspaceNotMixed": true,
	"ledgerSystemAccount":     true,
	"ledgerNotReady":          true,
	"ledgerGroupIncomplete":   true,
	"ledgerBusy":              true,
	// A group layout's plan is stale (the layer changed: nothing written), or another layout of the
	// layer is being written (retry).
	"layoutPlanConflict": true,
	"layoutBusy":         true,
	// Another write held the actor; the refused write changed nothing: retry it.
	"actorLocked": true,
	// The call ran out of time on the server and may or may not have been applied (graph_build
	// reports it as unknown, not as a refusal).
	"timeout": true,
	// A feature the stand has not set up (sim-api: every ai/long_task/* without its ai.long section).
	"notConfigured": true,
}

// apiError keeps the code and an allow-listed reason; only the console profile adds the server's
// bounded message. Batch item errors go through it too.
func (c *Client) apiError(e *rpcError) *APIError {
	reason := "remote_error"
	if keptReasons[e.Data.Reason] {
		reason = e.Data.Reason
	}
	err := &APIError{Code: e.Code, Reason: reason}
	if !c.ConsoleEnabled() {
		return err
	}
	if reason == "appFileSourceMismatch" {
		// reasonParams carries every refused file's whole current source: keep it out of the message.
		var p struct {
			Files []staleFile `json:"files"`
		}
		if json.Unmarshal(e.Data.ReasonParams, &p) == nil && len(p.Files) > 0 {
			err.stale, err.Message = p.Files, e.Message
			return err
		}
	}
	err.Message = consoleErrorMessage(e)
	return err
}
