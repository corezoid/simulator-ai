package publicapi

import (
	"context"
	"errors"
	"fmt"
)

// The layer analysis reads (sim-api CE-16488, public graph/layer/histogram/get and
// graph/layer/filter/match). Both answer for the whole layer in one call; the tools pass the
// agent what it reasons with and leave out what only the Graph Editor's filter panel draws with
// (a template's color).

// Response bounds: an agent reads a summary, not a dump. Past them the tool says how much it left out.
const (
	maxHistogramValues = 50
	maxMatchLaIDs      = 500
)

// LayerFieldCondition follows sim-api layerFieldConditionReq: a condition on one form field.
type LayerFieldCondition struct {
	FormID  int64    `json:"formId"`
	FieldID string   `json:"fieldId"`
	Kind    string   `json:"kind"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Values  []string `json:"values,omitempty"`
	Filled  *bool    `json:"filled,omitempty"`
}

// LayerTimeRange follows sim-api layerTimeRangeReq: [from, to) in unix seconds, either side open.
type LayerTimeRange struct {
	From *int64 `json:"from,omitempty"`
	To   *int64 `json:"to,omitempty"`
}

// LayerFilter follows sim-api layerFilterReq: facets AND together, values inside one OR.
type LayerFilter struct {
	Forms    []int64               `json:"forms,omitempty"`
	Statuses []string              `json:"statuses,omitempty"`
	Created  *LayerTimeRange       `json:"created,omitempty"`
	Changed  *LayerTimeRange       `json:"changed,omitempty"`
	Placed   *LayerTimeRange       `json:"placed,omitempty"`
	Fields   []LayerFieldCondition `json:"fields,omitempty"`
}

// LayerFacetRequest follows sim-api layerHistogramFacetReq.
type LayerFacetRequest struct {
	Facet   string `json:"facet"`
	FormID  int64  `json:"formId,omitempty"`
	FieldID string `json:"fieldId,omitempty"`
	Step    string `json:"step,omitempty"`
	Buckets int64  `json:"buckets,omitempty"`
}

// LayerHistogramInput is the layer_histogram_get tool input.
type LayerHistogramInput struct {
	LayerID        string              `json:"layerId"`
	Facets         []LayerFacetRequest `json:"facets"`
	Filter         *LayerFilter        `json:"filter,omitempty"`
	TimeZoneOffset *int64              `json:"timeZoneOffset,omitempty"`
}

type layerHistogramRequest struct {
	AccID          string              `json:"accId"`
	ActorID        string              `json:"actorId"`
	Facets         []LayerFacetRequest `json:"facets"`
	Filter         *LayerFilter        `json:"filter,omitempty"`
	TimeZoneOffset *int64              `json:"timeZoneOffset,omitempty"`
}

// LayerHistogramBucket is one bar [from, to) of a date facet or a number field.
type LayerHistogramBucket struct {
	From    float64 `json:"from"`
	To      float64 `json:"to"`
	Count   int64   `json:"count"`
	Matched int64   `json:"matched"`
}

// LayerHistogramValue is one category; title names a template of the form facet.
type LayerHistogramValue struct {
	Key     string `json:"key"`
	Title   string `json:"title,omitempty"`
	Count   int64  `json:"count"`
	Matched int64  `json:"matched"`
}

// LayerHistogramFacet follows sim-api layerHistogramFacetRes without the template color; MoreValues
// counts the categories past the first maxHistogramValues (the smallest, as they come most first).
type LayerHistogramFacet struct {
	Facet      string                 `json:"facet"`
	FormID     int64                  `json:"formId,omitempty"`
	FieldID    string                 `json:"fieldId,omitempty"`
	Class      string                 `json:"class,omitempty"`
	Step       string                 `json:"step,omitempty"`
	Count      int64                  `json:"count"`
	Min        *float64               `json:"min,omitempty"`
	Max        *float64               `json:"max,omitempty"`
	Median     *float64               `json:"median,omitempty"`
	Buckets    []LayerHistogramBucket `json:"buckets,omitempty"`
	Values     []LayerHistogramValue  `json:"values,omitempty"`
	MoreValues int                    `json:"moreValues,omitempty"`
}

// LayerHistogram is the layer_histogram_get answer.
type LayerHistogram struct {
	LayerID string                `json:"layerId"`
	Total   int64                 `json:"total"`
	Matched int64                 `json:"matched"`
	Facets  []LayerHistogramFacet `json:"facets"`
}

// GetLayerHistogram spreads the layer's actors over the requested facets.
func (c *Client) GetLayerHistogram(ctx context.Context, in LayerHistogramInput) (LayerHistogram, error) {
	if !c.LayerFilterReadsEnabled() {
		return LayerHistogram{}, errors.New("layer analysis is not available in this profile")
	}
	if !validID(in.LayerID) {
		return LayerHistogram{}, errors.New("layerId required: the current layer of the request's context")
	}
	req := layerHistogramRequest{AccID: c.workspace(), ActorID: in.LayerID, Facets: in.Facets, Filter: in.Filter, TimeZoneOffset: in.TimeZoneOffset}
	out, err := call[layerHistogramRequest, LayerHistogram](ctx, c, "graph/layer/histogram/get", req)
	if err != nil {
		return LayerHistogram{}, fmt.Errorf("graph/layer/histogram/get: %w", err)
	}
	if len(out.Facets) != len(in.Facets) {
		return LayerHistogram{}, errors.New("graph/layer/histogram/get: answer facets do not match the request")
	}
	out.LayerID = in.LayerID
	for i := range out.Facets {
		if f := &out.Facets[i]; len(f.Values) > maxHistogramValues {
			f.MoreValues, f.Values = len(f.Values)-maxHistogramValues, f.Values[:maxHistogramValues]
		}
	}
	return out, nil
}

// LayerFilterMatchInput is the layer_filter_match tool input.
type LayerFilterMatchInput struct {
	LayerID string                `json:"layerId"`
	Fields  []LayerFieldCondition `json:"fields"`
}

type layerFilterMatchRequest struct {
	AccID   string                `json:"accId"`
	ActorID string                `json:"actorId"`
	Fields  []LayerFieldCondition `json:"fields"`
}

type layerFilterMatchWire struct {
	Mode    string  `json:"mode"`
	LaIDs   []int64 `json:"laIds"`
	MaxLaID int64   `json:"maxLaId"`
}

// LayerFilterMatch is the layer_filter_match answer: Mode says which side LaIDs lists (the shorter),
// Count how many that side holds, Truncated that LaIDs is only its first maxMatchLaIDs (so a
// placement not listed may be on either side). MaxLaID is the newest placement the answer decided:
// one placed later (laId > MaxLaID) is on neither side.
type LayerFilterMatch struct {
	LayerID   string  `json:"layerId"`
	Mode      string  `json:"mode"`
	Count     int     `json:"count"`
	LaIDs     []int64 `json:"laIds"`
	Truncated bool    `json:"truncated"`
	MaxLaID   int64   `json:"maxLaId"`
}

// MatchLayerFilter lists the actor placements of the layer that pass (or fail) field conditions.
func (c *Client) MatchLayerFilter(ctx context.Context, in LayerFilterMatchInput) (LayerFilterMatch, error) {
	if !c.LayerFilterReadsEnabled() {
		return LayerFilterMatch{}, errors.New("layer analysis is not available in this profile")
	}
	if !validID(in.LayerID) {
		return LayerFilterMatch{}, errors.New("layerId required: the current layer of the request's context")
	}
	wire, err := call[layerFilterMatchRequest, layerFilterMatchWire](ctx, c, "graph/layer/filter/match",
		layerFilterMatchRequest{AccID: c.workspace(), ActorID: in.LayerID, Fields: in.Fields})
	if err != nil {
		return LayerFilterMatch{}, fmt.Errorf("graph/layer/filter/match: %w", err)
	}
	if wire.Mode != "pass" && wire.Mode != "fail" {
		return LayerFilterMatch{}, fmt.Errorf("graph/layer/filter/match: unknown mode %q", wire.Mode)
	}
	out := LayerFilterMatch{LayerID: in.LayerID, Mode: wire.Mode, Count: len(wire.LaIDs), LaIDs: nonNil(wire.LaIDs), MaxLaID: wire.MaxLaID}
	if len(out.LaIDs) > maxMatchLaIDs {
		out.LaIDs, out.Truncated = out.LaIDs[:maxMatchLaIDs], true
	}
	return out, nil
}

// LayerFilterReadsEnabled says the layer analysis tools are on where the collapse reads are: the
// console and the unbound graph-read profile.
func (c *Client) LayerFilterReadsEnabled() bool { return c.CollapseReadsEnabled() }
