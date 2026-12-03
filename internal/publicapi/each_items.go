package publicapi

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
)

// itemResult is one item of a non-atomic batch: its result or its error.
type itemResult struct {
	raw json.RawMessage
	err *APIError
}

// eachItems sends batches of eachChunk items, eachInFlight at once.
//
// sim-api runs the reads of one batch four at a time and stops a batch at its 25 s budget. A card
// read (actor/context/get) takes 0.3–0.5 s, so the 100-item batches this used to send took 10 s each
// with no slow item and 25 s with one, one after another: layer_digest spent 81 s of a 98 s turn on
// four of them (prod 2026-12-02). Smaller batches in flight together spread over the pods, and a slow
// item holds up only its own batch. One call runs at most eachInFlight × 4 (sim-api's reads per batch)
// = 16 reads at once, over eachChunk × eachInFlight = 100 items in flight.
const (
	eachChunk    = 25
	eachInFlight = 4
)

// eachItems runs one method per item in non-atomic public batches (reads: one item's refusal leaves
// the others) and answers the items in order. A batch that fails as a whole fails the call and stops
// the batches not yet sent.
func (c *Client) eachItems(ctx context.Context, method string, params []any) ([]itemResult, error) {
	out := make([]itemResult, len(params))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg    sync.WaitGroup
		once  sync.Once
		first error
	)
	sem := make(chan struct{}, eachInFlight)
	for start := 0; start < len(params) && ctx.Err() == nil; start += eachChunk {
		end := min(start+eachChunk, len(params))
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			if err := c.eachBatch(ctx, method, params[start:end], out[start:end]); err != nil {
				once.Do(func() { first = err; cancel() })
			}
		})
	}
	wg.Wait()
	if first != nil {
		return nil, first
	}
	if err := ctx.Err(); err != nil { // the caller gave up before every batch was sent
		return nil, err
	}
	return out, nil
}

// eachBatch sends one batch of params and writes its items into out, which is as long as params.
func (c *Client) eachBatch(ctx context.Context, method string, params []any, out []itemResult) error {
	req := atomicRequest{List: make([]atomicItem, len(params))}
	for i, p := range params {
		req.List[i] = atomicItem{ID: strconv.Itoa(i), Method: method, Params: p}
	}
	wire, err := call[atomicRequest, atomicWire](ctx, c, "batch", req)
	if err != nil {
		return err
	}
	if len(wire.List) != len(params) {
		return errors.New("batch returned a different number of items")
	}
	for i, item := range wire.List {
		out[i] = itemResult{raw: item.Result}
		if item.Error != nil {
			out[i] = itemResult{err: c.apiError(item.Error)}
		}
	}
	return nil
}
