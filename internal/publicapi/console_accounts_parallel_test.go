package publicapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// formAccountBackend serves a template of total actors and answers each account_actor/create batch
// item by item. failFrom > 0 fails, as a whole, the batch whose first actor index is failFrom.
type formAccountBackend struct {
	total    int
	failFrom int

	mu        sync.Mutex
	batchSize []int
	inFlight  atomic.Int32
	peak      atomic.Int32
}

func (b *formAccountBackend) client(t *testing.T) *Client {
	t.Helper()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID     string          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		reply := func(result string) { fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":%s}`, q.ID, result) }
		switch q.Method {
		case "account_form/list":
			reply(`{"list":[{"id":41}]}`)
		case "actor/filter/list":
			var p struct {
				Offset int `json:"offset"`
				Limit  int `json:"limit"`
			}
			_ = json.Unmarshal(q.Params, &p)
			var ids []string
			for i := p.Offset; i < min(p.Offset+p.Limit, b.total); i++ {
				ids = append(ids, fmt.Sprintf(`{"id":"a%d"}`, i))
			}
			reply(`{"list":[` + strings.Join(ids, ",") + `]}`)
		case "batch":
			n := b.inFlight.Add(1)
			defer b.inFlight.Add(-1)
			for {
				peak := b.peak.Load()
				if n <= peak || b.peak.CompareAndSwap(peak, n) {
					break
				}
			}
			var p struct {
				List []struct {
					ID     string `json:"id"`
					Params struct {
						ActorID string `json:"actorId"`
					} `json:"params"`
				} `json:"list"`
			}
			_ = json.Unmarshal(q.Params, &p)
			b.mu.Lock()
			b.batchSize = append(b.batchSize, len(p.List))
			b.mu.Unlock()
			time.Sleep(10 * time.Millisecond) // long enough for the batches to overlap
			if b.failFrom > 0 && len(p.List) > 0 && p.List[0].Params.ActorID == fmt.Sprintf("a%d", b.failFrom) {
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"error":{"code":-32000,"message":"boom"}}`, q.ID)
				return
			}
			items := make([]string, len(p.List))
			for i, it := range p.List {
				items[i] = fmt.Sprintf(`{"id":%q,"result":{"list":[]}}`, it.ID)
			}
			reply(`{"list":[` + strings.Join(items, ",") + `]}`)
		default:
			reply(`{}`)
		}
	}))
	t.Cleanup(api.Close)
	c, err := New(Config{Origin: api.URL, Workspace: "ws", Profile: "console", Authorization: "Simulator run"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestBindFormAccountOpensInChunksInFlight(t *testing.T) {
	b := &formAccountBackend{total: 230}
	out, err := b.client(t).BindFormAccount(context.Background(), FormAccountInput{FormID: 7, PairRef: PairRef{NameID: "n", CurrencyID: 3}})
	if err != nil {
		t.Fatal(err)
	}
	if out.Opened != 230 || out.NextOffset != 0 || len(out.Failed) != 0 {
		t.Fatalf("%+v", out)
	}
	if len(b.batchSize) != 10 { // 9 × 25 + 5
		t.Fatalf("batches %v", b.batchSize)
	}
	for _, n := range b.batchSize {
		if n > existingChunk {
			t.Fatalf("a batch of %d > %d", n, existingChunk)
		}
	}
	if peak := b.peak.Load(); peak < 2 || peak > existingInFlight {
		t.Fatalf("peak batches in flight %d, want 2..%d", peak, existingInFlight)
	}
}

func TestBindFormAccountCoversUpTo2000AndResumes(t *testing.T) {
	b := &formAccountBackend{total: 2500}
	out, err := b.client(t).BindFormAccount(context.Background(), FormAccountInput{FormID: 7, PairRef: PairRef{NameID: "n", CurrencyID: 3}, Offset: 100})
	if err != nil {
		t.Fatal(err)
	}
	if out.Opened != existingPages*100 || out.NextOffset != 100+existingPages*100 {
		t.Fatalf("opened %d nextOffset %d", out.Opened, out.NextOffset)
	}
}

func TestBindFormAccountFailedBatchNamesItsOffset(t *testing.T) {
	b := &formAccountBackend{total: 200, failFrom: 50}
	_, err := b.client(t).BindFormAccount(context.Background(), FormAccountInput{FormID: 7, PairRef: PairRef{NameID: "n", CurrencyID: 3}, Offset: 0})
	if err == nil || !strings.Contains(err.Error(), "repeat with offset 50") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v", err)
	}
}
