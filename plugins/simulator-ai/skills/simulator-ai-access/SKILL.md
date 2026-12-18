---
name: simulator-ai-access
description: "Simulator access to actors, graphs, layers, templates, accounts: share, grant, revoke, who has it; request, answer access after \"access denied\". Triggers: \"share with\", \"надай доступ\", \"нет доступа\"."
---

Use the installed `simulator-ai` catalog (profile `console` or `console-full`). Access rules
say who (a user, a group or an API user, each by its `userId`) may do what (`view`, `modify`,
`remove`, `sign`, `ds`, `execute`) to one object.

## The object

`access_rules_get` and `access_rules_save` take the same object:

| objType | objId | What it covers |
| --- | --- | --- |
| `actor` | the actor id | one actor (a chat, a task, a graph, a layer, any record) |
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
     everyone not named who only views, signs or carries the object out; whoever may modify or
     remove it (you among them), the system owner and public-link guests stay unless `remove` names them.
   - `reactionOrders: {sign, ds, execute}` orders approval stages (1 first; the same number
     acts in parallel). Send it only to set a sequence.
   - `isNotify: true` also tells the subjects; leave it out unless the user asks, except for
     a meeting invite (`simulator-ai-meetings`), which is meant to reach people. It does not
     cover owners: each actor the call changes whose owner is not the user your credential
     names sends that owner an "Access changed" e-mail (only the owner's notification settings
     turn it off) and an in-app notice. On a server that answers dry runs, a graph or layer
     share that cascades is summed up instead, the graph or layer itself included: one e-mail
     per owner for the whole share once it ends, an in-app notice per actor. An older server
     mails each changed actor. A save that changes nothing sends nothing.
   - `isRecursive` matters only for a graph (Graphs actor) or a layer: their change spreads to
     what is inside them (next section) unless `isRecursive: false`. No other actor cascades.
   - `dryRun: true` (`objType: "actor"` only) changes nothing and answers what this exact call
     would do (`forecast`, next section). Send the same arguments without it to make the change.
   - The workspace's Actor Bag graph and its layers ("All Actors" and one layer per template,
     `systemObjType` `actorBagGraph` / `actorBagLayer`; they turn up in actor lists and search) are
     never shared: any change to their rules fails with `notAllowed` ("You can not share that
     system actor"). Do not retry. To open a template's actors to someone, share `templateActors`
     of that template, or the actors themselves. A graph's own "Actor Bag" layer (in the graph
     editor's layer strip) is an ordinary layer and is shared as usual.
4. Report what changed from the result, by name.

Confirm with the user before giving someone modify or remove and before a `replace` that
revokes others. For a graph or a layer, the next section says when to ask.

## Share a graph or a layer with its contents

Access is explicit per object: a rule on a graph or a layer does not open the actors on it, and
a placed actor the person may not view is drawn "Access denied". So a share (or revoke) of a
Graphs or Layers actor is saved on that actor at once and then copied in the background:

- Graphs actor → its layers (Layers actors joined to it by a hierarchy edge) → the actors placed
  on each layer **now**. Layers actor → the actors placed on it now. On a grant, the template of
  each placed actor gets `view` when the subject holds no rule on that template.
- Not covered: actors placed later (see step 6); what is on a nested layer (a layer placed on a
  layer gets the rule, its contents do not); direct (1:1) chats placed on a layer; accounts;
  `sign`, `ds`, `execute` (always per actor); any actor or layer you hold no rule on, skipped
  silently (a skipped layer with all its actors). "You hold" counts your own rules, your
  groups' and the template's `templateActors` rules. A workspace owner is not held to this and is not cut down.
- The copy replaces, it does not merge: on each reached actor the subject's `view`/`modify`/
  `remove` become exactly what you grant, cut down to what you hold on that actor yourself
  (the actor's owner keeps all three). A narrower grant, or one you hold less of there, lowers
  a rule the subject was given on that actor directly, and counts for its owner's e-mail.

1. **Finish building first**: create and place everything, then share once.
2. **Pick the id.** The whole graph: the Graphs actor. One layer: the layer id. The Graphs and
   Layers template ids differ per workspace: `forms_list {type: "system", query: "Graphs"}` and
   `query: "Layers"`. If the layer has a parent graph (`graph_get {actorId: <layer id>}` shows the hierarchy edge; a layer made by
   `layer_create` alone has none), then give the same subjects `view` on that graph with
   `isRecursive: false`, only those without a rule there (`access_rules_get`), as the web UI
   does: without it they cannot open the graph; with a cascade they would get every other layer.
3. **Preview before the call.** Send the call of step 4 with `dryRun: true`, the same rules,
   `remove`, `mode` and `isRecursive`. Nothing is written or sent; `forecast` answers:
   - `root.changes`: whether the named actor's own rules change; `root.ownerEmail`: whether its
     owner hears of it by e-mail (in their summary when it cascades). `cascade`: whether the
     change spreads inside.
   - `changedObjects`, `changed {layers, actors, formTemplates}`: what the cascade would rewrite;
     `unchanged`: what it reaches that is already as asked.
   - `ownerEmails [{userId, name, actors, emailed}]`: each owner of changed objects (the named
     graph or layer included), other than you, gets one summary e-mail for the whole share
     (`emailed: false`: their settings or a missing address stop it) and an in-app notice per
     actor. `isNotify` does not change this.
   - `downgrades [{userId, name, objects}]`: subjects whose `view`/`modify`/`remove` the cascade
     would lower on that many objects inside (the named actor's own rules are in `list`).
   - `notCovered`: `noSharerAccess` (layers and actors you hold no rule on, skipped),
     `actorsOnSkippedLayers`, `directChats`, `nestedContainers` (shared, their contents not),
     `accounts`.
   - `truncated: true`: the layers hold more than 10000 placed actors and the numbers cover only
     the first 10000; say they are a lower bound.
   - `nothingToChange: true` (instead of `forecast`): a `replace` that would revoke nobody; say so
     and skip step 4.

   Tell the user these numbers, owners and subjects by name. **Ask first** when `ownerEmails`
   or `downgrades` is not empty or `root.ownerEmail` is true, and always before sharing with a
   group. Nothing to change (`root.changes` false and `changedObjects` 0): say so and skip
   step 4. Preview the parent graph of step 2 the same way (`isRecursive: false`: its owner
   shows only in `root.ownerEmail`). The forecast holds for the moment it is read: if the user
   waits long or the graph is being edited, preview again.

   **Counting by hand**, only when the dry run is refused as unsupported ("no share sent": the
   server predates it). Count other people's objects before the call: the shared actor, the
   parent graph of step 2, the layers and the placed actors. Owner = `ownerId` (the one
   e-mailed). Without `graph_get` you cannot find the layers or the parent graph; without
   `layer_get` or `layer_placements_list` you cannot count placed actors: say so and ask.
   - Layers of a graph, with their owners: `graph_get {actorId: <graph id>, fields: ["id",
     "title", "formId", "ownerId", "userId"]}` (hierarchy edges to actors of the Layers
     template). It returns 200 edges by default: page with `limit`/`offset` until a page is
     short.
   - Placed actors with their owners: `layer_placements_list {actorId: <layer id>, fields:
     ["id", "title", "ownerId", "userId"], limit: 1000}` (`console-full`; no `hasMore`, so a
     full page means read the next `offset`; an `accessDenied` stub is an actor you cannot
     share).
   - Without it: `layer_stats_get {actorId: <layer id>}` gives a layer's number of nodes in one
     call, but no owners. If all the layers you share hold 50 nodes or fewer **in total**, read
     each owner with `actor_get {actorId, fields: ["id", "ownerId", "userId"]}`. Above that,
     tell the user the total and that each actor owned by someone else e-mails its owner, and
     ask (this counts as "could not count" below).
   - You are the user the credential names, not the person a prompt mentions. An object is
     yours when its `owner.saId` equals `user.saId` of `whoami` (credential `login`): read
     `actor_get {actorId, fields: ["id", "ownerId", "userId"], with: ["owner"]}` on one actor
     per distinct `ownerId`. `saId` and `userId` differ: never compare `ownerId` with a guessed
     userId. With an API key, no `whoami`, or any doubt, count every owner as someone else,
     the named person included.
   - Tell the user how many layers and actors belong to other owners: such a server sends each
     owner one e-mail and in-app notice per changed object, `isNotify` does not stop it. **Ask
     first whenever that count is 1 or more, or you could not count**, and always before
     sharing with a group.
4. **One call:** the same `access_rules_save {objType: "actor", objId, rules: [...]}` without
   `dryRun`, no `isNotify`.
5. **Verify.** The result covers only the named actor; a cascade answers `cascadeTaskId`. With
   `console-full` read `task_get` on it a few times, a minute or more apart, until it is
   completed, failed or canceled, then report; still running after that, tell the user and ask
   before reading on. A failed or canceled cascade left part of the graph unchanged: read
   `access_rules_get` on a few placed actors and report what it reached. Without `task_get` (or
   without a `cascadeTaskId`) read `access_rules_get` on a few placed actors (first, last, one
   per other owner). A repeated dry run is no completion signal: it shows what differs now, and
   actors placed since count too. Never re-share to hurry the cascade. Report what is not
   covered (`notCovered`).
6. **Actors added later** are not covered. Share each new actor directly (`objType: "actor"`;
   a plain actor does not cascade, so no dry run is needed): its owner (`ownerId`, if not you)
   gets an e-mail, so ask as in step 3. A direct share gives no `view` on the actor's template:
   if the subject holds no rule there, give `view` on it (`objType: "formTemplate"`, never
   `templateActors`, which opens every actor of the template; it needs modify on the template,
   so if refused, tell the user).
   Sharing the graph or layer again instead rewrites the subject's `view`/`modify`/`remove` on
   every placed actor you hold a rule on (every one, for a workspace owner): it gives back rules
   an owner removed there and lowers rules raised there, and e-mails the owners of the actors it
   changes. Do that only after saying so and asking. A placement alone only gives `view` on an
   actor of a default template that the placer may modify, to people who hold their own `view`
   rule on the layer, when the placer may also modify the layer and the person holds no rule on
   the actor yet.
7. **Approvers, signers, executors:** grant `sign`/`ds`/`execute` on each actor itself.
8. **Revoking cascades too.** `remove`, all-false privileges or `mode: "replace"` on a graph or
   a layer also takes the subject's `view`/`modify`/`remove` off every contained actor you
   hold a rule on (rules they were given there directly included; their `sign`/`ds`/`execute`
   stay, with `view`; an owner keeps theirs; a workspace owner's revoke reaches every contained
   actor). Always say what it removes and ask first;
   `isRecursive: false` changes only the named actor.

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
  requester is notified. Confirm with the user before granting. On a direct (1:1) chat it fails
  with `notAllowed` when it would add a third person (see "Direct (1:1) chats").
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
