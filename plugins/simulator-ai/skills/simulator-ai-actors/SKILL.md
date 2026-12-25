---
name: simulator-ai-actors
description: "Simulator actors (records of a template): create, update, read, search, filter, status; the data field format; Corezoid processes. Triggers: \"add a record\", \"заповни шаблон\", \"создай актор\"."
---

Use the installed `simulator-ai` catalog. `console` has `actor_get`, `actor_create`,
`actors_create`, `actor_update`, `actors_search`, `actor_by_ref_get` and `actor_attach`; `actors_filter`,
`actor_status_update`, `actor_delete`, `actor_system_get` and `actor_corezoid_processes_list`
need `console-full` (the reads are also in `read`). Template design is `simulator-ai-forms`;
links and layers are `simulator-ai-graph`; accounts are `simulator-ai-finance`.

## `data` is keyed by field id

1. Read the template: `form_get {formId}`. Each field in `sections[].content[]` has an `id`;
   that id, not the title, is the key in actor `data`. Read the template's and the fields'
   `description` for what they mean; never guess a field from its title.
2. Map each value you want to set to its field id and `class`, and build `data`:

| Field | Value in `data` |
| --- | --- |
| `edit` text, email, phone, password | string |
| `edit` int / float | number |
| `check` | boolean |
| `radio` | the chosen option's `value` |
| `select` with static `options` | array of chosen options: `[{"title":"good","value":"c2"}]` |
| `select` from actors (`layer`, `actorFilter`, `actorsBag`, `actors`, `formFilter`) | `[{"type":"actor","title":…,"value":"<actor id>"}]` |
| `select` from `forms` / `currencies` | `[{"type":"form" or "currency","title":…,"value":<id number>}]` |
| `select` from `accountNames` | `[{"type":"accountName","title":…,"value":"<name id>"}]` |
| `select` from `workspaceMembers` | `[{"type":"workspaceMembers","title":…,"value":<userId>}]`, except two Events fields (`simulator-ai-meetings`): `moderator` takes the `saId` as `value`, `disableCallbackSoundUsers` plain `userId` numbers |
| `multiSelect` | array of `{title, value}` |
| `calendar` | `{"startDate":…,"endDate":…}` in Unix seconds |
| `upload` | array of file references, `[]` when empty |
| `label`, `button`, `image` | no entry: display only |

A dynamic `select` value must be a real id: resolve it first (`actors_search`, `users_search`,
`currencies_list`, `account_names_list`, `forms_list`). Never invent field ids.

