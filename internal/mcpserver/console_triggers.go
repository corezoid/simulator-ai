package mcpserver

import (
	"encoding/json"

	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/mark3labs/mcp-go/server"
)

// triggerCallTools are the trigger call history, its count and the re-send (sim-api trigger/calls/*).
var triggerCallTools = []parityTool{
	{Name: "trigger_calls_list", Method: "trigger/calls/filter", MsDates: fromTo, Local: fullLocal, Shape: compactUnlessFull(triggerCallRows), Description: "List what triggers called, newest first, in a window from..to (unix ms, both required; a week is 604800000): actorIdInit the trigger, actors the watched actors, eventType the zones (upperZone, lowerZone, normalZone for account triggers; matched, unmatched for data triggers). dataField or formId lists data-trigger calls, any other filter account-trigger calls (accounts, accountId, incomeType narrow them). name tells a row: trigger (delivered; the trigger entered that zone), triggerResent, triggerFailed (the receiver refused or did not answer). A trigger calls only the API users that can see it: no rows can mean none can. limit up to 50 (default 20), offset; full: request and response bodies too."},
	{Name: "trigger_calls_count", Method: "trigger/calls/filter/count", MsDates: fromTo, Description: "Count the trigger calls trigger_calls_list would list for the same filter (from..to required), across all pages; cap (1..1000) bounds the count, and capped says more match."},
	{Name: "trigger_call_resend", Method: "trigger/calls/resend", Destructive: true, Description: "Send one recorded trigger call (callId, a row of trigger_calls_list) again to the trigger's webhooks as they are now: actorId is the row's actorIdInit (the trigger), not its actorId (the watched actor); each delivery is a new triggerResent or triggerFailed row, and the trigger's zone does not move. Refused with notAvailable while the workspace's triggers are still fired by the previous stack: say so, nothing was sent. Calls external webhooks: confirm with the user first. Needs view on the trigger and the transfers-management permission: an API key holds no workspace permissions and is refused (accessDenied), while the history and its count work with one."},
}

// triggerCallRows drops each row's request and response bodies and the watched actor's picture and
// color: the zone, the receiver, its status code and the names say what happened.
func triggerCallRows(v json.RawMessage) json.RawMessage {
	return eachRow(v, "list", func(row jsonObj) {
		for _, k := range []string{"request", "response", "actorPicture", "color", "precision", "currencyType"} {
			delete(row, k)
		}
	})
}

// triggerConfig is the JSON Schema of publicapi.TriggerConfig's keys.
const triggerConfig = `"title":{"type":"string","minLength":1,"maxLength":255},"valueType":{"type":"string","enum":["amount","count","data"]},` +
	`"incomeTypes":{"type":"array","maxItems":3,"uniqueItems":true,"items":{"type":"string","enum":["total","debit","credit"]}},"lowerValue":{"type":"number"},"upperValue":{"type":"number"},` +
	`"periodName":{"type":"string","enum":["day","month","quarter","year"]},"periodValue":{"type":"integer","minimum":1},"operator":{"type":"string","enum":["=","!="]},` +
	`"comparisonValue":{"type":"string","maxLength":10000},"customParams":{"type":"object","maxProperties":50,"additionalProperties":{"type":"string","maxLength":1000}},"endDate":{"type":"integer","minimum":0,"maximum":2147483647}`

// triggerTarget is the JSON Schema of publicapi.TriggerTarget.
const triggerTarget = `{"type":"object","properties":{"kind":{"type":"string","enum":["pair","account","field"]},"actorId":{"type":"string","minLength":1,"maxLength":255},` +
	`"nameId":{"type":"string","minLength":1,"maxLength":255},"currencyId":{"type":"integer","minimum":1},"dataField":{"type":"string","minLength":1,"maxLength":255}},"required":["kind"],"additionalProperties":false}`

// addConsoleTriggers registers the tools that make and bind a trigger the way ui-kit's trigger
// dialog does; the binding sets themselves stay readable and replaceable by the parity tools.
func addConsoleTriggers(s *server.MCPServer, c *publicapi.Client) {
	consoleTool(s, "trigger_create", "Create a trigger (an actor of the AccountTriggers template) and, in the same all-or-nothing step, bind it to a target and share it with an API user. valueType amount watches an account's balance (or its turnover over periodValue periodName), count its number of transactions: both need lowerValue and upperValue, the normal zone (\"below 100\" = lowerValue 100 with an upperValue above any real balance), and incomeTypes (default total). data watches an actor's field: operator = or != and comparisonValue. The trigger calls when the value enters another zone (upperZone, lowerZone, normalZone; matched, unmatched) and once right after it is bound. customParams ride in every call; endDate (unix seconds, not ms) stops it. target: pair (nameId, currencyId: every actor's account of the pair), account (actorId, nameId, currencyId: one actor's own) or field (actorId, dataField); the other bindings of the target stay. The calls go only to API users that can see the trigger (an API key whose URL is a Corezoid process): apiUserId gives one view on it. Returns the trigger and the binding read back (lost: triggers someone else unbound meanwhile). Needs modify on the pair for a pair target, view on the actor and modify on the pair for an account target, view on the actor for a field.",
		`{"type":"object","properties":{`+triggerConfig+`,"target":`+triggerTarget+`,"apiUserId":{"type":"integer","minimum":1}},"required":["title","valueType"],"additionalProperties":false}`, true, c.CreateTrigger)
	consoleTool(s, "trigger_update", "Replace a trigger's whole configuration (triggerId; the keys as trigger_create): every key is written, so send all you keep — read the trigger with actor_get first. endDate (unix seconds, ahead) makes it stop firing; leaving it out clears the end. Its bindings and who it calls stay, so an account trigger (amount, count) stays one and a data trigger stays data. Needs modify on the trigger.",
		`{"type":"object","properties":{"triggerId":{"type":"string","minLength":1,"maxLength":255},`+triggerConfig+`},"required":["triggerId","title","valueType"],"additionalProperties":false}`, true, c.UpdateTrigger)
	consoleTool(s, "trigger_bind", "Bind one trigger (triggerId) to a target — pair (nameId, currencyId: every actor's account of the pair), account (actorId, nameId, currencyId) or field (actorId, dataField) — keeping the target's other triggers: reads the set, adds it, writes, reads back (lost: triggers someone else unbound meanwhile). A trigger already bound changes nothing. Amount and count triggers bind to a pair or an account, data triggers to a field. A pair binding reaches every actor of the pair: confirm with the user first.",
		`{"type":"object","properties":{"triggerId":{"type":"string","minLength":1,"maxLength":255},"target":`+triggerTarget+`},"required":["triggerId","target"],"additionalProperties":false}`, true, c.BindTrigger)
	consoleTool(s, "trigger_unbind", "Take one trigger (triggerId) off a target (as trigger_bind) and keep the target's other triggers; the trigger itself stays. A trigger not bound there changes nothing. Confirm with the user first.",
		`{"type":"object","properties":{"triggerId":{"type":"string","minLength":1,"maxLength":255},"target":`+triggerTarget+`},"required":["triggerId","target"],"additionalProperties":false}`, true, c.UnbindTrigger)
}
