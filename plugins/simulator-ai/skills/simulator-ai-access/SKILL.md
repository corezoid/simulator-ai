---
name: simulator-ai-access
description: "Access to Simulator actors, templates and accounts: share, grant, revoke, who has access; request or answer access after \"access denied\". Triggers: \"share with\", \"надай доступ\", \"нет доступа\"."
---

Use the installed `simulator-ai` catalog (profile `console` or `console-full`). Access rules
say who (a user, a group or an API user, each by its `userId`) may do what (`view`, `modify`,
`remove`, `sign`, `ds`, `execute`) to one object.

## The object

`access_rules_get` and `access_rules_save` take the same object:

| objType | objId | What it covers |
| --- | --- | --- |
| `actor` | the actor id | one actor (a chat, a task, a layer, any record) |
| `formTemplate` | the template id | the template itself (who may edit it) |
| `templateActors` | the template id | the default access to every actor of the template |
| `account` | the account name id, plus `currencyId` | one account of an actor |

## Steps

1. Resolve each person first, never guess: `users_search` with the name or login → `id`.
   Share with that `userId`, never with the person's twin actor.
2. Read the current rules when the user asks who has access, or before narrowing access:
   `access_rules_get {objType, objId}`.
3. Change them with one `access_rules_save` call:
   - `rules: [{userId, privs: {view, modify, remove, sign?, ds?, execute?}}]` grants or replaces
     each subject's privileges. The tool adds `view` to any other privilege; all false removes
     the rule.
   - `remove: [userId]` revokes.
   - `mode: "merge"` (default) leaves everyone not named as is. `mode: "replace"` also revokes
     everyone not named who only views, signs or carries the object out; whoever may modify it
     (you among them), the system owner and public-link guests stay unless `remove` names them.
   - `reactionOrders: {sign, ds, execute}` orders approval stages (1 first; the same number
     acts in parallel). Send it only to set a sequence.
   - `isNotify: true` tells the subjects (default quiet). An actor change cascades to its layers
     unless `isRecursive: false`.
4. Report what changed from the result, by name.

Sharing notifies people only with `isNotify`; still confirm with the user before giving
someone modify or remove, and before a `replace` that revokes others.

## Direct (1:1) chats

A direct chat (an Events actor with `data.chatType: "p2p"`) holds exactly two people, the owner
and the peer, both with `view`. The owner always keeps `view`. For a person's call
`access_rules_save` is refused with `notAllowed` when it would give a rule to a third person or a
group, or take the peer out of the chat: `remove`, all-false privileges, or a `mode: "replace"`
that revokes a peer who only views (a peer who may modify or remove stays, as after `chat_open`).
A rule without `view` of someone outside the two can be removed; giving it `view` counts as
adding a third person. A chat that already holds more people can only shrink, down to two. Do not
retry: leave the chat as it is, and for more people open a group chat (`simulator-ai-chat`). With
an API key sim-api lets such a write through (a process builds case chats that way): add nobody to
a person's direct chat unless the user asks for exactly that.

## Templates of system forms

A `templateActors` rule on a system form (Events, Layers, ...) is restricted by the backend:
only owners/admins may change it, only API users can be added, and only `view`/`modify` apply
(send `view: true` explicitly). Share individual actors instead.

## When you cannot see an object

A read that fails with an access error means you lack `view`. Say so; do not retry under
another identity or guess the data. In plain `console` tell the user whom to ask. With
`console-full` you can ask the actor's managers:

1. Ask the user first: the request notifies the actor's managers in their name. Then
   `access_request_create {actorId, modify?}` asks for `view` (and `modify` with
   `modify: true`). It grants nothing: tell the user the request is pending. Asking again while
   it is pending returns the same request as first asked (`modify` is not added); with `view`
   already it is refused.
2. Retry the blocked step only after the user says it was granted.

Requests exist for actors of the host workspace only; for a template, an account or another
workspace, tell the user whom to ask.

## Answering requests (you manage the actor; `console-full` only)

- `access_requests_list {actorId}` shows the waiting room: who asked, for `modify` too, when.
- `access_request_confirm {inviteId}` grants `view` (and `modify` if asked), never more; the
  requester is notified. Confirm with the user before granting.
- `access_request_cancel {inviteId}` turns a request down, or withdraws your own (the `invite.id`
  that `access_request_create` returned).

Both put a `sign` or `reject` reaction on the request's event unless `mirrorSign: false`.

## Groups (`console-full` only)

A group is a subject like a person: a rule for its `id` covers every member.

- `groups_list {query?}` finds a group by name: `id` (the `userId` of rules), `saId`, `userCount`
  and `apiCount`. These counts are as of your sign-in. `groups_list {saIds: [saId]}` naming at most
  20 groups also finds one created since sign-in (unless renamed before the platform saw it);
  when that page holds at most 20 groups, their counts are re-read from SuperAdmin where it
  answers, otherwise they stay as of sign-in.
- "How many of the group signed it?": `group_actor_stats_get {actorId, groupId: saId}` answers
  `total`, `sign`, `ds` and `done` (members counted once per type, over the whole group) — numbers
  only. Names come only from `reactions_list` (`types: [sign]` with cursor paging, `with: [user]`), which cannot tell
  which of those people are in the group. Pass the group's `saId`, never its `id`.
  `accessDenied` means the group is not on the actor's rules or its template's default access
  (`access_rules_get` shows them), or you lack `view` on the actor or the workspace's `viewUsers`
  permission: report it, never as zero. `notFound` means no such group in the workspace: check
  that you passed its `saId`, not its `id`; otherwise it was deleted since sign-in.
  With `capped: true` the counts cover only the members read (a very large group, or a failed
  page): say so.

## A graph or a layer with what is inside it (`console-full` only)

To share a Graphs actor or a layer with its contents use `graph_share_plan {rootId, userId,
privs}` → `graph_share_apply` (the same arguments and the plan's `confirmToken`), not
`access_rules_save`. The plan changes nothing and returns what the share reaches, what it
misses and `ownerEmails`: the "Access changed" e-mails the owners of the actors inside get.
Tell the user those numbers. By default the server refuses every share that would e-mail other
owners (the plan's `refusal` says so): such a share is for a person to make in the Simulator
UI, not to be made by other means. Where the operator allowed them, the apply asks the user to
confirm the e-mails and refuses when the client cannot ask.

Where these tools are not available (plain `console`, or a run without the `people` group),
`access_rules_save` on a Graphs actor or a layer runs the same cascade and sends the same owner
e-mails, with no forecast and no confirmation. Before calling it there, find out who else owns
the actors inside, tell the user how many e-mails those owners may get, and share only on the
user's explicit yes.