**An actor field is a link.** A value that names actors (`[{"type":"actor","value":"<id>"}]`,
e.g. a parent or children field) gives the actor a `hierarchy` edge to each actor named, the
actor as the parent; a field with `extra.reverseEdge: true` (read it with `form_get`; the
field's title never decides it) makes each named actor the parent. The platform draws the edge
when `actor_create`, `actors_create` or `actor_update` commits, marked `formField: true`.

- To nest actors through a field, set the field: do not draw that pair's edge yourself. A
  `hierarchy` edge you drew earlier in the field's direction becomes the field's. One already
  running the other way stays: a plain field then draws none, a reverseEdge field a second edge.
- To unlink them, `actor_update` the field without that actor (`[]` empties it): that removes
  the `hierarchy` edge between the two in either direction, even one drawn by hand. `edge_delete`
  and `edges_by_nodes_delete` refuse a field's edge ("edges of this type cannot be deleted");
  never re-point it with `edge_endpoints_update` either.
- A value naming a deleted, unknown or other workspace's actor gets no edge and no error.
- The edge's id (to place it with `layer_placements_create`, or to check it exists): with
  `console-full`, `edge_exist {source, target, edgeTypeId, bidirected: true}`; in `console`,
  `edge_create {source, target}` in the field's direction returns the field's edge unchanged
  (when an edge already ran the other way it would draw a second one: skip it then).

**Templates in a tree.** `data` of the template you create under uses plain field ids; a
field of another template of the same tree is `__form__<thatFormId>:<fieldId>`. When the user
names a child template (`form_get` shows a `parentId`), find the root with `forms_tree_get`,
create the actor under the root, and put the child's fields under the prefix. Do not change a
template's status to work around a refusal.

## Create

Search first (`actors_search {query, formId}` or `actor_by_ref_get {formId, ref}`) so you do
not duplicate. Then `actor_create {formId, title, data, description?, ref?, color?}`; for two
or more actors use one `actors_create {actors: [...]}` (one failed item fails the call and
creates nothing). `ref` is your key, unique within the template. Without `color` an editor
colour is picked. `geoPosition {lat, lon}` and `geoName` set a location. `appId` (with
`appSettings`) embeds a Smart Form in the actor's card. `actor_create` does not place the actor
on a layer (`simulator-ai-graph`).

A **hole** (`hole: true`) is a placeholder node; its data fields are the conditions that close
it. Closing a hole on a layer with a real actor is `hole_close` (`simulator-ai-graph`, Holes);
`actor_update {hole: false}` only turns the placeholder itself into a normal actor.

## Read and update

- `actor_get {actorId, fields: ["id","title","data"]}`; `with` adds `access`, `privs`, `owner`,
  `reactionsStats` and the like only when needed. By ref: `actor_by_ref_get {formId, ref}`.
- `with: ["lastReaction"]` is the newest reaction other than a view: opening an actor records a
  view but never replaces it, so it shows the last comment, sign or rating. `lastComment` is the
  newest comment alone. Neither says who has seen the actor — `reactionsStats` counts the views.
- How a graph draws an actor: an actor with no `color` of its own is painted in its template's
  colour, one with no `picture`/`pictureObject` is drawn as the template's picture.
  `with: ["avatar"]` adds them as `formColor` and `formPictureObject` on `actor_get`,
  `actors_search`, `actors_filter`, `layer_placements_list`, `layer_actors_search` and
  `graph_get` (not on `actor_by_ref_get`, `actor_system_get` or `graph_list`). A new template
  colour repaints only actors without their own; `actor_create` without `color` still gives the
  actor its own (a palette colour), so it is not repainted.
- `actor_update {actorId, ...}` changes only the keys you send; `data` merges key by key
  (`replaceEmpty` replaces the whole object). Send `[]` to clear a multi-value field; an actor
  field cleared or changed this way also drops the edges to the actors it no longer names. `ref`
  can be set or changed later.
- **Avatar** = `picture`: the fileName of an image stored in the workspace, which the card and the
  graph node show. A web address is refused there (the legacy app would show it broken): a new
  image goes through `actor_picture_upload` (bytes) or `actor_picture_set_from_url` (a web
  address), both in `console-full`, which store it and set `picture`. Same avatar as
  another actor: read its `picture` (`actor_get`, `fields: ["picture"]`) and send it as
  `actor_update {actorId, picture}`, no re-upload; `picture: ""` removes it.
  `pictureObject` is not the avatar: it draws the actor on a graph as a sized picture
  (`{img, width, height, type}`), and one without `img` or with other keys is refused. An actor
  whose avatar was written into `pictureObject` (e.g. `pictureObject.picture`) shows as a broken
  picture in the legacy graph: fix it with `actor_update {actorId, picture, clearPictureObject: true,
  fields: ["id", "picture", "pictureObject"]}` and check that `pictureObject` is gone from the answer.
- `actor_status_update {actorId, status}` sets verified, pending, rejected, ...
- `actor_delete {actorId}` moves the actor to the trash with its placements and links. Confirm
  with the user first.

## Search and filter

- `actors_search {query, formId?, searchType?}`: by title or fragment; semantic by default where
  the installation has it, `searchType: "text"` for words (by their start) and comment text. `search_all`
  searches users and actors in one call; `layer_actors_search` one layer.
- `actors_filter {formId, queryData, ...}`: a template's actors by field values, MongoDB-like:
  `{"status":"paid","amount":{"$gte":1000}}`. Also `linkedToActorId` (connected by a hierarchy
  edge, either direction), `ownerIds`, `from`/`to` (Unix seconds), `starred`, `search`
  (full text), `orderBy`/`orderByKey`/`orderValue`. Sort by a current balance with
  `orderBy: "balance"`, `accountNameId` and `currencyId`. Balances are real values: do not
  divide by the precision. The total is `actors_filter_count` with the same filters.
- Turnover over a period is not a filter: read each actor's accounts (`simulator-ai-finance`).

## Cards on an actor

"Add an actor / a form / a Smart Form to this actor" means a card in its view, never a comment
(reaction) or a file: `actor_attach {actorId, kind, ...}`.

- `kind: "actor"`, `targetId`: the actor card it shows (one; replaces the current one).
- `kind: "smartForm"`, `targetId`: the appId of the Smart Form it opens (one; replaces it).
- `kind: "form"`: a form card, pinned to it by a hierarchy edge, as many as needed: a new
  record `{formId, title, data}` of an account template, or an existing actor (`targetId`).
  The record keeps its own access: share it with `access_rules_save` when others should open it.

Detach a card or Smart Form with `actor_update {actorId, cardActorId: ""}` / `{appId: ""}`.

## Related

- A user's twin actor: `actor_system_get {objType: "user", objId: <userId>}`; transfers between
  people go between their twins' accounts.
- "Which processes or functions can this actor call": `actor_corezoid_processes_list
  {actorId}` lists the Corezoid processes of the API keys shared with it; details appear only
  for processes you can see in Corezoid yourself.
