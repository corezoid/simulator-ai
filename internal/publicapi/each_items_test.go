package publicapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type batchCall struct {
	ID     string `json:"id"`
	Params struct {
		List []struct {
			ID     string          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		} `json:"list"`
	} `json:"params"`
}

// eachItems sends batches of at most eachChunk items, at most eachInFlight at once, and answers every
// item in the order asked, its result or its own error (prod 2026-12-02: four 100-card batches one
// after another took 81 s of a 98 s turn).
func TestEachItemsBatchesInFlight(t *testing.T) {
	var inFlight, peak atomic.Int32
	var mu sync.Mutex
	var sizes []int
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		n := inFlight.Add(1)
		defer inFlight.Add(-1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		var q batchCall
		_ = json.NewDecoder(r.Body).Decode(&q)
		mu.Lock()
		sizes = append(sizes, len(q.Params.List))
		mu.Unlock()
		time.Sleep(20 * time.Millisecond) // long enough for the batches to overlap
		items := make([]string, len(q.Params.List))
		for i, item := range q.Params.List {
			var p struct{ N int }
			_ = json.Unmarshal(item.Params, &p)
			items[i] = fmt.Sprintf(`{"id":%q,"result":{"n":%d}}`, item.ID, p.N)
			if p.N%7 == 0 {
				items[i] = fmt.Sprintf(`{"id":%q,"error":{"code":-32000,"message":"request timed out","data":{"reason":"timeout"}}}`, item.ID)
			}
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":{"isAtomic":false,"list":[%s]}}`, q.ID, strings.Join(items, ","))
	})
	params := make([]any, 230)
	for i := range params {
		params[i] = map[string]int{"n": i}
	}
	got, err := c.eachItems(context.Background(), "actor/context/get", params)
	if err != nil || len(got) != len(params) {
		t.Fatalf("%d items: %v", len(got), err)
	}
	for i, r := range got {
		var res struct{ N int }
		switch {
		case i%7 == 0:
			if r.err == nil || r.err.Reason != "timeout" || r.raw != nil {
				t.Fatalf("item %d: %+v", i, r)
			}
		case r.err != nil || json.Unmarshal(r.raw, &res) != nil || res.N != i:
			t.Fatalf("item %d answered %s %+v", i, r.raw, r.err)
		}
	}
	if len(sizes) != 10 { // ⌈230 / 25⌉
		t.Fatalf("batches %v", sizes)
	}
	for _, n := range sizes {
		if n > eachChunk {
			t.Fatalf("batches %v", sizes)
		}
	}
	if p := peak.Load(); p < 2 || p > eachInFlight {
		t.Fatalf("%d batches in flight at once", p)
	}
}

// A batch that fails as a whole fails the call, and the batches not yet sent are not sent.
func TestEachItemsStopsOnFailedBatch(t *testing.T) {
	var sent atomic.Int32
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		var q batchCall
		_ = json.NewDecoder(r.Body).Decode(&q)
		var p struct{ N int }
		_ = json.Unmarshal(q.Params.List[0].Params, &p)
		if p.N == 0 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		// The other batches hold their slots until the failure cancels them, so how many were sent
		// does not depend on timing.
		select {
		case <-r.Context().Done():
			return
		case <-time.After(5 * time.Second):
		}
		items := make([]string, len(q.Params.List))
		for i, item := range q.Params.List {
			items[i] = fmt.Sprintf(`{"id":%q,"result":{}}`, item.ID)
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":{"list":[%s]}}`, q.ID, strings.Join(items, ","))
	})
	params := make([]any, 500)
	for i := range params {
		params[i] = map[string]int{"n": i}
	}
	got, err := c.eachItems(context.Background(), "actor/get", params)
	if err == nil || got != nil {
		t.Fatalf("%d items, %v", len(got), err)
	}
	if n := sent.Load(); n > eachInFlight+1 {
		t.Fatalf("%d of 20 batches sent after the first failed", n)
	}
}

// layer_digest says how many cards it lost to anything but a refusal: on prod a hub's card ran out of
// its batch's time and the hub was silently listed by id only.
func TestDigestCardsCountsUnread(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		var q batchCall
		_ = json.NewDecoder(r.Body).Decode(&q)
		items := make([]string, len(q.Params.List))
		for i, item := range q.Params.List {
			var p struct{ ActorID string }
			_ = json.Unmarshal(item.Params, &p)
			switch p.ActorID {
			case "slow":
				items[i] = fmt.Sprintf(`{"id":%q,"error":{"code":-32000,"message":"request timed out","data":{"reason":"timeout"}}}`, item.ID)
			case "hidden":
				items[i] = fmt.Sprintf(`{"id":%q,"error":{"code":1,"message":"access denied","data":{"reason":"accessDenied"}}}`, item.ID)
			case "broken":
				items[i] = fmt.Sprintf(`{"id":%q,"result":"not a card"}`, item.ID)
			default:
				items[i] = fmt.Sprintf(`{"id":%q,"result":{"actor":{"title":%q}}}`, item.ID, p.ActorID)
			}
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":{"list":[%s]}}`, q.ID, strings.Join(items, ","))
	})
	cards, unread, err := c.digestCards(context.Background(), []string{"a", "slow", "hidden", "broken", "b"})
	if err != nil || unread != 2 || len(cards) != 2 || cards["b"].Actor.Title != "b" {
		t.Fatalf("cards %v unread %d: %v", cards, unread, err)
	}
}
