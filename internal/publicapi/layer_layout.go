package publicapi

import (
	"context"
	"errors"
	"fmt"
)

// A group layout (sim-api CE-16489) puts a layer's plain actors into one block per form, status or
// field value, nothing overlapping: graph/layer/layout/plan computes it and writes nothing,
// graph/layer/layout/apply writes exactly a planned one (by its planHash) and answers a layoutId,
// graph/layer/layout/revert undoes it within 24 hours (reverting a revert redoes it). Pinned,
// open, State-inner, graphic and unseen placements stay where they are.

// LayoutGroupBy is what makes a group (sim-api e_graph layout groupBy): kind form, status, or field
// with the form (formId) and the field id (key).
type LayoutGroupBy struct {
	Kind   string `json:"kind"`
	FormID int64  `json:"formId,omitempty"`
	Key    string `json:"key,omitempty"`
}

// LayoutScope narrows a layout to these placements; the rest of the layer stays as obstacles.
type LayoutScope struct {
	LaIDs []int64 `json:"laIds"`
}

// LayerLayoutInput is layer_layout's input. Without Apply it only plans (a dry run).
type LayerLayoutInput struct {
	LayerID  string        `json:"layerId"`
	GroupBy  LayoutGroupBy `json:"groupBy"`
	Scope    *LayoutScope  `json:"scope,omitempty"`
	Density  string        `json:"density,omitempty"`
	Arrange  string        `json:"arrange,omitempty"`
	Apply    bool          `json:"apply,omitempty"`
	PlanHash string        `json:"planHash,omitempty"`
}

// layoutRequest is the params of plan (with Fields) and apply (with PlanHash).
type layoutRequest struct {
	AccID     string        `json:"accId"`
	ActorID   string        `json:"actorId"`
	Algorithm string        `json:"algorithm"`
	GroupBy   LayoutGroupBy `json:"groupBy"`
	Scope     *LayoutScope  `json:"scope,omitempty"`
	Density   string        `json:"density,omitempty"`
	Arrange   string        `json:"arrange,omitempty"`
	Fields    []string      `json:"fields,omitempty"`
	PlanHash  string        `json:"planHash,omitempty"`
}

// layoutSummaryFields is the plan projection the tools ask for: never moves (every moved
// placement's coordinates) and never a block's box, which the model has no use for.
var layoutSummaryFields = []string{"planHash", "total", "moved", "fixed", "groups"}

// LayoutGroup is one block of a plan: its key (form id, status or field value; "" for none,
// "__other__" for the smallest groups merged past 24), label (empty for those two) and size.
type LayoutGroup struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// LayoutPlan is a plan's summary: total placements in scope with a position, how many move, how
// many stay (fixed) and the groups in the order they were placed.
type LayoutPlan struct {
	PlanHash string        `json:"planHash"`
	Total    int           `json:"total"`
	Moved    int           `json:"moved"`
	Fixed    int           `json:"fixed"`
	Groups   []LayoutGroup `json:"groups"`
}

// LayerLayout is layer_layout's answer: the plan summary (a dry run, or the fresh plan after a
// conflict) and, when written, the layoutId that reverts it. Moved counts
// placements actually moved (0 unless Applied); plan.moved is how many the plan moves.
type LayerLayout struct {
	Applied  bool        `json:"applied"`
	Conflict bool        `json:"conflict,omitempty"`
	LayoutID string      `json:"layoutId,omitempty"`
	Moved    int         `json:"moved"`
	Plan     *LayoutPlan `json:"plan,omitempty"`
	Note     string      `json:"note"`
}

type layoutApplied struct {
	LayoutID string `json:"layoutId"`
	Moved    int    `json:"moved"`
}

// LayoutRevertInput names the layout to undo (or a revert to redo).
type LayoutRevertInput struct {
	LayerID  string `json:"layerId"`
	LayoutID string `json:"layoutId"`
}

type layoutRevertRequest struct {
	AccID    string `json:"accId"`
	ActorID  string `json:"actorId"`
	LayoutID string `json:"layoutId"`
}

// LayoutReverted is a revert's answer: its own layoutId (reverting it redoes the layout), the
// placements moved back and those left where they are (moved or removed since).
type LayoutReverted struct {
	LayoutID string `json:"layoutId"`
	Restored int    `json:"restored"`
	Skipped  int    `json:"skipped"`
}

const (
	layoutDryRunNote = "Dry run: nothing moved. Show the user the groups and counts; with their yes call layer_layout again " +
		"with the same arguments, apply true and this planHash."
	layoutConflictNote = "The layer changed since that plan: nothing moved. plan is the layout the layer allows now: review it " +
		"with the user, then call layer_layout again with apply true and its planHash."
	layoutAppliedNote = "Laid out. layer_layout_revert with this layoutId undoes it within 24 hours."
)

