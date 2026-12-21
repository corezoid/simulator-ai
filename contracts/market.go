package contracts

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"
)

// Market is the projection of the public consumer methods of the graph templates Market (sim-api
// CE-16500 M6: market/access/get, market/category/list, market/template/list|count|get,
// market/installed/list, market/template/install[/preview], market/template/upgrade,
// market/template/rate), made by cmd/gen-graph-contract -profile market from the public OpenRPC of
// the sim-api revision market-source.json pins. The market_* parity tools take their input schemas
// from it. Publishing (market/template/publish|update) is not public.
//
//go:embed market-openrpc.json
var Market []byte

// MarketPin records where Market was projected from.
//
//go:embed market-source.json
var MarketPin []byte

var marketMethods = map[string]resourcesMethod{
	"market/access/get":    {"actors.readonly", []string{"accId"}, []string{"canInstall", "local", "sources", "state"}},
	"market/category/list": {"actors.readonly", []string{"accId", "source"}, []string{"items"}},
	"market/template/list": {"actors.readonly", []string{"accId", "categoryId", "contains", "cursor", "kind", "limit", "query", "sort", "source", "status"},
		[]string{"hasMore", "items", "nextCursor", "state"}},
	"market/template/count": {"actors.readonly", []string{"accId", "cap", "categoryId", "contains", "kind", "query", "source", "status"},
		[]string{"capped", "count"}},
	"market/template/get": {"actors.readonly", []string{"accId", "ref", "source", "version"},
		[]string{"categories", "color", "contents", "counts", "description", "detail", "kind", "manage", "picture", "publishedAt", "publisher",
			"ref", "relations", "requires", "screenshots", "stats", "status", "summary", "tags", "title", "updatedAt", "version", "versions"}},
	"market/installed/list": {"actors.readonly", []string{"accId"}, []string{"items"}},
	"market/template/install/preview": {"actors.readonly", []string{"accId", "actorId", "ref", "source", "version"},
		[]string{"accounts", "candidates", "counts", "items", "kind", "release", "requires", "root", "rootMatches", "size", "template", "truncated"}},
	"market/template/install": {"actors.management", []string{"accId", "appRef", "authorize", "color", "description", "members", "picture",
		"ref", "sharedWith", "source", "title", "version"}, taskResult},
	"market/template/upgrade": {"actors.management", []string{"accId", "actorId", "dataPolicy", "members", "version"}, taskResult},
	"market/template/rate":    {"actors.management", []string{"accId", "actorId", "stars"}, []string{"rating", "ratings", "stars"}},
}

// MarketMethods are the projected method names, sorted.
func MarketMethods() []string { return slices.Sorted(maps.Keys(marketMethods)) }

// IsMarketMethod says whether method is pinned by Market rather than Parity.
func IsMarketMethod(method string) bool {
	_, ok := marketMethods[method]
	return ok
}

var (
	marketOnce    sync.Once
	marketSchemas map[string]json.RawMessage
	marketErr     error
)

// MarketInputSchema is the tool input schema of one pinned Market method, derived from the
// projection after checking it is the reviewed contract (pinnedInputSchemas).
func MarketInputSchema(method string) (json.RawMessage, error) {
	marketOnce.Do(func() { marketSchemas, marketErr = pinnedInputSchemas(Market, marketMethods, "market") })
	if marketErr != nil {
		return nil, marketErr
	}
	s, ok := marketSchemas[method]
	if !ok {
		return nil, fmt.Errorf("market method %s is not pinned", method)
	}
	return s, nil
}
