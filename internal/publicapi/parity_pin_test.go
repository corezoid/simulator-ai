package publicapi

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/contracts"
)

// TestParitySourcePin keeps the pinned projection, its one-revision source record and the closed method set in step.
func TestParitySourcePin(t *testing.T) {
	var doc struct {
		Methods []struct {
			Name string `json:"name"`
		} `json:"methods"`
	}
	if err := json.Unmarshal(contracts.Parity, &doc); err != nil {
		t.Fatal(err)
	}
	var source struct {
		Methods       int               `json:"methods"`
		Overrides     map[string]string `json:"overrides"`
		KnowledgeBase struct {
			Source  string   `json:"source"`
			Methods []string `json:"methods"`
		} `json:"knowledgeBase"`
		LedgerDates struct {
			Source  string   `json:"source"`
			Methods []string `json:"methods"`
		} `json:"ledgerDates"`
		AIDialogs struct {
			Source  string   `json:"source"`
			Methods []string `json:"methods"`
		} `json:"aiDialogs"`
		MemorySave struct {
			Source  string   `json:"source"`
			Methods []string `json:"methods"`
		} `json:"memorySave"`
		PictureFromURL struct {
			Source  string   `json:"source"`
			Methods []string `json:"methods"`
		} `json:"pictureFromURL"`
		GroupDetails struct {
			Source  string   `json:"source"`
			Methods []string `json:"methods"`
		} `json:"groupDetails"`
		TriggerCalls struct {
			Source  string   `json:"source"`
			Methods []string `json:"methods"`
		} `json:"triggerCalls"`
		LayerCursor struct {
			Source  string   `json:"source"`
			Methods []string `json:"methods"`
		} `json:"layerCursor"`
		ActorPictureObjectClear struct {
			Source  string   `json:"source"`
			Methods []string `json:"methods"`
		} `json:"actorPictureObjectClear"`
		EdgeAnchors struct {
			Source  string   `json:"source"`
			Methods []string `json:"methods"`
		} `json:"edgeAnchors"`
		PageRenderRefresh struct {
			Source  string   `json:"source"`
			Methods []string `json:"methods"`
		} `json:"pageRenderRefresh"`
		LedgerNameRouting struct {
			Source  string   `json:"source"`
			Methods []string `json:"methods"`
		} `json:"ledgerNameRouting"`
	}
	if err := json.Unmarshal(contracts.ParitySource, &source); err != nil {
		t.Fatal(err)
	}
	pinned := map[string]bool{}
	for _, m := range doc.Methods {
		pinned[m.Name] = true
	}
	if len(doc.Methods) != 172 || source.Methods != len(doc.Methods) || len(pinned) != len(doc.Methods) {
		t.Fatalf("pinned %d methods (%d distinct), source says %d", len(doc.Methods), len(pinned), source.Methods)
	}
	// The group layout methods have their own pin (contracts/layout-source.json, typed client and
	// schemas checked by contracts.LayoutSchemas), not a parity passthrough.
	layout := map[string]bool{}
	for _, method := range contracts.LayoutMethods() {
		layout[method] = true
		if pinned[method] {
			t.Errorf("%s is pinned twice", method)
		}
	}
	// The Smart Form resources, release archive and install methods have their own pin too
	// (contracts/resources-source.json); their parity tools read contracts.ResourcesInputSchema.
	for _, method := range contracts.ResourcesMethods() {
		layout[method] = true
		if pinned[method] {
			t.Errorf("%s is pinned twice", method)
		}
		if _, ok := ParityMethods[method]; !ok {
			t.Errorf("%s is pinned but not callable", method)
		}
		if _, err := contracts.ResourcesInputSchema(method); err != nil {
			t.Error(err)
		}
	}
	// The Market consumer methods have their own pin (contracts/market-source.json); their parity
	// tools read contracts.MarketInputSchema.
	for _, method := range contracts.MarketMethods() {
		layout[method] = true
		if pinned[method] {
			t.Errorf("%s is pinned twice", method)
		}
		if _, ok := ParityMethods[method]; !ok {
			t.Errorf("%s is pinned but not callable", method)
		}
		if _, err := contracts.MarketInputSchema(method); err != nil {
			t.Error(err)
		}
	}
	for method := range ParityMethods {
		if layout[method] {
			continue
		}
		if !pinned[method] {
			t.Errorf("%s is callable but not pinned", method)
		}
		if _, err := contracts.ParityInputSchema(method); err != nil {
			t.Error(err)
		}
	}
	// The knowledge-base reads are pinned, deliberately and only they, from the sim-api branch that
	// serves them first; the next whole-projection re-pin from develop drops this record.
	if source.KnowledgeBase.Source == "" || len(source.KnowledgeBase.Methods) != 8 {
		t.Fatalf("knowledge-base record: %+v", source.KnowledgeBase)
	}
	for _, method := range source.KnowledgeBase.Methods {
		if !pinned[method] || ParityMethods[method].Domain != "knowledge" && method != "ontology/count" {
			t.Errorf("knowledge-base method %s is not pinned as a knowledge read", method)
		}
	}
	// transfer/filter and its count are re-projected, deliberately and only they, for dateBy.
	if source.LedgerDates.Source == "" || strings.Join(source.LedgerDates.Methods, ",") != "transfer/filter,transfer/filter/count" ||
		!strings.Contains(string(contracts.Parity), `"name": "dateBy"`) {
		t.Fatalf("ledger-dates record: %+v", source.LedgerDates)
	}
	// actor/search/list is re-projected, deliberately and only it, for includeAiDialogs (the
	// server-side AI dialog filter); the knowledge reads carry it from the same document.
	if source.AIDialogs.Source == "" || strings.Join(source.AIDialogs.Methods, ",") != "actor/search/list" ||
		strings.Count(string(contracts.Parity), `"name": "includeAiDialogs"`) != 5 {
		t.Fatalf("AI-dialogs record: %+v", source.AIDialogs)
	}
	// actor/memory/save is pinned, deliberately and only it, for memory_save's server-side merge.
	if source.MemorySave.Source == "" || strings.Join(source.MemorySave.Methods, ",") != "actor/memory/save" || !pinned["actor/memory/save"] {
		t.Fatalf("memory-save record: %+v", source.MemorySave)
	}
	// actor/picture/set_from_url is pinned, deliberately and only it, for actor_picture_set_from_url.
	if source.PictureFromURL.Source == "" || strings.Join(source.PictureFromURL.Methods, ",") != "actor/picture/set_from_url" || !pinned["actor/picture/set_from_url"] {
		t.Fatalf("picture-from-url record: %+v", source.PictureFromURL)
	}
	// group/list (saIds) and group/actor/stats/get are re-projected, deliberately and only they, for
	// group details (CE-16322).
	var groupList struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	schema, err := contracts.ParityInputSchema("group/list")
	if err == nil {
		err = json.Unmarshal(schema, &groupList)
	}
	if source.GroupDetails.Source == "" || strings.Join(source.GroupDetails.Methods, ",") != "group/list,group/actor/stats/get" ||
		!pinned["group/list"] || !pinned["group/actor/stats/get"] || err != nil || groupList.Properties["saIds"] == nil {
		t.Fatalf("group-details record: %+v (group/list schema: %v)", source.GroupDetails, err)
	}
	// The trigger call history, its count and the re-send are pinned, deliberately and only they, for
	// the trigger tools.
	if source.TriggerCalls.Source == "" || strings.Join(source.TriggerCalls.Methods, ",") != "trigger/calls/filter,trigger/calls/filter/count,trigger/calls/resend" {
		t.Fatalf("trigger-calls record: %+v", source.TriggerCalls)
	}
	for _, method := range source.TriggerCalls.Methods {
		if !pinned[method] || ParityMethods[method].Domain != "finance" {
			t.Errorf("trigger call method %s is not pinned as a finance method", method)
		}
	}
	// The two layer lists are re-projected, deliberately and only they, for their keyset cursor.
	if source.LayerCursor.Source == "" || strings.Join(source.LayerCursor.Methods, ",") != "graph/layer/actors/list,graph/layer/edges/list" {
		t.Fatalf("layer-cursor record: %+v", source.LayerCursor)
	}
	for _, method := range source.LayerCursor.Methods {
		var in struct {
			Properties map[string]json.RawMessage `json:"properties"`
		}
		schema, err := contracts.ParityInputSchema(method)
		if err == nil {
			err = json.Unmarshal(schema, &in)
		}
		if err != nil || in.Properties["cursor"] == nil || in.Properties["offset"] == nil {
			t.Errorf("%s input has no cursor (%v)", method, err)
		}
	}
	// actor/update is re-projected, deliberately and only it, for clearPictureObject (the console
	// repairs an actor whose avatar was written into pictureObject).
	var actorUpdate struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	schema, err = contracts.ParityInputSchema("actor/update")
	if err == nil {
		err = json.Unmarshal(schema, &actorUpdate)
	}
	if source.ActorPictureObjectClear.Source == "" || strings.Join(source.ActorPictureObjectClear.Methods, ",") != "actor/create,actor/update" ||
		err != nil || actorUpdate.Properties["clearPictureObject"] == nil || actorUpdate.Properties["picture"] == nil {
		t.Fatalf("actor-picture-object-clear record: %+v (actor/update schema: %v)", source.ActorPictureObjectClear, err)
	}
	// graph/layer/actors/manage is re-projected, deliberately and only it, for the anchors sim-api
	// fills in when a create-edge item leaves them out.
	if source.EdgeAnchors.Source == "" || strings.Join(source.EdgeAnchors.Methods, ",") != "graph/layer/actors/manage" ||
		!strings.Contains(string(contracts.Parity), "Without it the server takes the actor's placement when the actor is on the layer exactly once") {
		t.Fatalf("edge-anchors record: %+v", source.EdgeAnchors)
	}
	// page/render is re-projected, deliberately and only it, for refreshCatchUp (the default refresh
	// scope of a Corezoid /get that declares no refreshOn; smart_form_page_render does not send it).
	if source.PageRenderRefresh.Source == "" || strings.Join(source.PageRenderRefresh.Methods, ",") != "page/render" ||
		!strings.Contains(string(contracts.Parity), `"name": "refreshCatchUp"`) {
		t.Fatalf("page-render-refresh record: %+v", source.PageRenderRefresh)
	}
	// account_name/backend/update is pinned, deliberately and only it, for ledger routing by account
	// name (CE-16610); its tool sends no force (sim-api refuses it to an AI agent).
	var backend struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	schema, err = contracts.ParityInputSchema("account_name/backend/update")
	if err == nil {
		err = json.Unmarshal(schema, &backend)
	}
	if source.LedgerNameRouting.Source == "" || strings.Join(source.LedgerNameRouting.Methods, ",") != "account_name/backend/update" ||
		err != nil || backend.Properties["backend"] == nil || ParityMethods["account_name/backend/update"] != (ParityMethod{"finance", true}) {
		t.Fatalf("ledger-name-routing record: %+v (schema: %v)", source.LedgerNameRouting, err)
	}
	// Only develop ships: every record names a sim-api develop commit, never a feature branch.
	developPin := regexp.MustCompile(`^sim-api develop [0-9a-f]{8,40} `)
	var records map[string]json.RawMessage
	if err := json.Unmarshal(contracts.ParitySource, &records); err != nil {
		t.Fatal(err)
	}
	for name, raw := range records {
		var record struct {
			Source string `json:"source"`
		}
		if json.Unmarshal(raw, &record) == nil && record.Source != "" && !developPin.MatchString(record.Source) {
			t.Errorf("%s is pinned from %q; re-pin it to sim-api develop", name, record.Source)
		}
	}
	if len(source.Overrides) != 0 {
		t.Fatalf("%d methods pinned from other branches; the whole projection comes from one sim-api revision", len(source.Overrides))
	}
}

