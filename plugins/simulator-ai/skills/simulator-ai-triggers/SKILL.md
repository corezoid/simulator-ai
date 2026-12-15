---
name: simulator-ai-triggers
description: "Account and field triggers: notify when a balance crosses a threshold, what a trigger called, re-send a call. Triggers: \"сповісти, коли баланс\", \"тригер\", \"триггер\", \"alert me when\"."
---

Use the installed `simulator-ai` catalog (`console-full`, group `triggers`). Every tool works in the
host workspace.

## What a trigger is

A trigger is an actor of the workspace's **AccountTriggers** system template. It watches a value
and, when the value moves into another **zone**, calls the webhooks of the **API users that can
see the trigger** — an API key whose URL is a Corezoid process, where any logic (a message, a task)
is built. The trigger does nothing else: "notify me" means a call to such a process.

| valueType | Watches | Zones | Bound to |
| --- | --- | --- | --- |
| `amount` | an account's balance, or its turnover over a period | `lowerZone` below `lowerValue`, `upperZone` above `upperValue`, `normalZone` between | an account pair or one actor's account |
| `count` | the number of an account's transactions | the same | the same |
| `data` | an actor's field (`dataField`, its id in the template) | `matched` / `unmatched` by `operator` `=` or `!=` and `comparisonValue` | one field of an actor |

- Both `lowerValue` and `upperValue` are required for `amount` and `count`; a missing bound never
  fires. "Below 100" is `lowerValue: 100` with an `upperValue` above any real balance;
  "above 5000" is `upperValue: 5000` with a `lowerValue` below any real one.
- `incomeTypes`: `total` (default), `debit`, `credit` — which side of the account.
- `periodName` (`day`, `month`, `quarter`, `year`) with `periodValue` (a whole number) makes it
  watch the turnover of the last N periods instead of the balance; give both or neither.
- `customParams` (string keys and values) ride in every call's payload — e.g. who to notify.
- `endDate` (unix ms, ahead, as every date of this group; seconds work too, up to 2038-01-19)
  stops the trigger: the platform fires it one last time and freezes it. The trigger stores it in
  seconds (`actor_get` shows seconds). Set it only with `trigger_create` / `trigger_update`:
  `actor_update` writes it as given, and an end in ms there never ends the trigger.
- A trigger calls only when the zone **changes**, and once right after it is bound (its first
  evaluation), even when the value is normal: the process decides what to do with `normalZone`.

## Make one: "notify me when the balance of account X of actor Y drops below 100"

1. Find the actor (`actors_search`) and its account (`accounts_list {actorId}`: the pair's
   `nameId` and `currencyId`). Ask which account if several match.
2. Find who receives the calls: ask the user which API key (its Corezoid process) should get them
   and find its user id with `users_search` (API users are listed). No key: the trigger fires but
   calls nobody — say so.
3. `trigger_create {title, valueType: "amount", lowerValue: 100, upperValue: <high>, target: {kind:
   "account", actorId, nameId, currencyId}, apiUserId}` creates it, binds it and shares it with the
   key in one all-or-nothing step. Show the user what will be created before you call it.
4. Check the delivery: `actor_corezoid_processes_list {actorId: <the trigger>}` lists the API keys
   that see it and their Corezoid processes. Report the trigger, its binding and the process;
   `binding.lost` lists triggers someone else unbound meanwhile: tell the user.

`target.kind`: `account` is one actor's own account; `pair` is the pair as a whole — **every**
actor's account of it, so confirm with the user first; `field` is one field of one actor
(`data` triggers only).

## Bind, unbind, change

- `trigger_bind` / `trigger_unbind {triggerId, target}` change one trigger and keep the others.
  Prefer them to the `*_triggers_set` tools, which replace the whole set (read the list first and
  send every id to keep). Unbinding is a write: confirm first.
- Every binding write sends back the whole set: a binding someone adds at the same moment can be
  lost, and a trigger someone else bound there without sharing it with the user blocks the write
  (access denied) until its owner shares it.
- What is bound: `account_triggers_list` (pair), `account_actor_triggers_list` (one actor's
  account), `actor_field_triggers_list` (a field); `account_get` with triggers shows them on an
  account.
- `trigger_update {triggerId, ...}` replaces the **whole** configuration: read the trigger with
  `actor_get` first and send every key to keep (a key left out is cleared, the end date too). An
  account trigger (amount, count) cannot become a data trigger or back: create a new one.
- To stop a trigger: `trigger_update` with `endDate`, or unbind it. Deleting the actor removes it
  everywhere (`actor_delete`, a graph tool: not in this group): confirm first.
- Who receives the calls: `access_rules_get` on the trigger; `access_rules_save` gives an API user
  `view` (that is enough). An API key can limit the events it takes (`events.control`); a key that
  excludes `trigger` gets nothing.

## History and re-sending

- `trigger_calls_list {from, to}` (unix ms, both required; a week is 604800000) lists calls newest
  first; `trigger_calls_count` counts them (`cap` bounds the count, `capped` says more match).
  Narrow by `actorIdInit` (the trigger), `actors` (the watched actors), `eventType` (zones),
  `accounts` / `accountId` / `incomeType` for account triggers; `dataField` or `formId` switch to
  data-trigger calls.
- `name`: `trigger` (delivered: the trigger entered that zone), `triggerResent`, `triggerFailed`
  (the receiver refused or did not answer). `full: true` adds the request and response bodies.
- No rows can mean the trigger has no API user that sees it, not that the value never moved.
- `trigger_call_resend {actorId, callId}` sends a recorded call again to the trigger's webhooks as
  they are now: `actorId` is the row's `actorIdInit` (the trigger), not its `actorId`. It calls
  external systems: confirm with the user first.
- The re-send needs `view` on the trigger and the workspace permission `transfers:management`; a
  person without it gets `accessDenied`. An API key holds no workspace permissions, so it is always
  refused (`accessDenied`, "workspace permissions not allowed"): nothing was sent; say so, a person
  with that permission can re-send it. The history and its count work with an API key.
- On a workspace whose triggers are still fired by the previous stack the re-send answers
  `notAvailable` ("trigger firing is not enabled for this workspace"): nothing was sent; say so.

## Not available

- Triggers on a template field for every actor of a template: not in this catalog; bind to one
  actor's field instead.
- Creating an API key, or changing which stack fires a workspace's triggers: not in this catalog.
- On a workspace whose triggers are still fired by the previous stack, balance and field changes
  made through sim-api — by the AI Console or the new web UI — do not fire triggers; changes made in
  the legacy web UI do.
