package publicapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	contractWithDryRun = `{"methods":[{"name":"access_rule/actor/share","x-audience":"public","x-scope":"actors.management","params":[{"name":"actorId","schema":{"type":"string"}},{"name":"dryRun","schema":{"type":"boolean"}}]}]}`
	contractNoDryRun   = `{"methods":[{"name":"access_rule/actor/share","x-audience":"public","x-scope":"actors.management","params":[{"name":"actorId","schema":{"type":"string"}}]}]}`
	forecastAnswer     = `{"list":[],"forecast":{"cascade":true,"changedObjects":3}}`
)

// dryRunBackend serves the public contract on GET and answers every JSON-RPC call with answer,
// recording the calls.
func dryRunBackend(t *testing.T, contract string, contractStatus int, answer string) (*Client, *[]rpcCall) {
	t.Helper()
	var calls []rpcCall
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/2.0/doc/public" {
			if r.Header.Get("Authorization") != "" {
				t.Error("the public contract was read with a credential")
			}
			w.WriteHeader(contractStatus)
			fmt.Fprint(w, contract)
			return
		}
		var q struct {
			ID string `json:"id"`
			rpcCall
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		calls = append(calls, q.rpcCall)
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":%s}`, q.ID, answer)
	}))
	t.Cleanup(api.Close)
	c, err := New(Config{Origin: api.URL, Workspace: "ws", Profile: "console", Authorization: "Simulator run"})
	if err != nil {
		t.Fatal(err)
	}
	return c, &calls
}

func dryRunInput(objType string) AccessRulesSaveInput {
	return AccessRulesSaveInput{AccessObject: AccessObject{ObjType: objType, ObjID: "g-1"},
		Rules: []AccessRule{{UserID: 7, Privs: json.RawMessage(`{"view":true}`)}}, DryRun: true}
}

func TestShareDryRunSendsDryRunAndReturnsTheForecast(t *testing.T) {
	c, calls := dryRunBackend(t, contractWithDryRun, http.StatusOK, forecastAnswer)
	got, err := c.SaveAccessRules(context.Background(), dryRunInput("actor"))
	if err != nil || string(got) != forecastAnswer {
		t.Fatalf("got %s (%v)", got, err)
	}
	sent, _ := json.Marshal((*calls)[0].Params)
	if len(*calls) != 1 || (*calls)[0].Method != "access_rule/actor/share" || !strings.Contains(string(sent), `"dryRun":true`) {
		t.Fatalf("sent %d calls, %s", len(*calls), sent)
	}
}

// A plain share never reads the contract and never sends dryRun.
func TestShareWithoutDryRunSendsNoDryRun(t *testing.T) {
	c, calls := dryRunBackend(t, "not read", http.StatusInternalServerError, `{"list":[]}`)
	in := dryRunInput("actor")
	in.DryRun = false
	if _, err := c.SaveAccessRules(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if sent, _ := json.Marshal((*calls)[0].Params); strings.Contains(string(sent), "dryRun") {
		t.Fatal("a plain share sent", string(sent))
	}
}

// sim-api ignores a param it does not know: a server without dryRun would make the share for real,
// so nothing is sent to it.
func TestShareDryRunRefusesAServerWithoutDryRun(t *testing.T) {
	for name, tc := range map[string]struct {
		contract string
		status   int
	}{
		"no dryRun param":      {contractNoDryRun, http.StatusOK},
		"contract unavailable": {contractWithDryRun, http.StatusServiceUnavailable},
		"not a contract":       {"<html>", http.StatusOK},
		"private method":       {strings.Replace(contractWithDryRun, `"public"`, `"private"`, 1), http.StatusOK},
	} {
		c, calls := dryRunBackend(t, tc.contract, tc.status, forecastAnswer)
		_, err := c.SaveAccessRules(context.Background(), dryRunInput("actor"))
		if err == nil || !strings.Contains(err.Error(), "no share sent") || len(*calls) != 0 {
			t.Errorf("%s: %v after %d calls", name, err, len(*calls))
		}
	}
}

// A replica without dryRun behind the same origin answers with the rules only: never report that
// as a forecast.
func TestShareDryRunWithoutForecastIsAnError(t *testing.T) {
	c, _ := dryRunBackend(t, contractWithDryRun, http.StatusOK, `{"list":[]}`)
	if _, err := c.SaveAccessRules(context.Background(), dryRunInput("actor")); err == nil || !strings.Contains(err.Error(), "may have been applied") {
		t.Fatal(err)
	}
}

func TestShareDryRunIsForActorsOnly(t *testing.T) {
	c, calls := dryRunBackend(t, contractWithDryRun, http.StatusOK, forecastAnswer)
	for _, objType := range []string{"formTemplate", "templateActors"} {
		in := dryRunInput(objType)
		in.ObjID = "12"
		if _, err := c.SaveAccessRules(context.Background(), in); err == nil {
			t.Errorf("%s dry run accepted", objType)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("%d calls sent", len(*calls))
	}
}

// A replace that would revoke nobody sends nothing: its dry run says so instead of answering a list
// that reads like a forecast went missing.
func TestShareDryRunOfAnEmptyReplaceSaysNothingWouldChange(t *testing.T) {
	c, calls := dryRunBackend(t, contractWithDryRun, http.StatusOK, `{"list":[{"userId":3,"userType":"user","privs":{"view":true,"modify":true}}]}`)
	in := AccessRulesSaveInput{AccessObject: AccessObject{ObjType: "actor", ObjID: "g-1"}, Mode: "replace", DryRun: true}
	got, err := c.SaveAccessRules(context.Background(), in)
	if err != nil || !strings.Contains(string(got), `"nothingToChange":true`) || !strings.Contains(string(got), `"userId":3`) {
		t.Fatalf("got %s (%v)", got, err)
	}
	if len(*calls) != 1 || (*calls)[0].Method != "access_rule/actor/list" {
		t.Fatalf("sent %v", *calls)
	}
}