// memory_save sends actor/memory/save only the keys its pinned contract declares.
func TestMemorySaveWireMatchesThePin(t *testing.T) {
	var doc struct {
		Methods []struct {
			Name   string `json:"name"`
			Params []struct {
				Name   string          `json:"name"`
				Schema json.RawMessage `json:"schema"`
			} `json:"params"`
		} `json:"methods"`
	}
	if err := json.Unmarshal(contracts.Parity, &doc); err != nil {
		t.Fatal(err)
	}
	params := map[string]json.RawMessage{}
	for _, m := range doc.Methods {
		if m.Name == "actor/memory/save" {
			for _, p := range m.Params {
				params[p.Name] = p.Schema
			}
		}
	}
	keys := func(raw json.RawMessage) map[string]bool {
		var s struct {
			Items struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"items"`
		}
		_ = json.Unmarshal(raw, &s)
		out := map[string]bool{}
		for k := range s.Items.Properties {
			out[k] = true
		}
		return out
	}
	for _, name := range []string{"accId", "actorId", "notes", "relations", "forget"} {
		if params[name] == nil {
			t.Errorf("param %s is not in the pin", name)
		}
	}
	for _, field := range []string{"category", "text"} {
		if !keys(params["notes"])[field] {
			t.Errorf("notes[].%s is not in the pin", field)
		}
	}
	for _, field := range []string{"type", "actorId", "title"} {
		if !keys(params["relations"])[field] {
			t.Errorf("relations[].%s is not in the pin", field)
		}
	}
}