func (c *Client) layoutRequest(in LayerLayoutInput) (layoutRequest, error) {
	if !validID(in.LayerID) {
		return layoutRequest{}, errors.New("layerId required: the current layer of the request's context")
	}
	if in.GroupBy.Kind == "field" && (in.GroupBy.FormID < 1 || in.GroupBy.Key == "") {
		return layoutRequest{}, errors.New("groupBy kind field needs formId (the template) and key (the field id)")
	}
	if in.GroupBy.Kind != "field" && (in.GroupBy.FormID != 0 || in.GroupBy.Key != "") {
		return layoutRequest{}, errors.New("groupBy formId and key go only with kind field")
	}
	return layoutRequest{AccID: c.workspace(), ActorID: in.LayerID, Algorithm: "groups", GroupBy: in.GroupBy, Scope: in.Scope,
		Density: in.Density, Arrange: in.Arrange}, nil
}

func (c *Client) planLayout(ctx context.Context, req layoutRequest) (*LayoutPlan, error) {
	req.Fields, req.PlanHash = layoutSummaryFields, ""
	plan, err := call[layoutRequest, LayoutPlan](ctx, c, "graph/layer/layout/plan", req)
	if err != nil {
		return nil, err
	}
	if plan.PlanHash == "" {
		return nil, errors.New("graph/layer/layout/plan answered no planHash")
	}
	if plan.Groups == nil {
		plan.Groups = []LayoutGroup{}
	}
	return &plan, nil
}

// LayerLayout plans a group layout (a dry run) or, with Apply, writes the plan the user saw (its
// planHash). A layer changed since the plan writes nothing and answers the fresh plan.
func (c *Client) LayerLayout(ctx context.Context, in LayerLayoutInput) (LayerLayout, error) {
	if !c.ParityAllowed("graph/layer/layout/plan") {
		return LayerLayout{}, errors.New("graph/layer/layout/plan is not available in this profile")
	}
	req, err := c.layoutRequest(in)
	if err != nil {
		return LayerLayout{}, err
	}
	if in.PlanHash != "" && !in.Apply {
		return LayerLayout{}, errors.New("planHash goes with apply true; a dry run plans afresh")
	}
	if !in.Apply {
		plan, err := c.planLayout(ctx, req)
		if err != nil {
			return LayerLayout{}, err
		}
		return LayerLayout{Plan: plan, Note: layoutDryRunNote}, nil
	}
	// apply writes only a plan the user was shown: what was previewed is what lands.
	if in.PlanHash == "" {
		return LayerLayout{}, errors.New("apply needs the planHash of a dry run the user saw: call layer_layout without apply first")
	}
	if !c.ParityAllowed("graph/layer/layout/apply") {
		return LayerLayout{}, errors.New("graph/layer/layout/apply is not available in this profile")
	}
	req.PlanHash = in.PlanHash
	applied, err := call[layoutRequest, layoutApplied](ctx, c, "graph/layer/layout/apply", req)
	var api *APIError
	if errors.As(err, &api) && api.Reason == "layoutPlanConflict" {
		fresh, e := c.planLayout(ctx, req)
		if e != nil {
			return LayerLayout{}, fmt.Errorf("the layer changed since the plan (nothing moved), and planning again failed: %w", e)
		}
		return LayerLayout{Conflict: true, Plan: fresh, Note: layoutConflictNote}, nil
	}
	if err != nil {
		return LayerLayout{}, err
	}
	if applied.LayoutID == "" {
		return LayerLayout{}, errors.New("graph/layer/layout/apply answered no layoutId")
	}
	return LayerLayout{Applied: true, LayoutID: applied.LayoutID, Moved: applied.Moved, Note: layoutAppliedNote}, nil
}

// RevertLayerLayout undoes a layout (or redoes one, given a revert's layoutId).
func (c *Client) RevertLayerLayout(ctx context.Context, in LayoutRevertInput) (LayoutReverted, error) {
	if !c.ParityAllowed("graph/layer/layout/revert") {
		return LayoutReverted{}, errors.New("graph/layer/layout/revert is not available in this profile")
	}
	if !validID(in.LayerID) {
		return LayoutReverted{}, errors.New("layerId required: the layer the layout was applied to")
	}
	out, err := call[layoutRevertRequest, LayoutReverted](ctx, c, "graph/layer/layout/revert",
		layoutRevertRequest{AccID: c.workspace(), ActorID: in.LayerID, LayoutID: in.LayoutID})
	if err != nil {
		return LayoutReverted{}, err
	}
	if out.LayoutID == "" {
		return LayoutReverted{}, errors.New("graph/layer/layout/revert answered no layoutId")
	}
	return out, nil
}
