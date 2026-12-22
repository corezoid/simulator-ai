package simfake

import (
	"encoding/json"
	"maps"
	"slices"
)

// Ledger routing by account name (sim-api CE-16610): account_name/list answers each name's
// effective backend, and a write is refused as sim-api's Router refuses it — every name on the
// legacy API: ledgerWrongAPI; names on both: ledgerMixedBackends.

func (s *Server) accountNames(params json.RawMessage) (any, *rpcError) {
	got, e := dictionary(params, s.KB.Names)
	for _, entry := range got.(map[string]any)["list"].([]any) {
		m := entry.(map[string]any)
		m["ledgerBackend"] = s.nameBackend(m["id"].(string))
	}
	return got, e
}

func (s *Server) nameBackend(nameID string) string {
	if s.LegacyLedger() || s.KB.MixedLedger && s.KB.LegacyNames[nameID] {
		return "legacy"
	}
	return "simapi"
}

// ledgerRefusal is the door decision over a write's legs; nil: posted here.
func (s *Server) ledgerRefusal(legs []legIn) *rpcError {
	if s.LegacyLedger() {
		return wrongLedger()
	}
	if !s.KB.MixedLedger {
		return nil
	}
	byName := map[string]string{}
	for _, l := range legs {
		for _, a := range s.Ledger.Accounts {
			if a.Credit == l.AccountID || a.Debit == l.AccountID {
				byName[a.NameID] = s.nameBackend(a.NameID)
			}
		}
	}
	backends := slices.Collect(maps.Values(byName))
	switch {
	case !slices.Contains(backends, "legacy"):
		return nil
	case slices.Contains(backends, "simapi"):
		e := fail("ledgerMixedBackends", "the transfer moves accounts served by different backends; post each backend's accounts separately")
		names := []any{}
		for _, id := range slices.Sorted(maps.Keys(byName)) {
			names = append(names, map[string]any{"id": id, "backend": byName[id]})
		}
		e.Data.ReasonParams = map[string]any{"names": names}
		return e
	}
	return wrongLedger()
}
