---
name: simulator-ai-tasks
description: "Simulator tasks and orders for named people: create, assign an executor, add approvers or signers. Triggers: \"create a task\", \"needs approval\", \"створи задачу\", \"признач виконавця\", \"приказ\"."
---

Use the installed `simulator-ai` catalog (profile `console`). A task is an actor of the Events
system template with no `data.chatType`. Its roles are access privileges on that actor, not
data fields:

| Role | Privilege | Acts with the reaction |
| --- | --- | --- |
| executor (виконавець) | `execute` | `done` |
| approver (погоджувач) | `sign` | `sign`, or `reject` with a reason |
| legal signer | `ds` | `ds` (a qualified signature) |
| watcher | `view` | none |

An order or directive "to X" is a task whose addressee X is the executor: the name in the title
alone assigns nobody.

## Create and assign

1. **Pick the template**, in this order: a custom template of the workspace that matches the
   task (`forms_list {query: "<task, order, request…>"}`; read it with `form_get`), else the
   Events system template (`forms_list {type: "system", query: "Events"}`), and Default only
   when neither fits. The steps below are for Events; a custom template's fields go in `data`
   (`simulator-ai-actors`), the roles stay access rules.
2. **Resolve every person** with `users_search` → `id`; never guess an id.
3. **Create the task:** `actor_create {formId: <Events>, title: "<short label>", description:
   "<the full task text>", data: {startDate: <now>, endDate: <deadline>}}`. Dates are plain
   Unix seconds; leave `chatType` out.
4. **Assign the roles in one call:** `access_rules_save {objType: "actor", objId: <task id>,
   rules: [{userId: <executor>, privs: {view: true, execute: true}}, {userId: <approver>,
   privs: {view: true, sign: true}}]}`. One person may hold several flags in one rule. Order
   approvals with `reactionOrders: {sign: 1}`, `{sign: 2}` (the same number signs in
   parallel). Leave `isNotify` out unless the user asks to tell them, and offer it: without it
   the assignees still find the task in To Do, just with no e-mail or push (`simulator-ai-access`).
5. **Report** the task and who holds which role.

If the workspace has its own order template with example records, read one (`actor_get`,
`access_rules_get`) and assign the person the same way it does, including any responsible
field in its `data`, and always grant the addressee access.

A subtask, or a task under a project, goes under its parent through an actor field when the
templates have one, and the platform links the two (`simulator-ai-actors`, "An actor field is a
link"); do not add the edge yourself. The actor holding the field is the parent unless the
field has `extra.reverseEdge: true` (`form_get`; the title never decides it): so set a
reverseEdge field on the subtask, or a plain one on the parent (`actor_update` the parent's
field with the subtask added to what it holds).

## Follow the lifecycle

The assignees act; you read: `reactions_list {rootActorId: <task id>, view: "flat"}` and count
`done`, `sign`, `ds` and `reject` against the people assigned. A follow-up note is a `comment`
reaction (`reaction_create`); the task body stays in the actor's `description`.

A task with `chatType` set is a chat (`simulator-ai-chat`). Roles are never stored in `data`.
