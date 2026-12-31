# Console tools and workflows

[Tool guide](tool-reference.md) · [Generated profile availability](tool-catalog.md)

`console` provides a focused catalog for interactive tasks; `console-full` exposes the
complete Console catalog. Hosts may restrict it further using tool groups. Inspect the
actual `tools/list` schema before use; installed skills cannot enable unavailable tools.

Parameter descriptions are shortened for context size. List rows and graph nodes use
`id`, `title` and `formId` unless the tool accepts and receives another `fields` projection.

## Graph results and tool groups

Graph reads return compact results unless the call sends `full: true`: `layer_get` as in the table below;
`layer_placements_list` and `layer_actors_search` drop each row's `areaPicture` (a block's base64 SVG),
`cellPosition`, `createdAt`, `layerSettings.shape`/`textFrame` and the actor's copy of the row id, and round
positions; `layer_edges_list` keeps of each edge its type, ends, label and hole. Both lists page by `cursor` (the
page's `nextCursor`, until `hasMore` is false; sim-api keys it after the last placement read, so writes while reading
do not shift the pages, and a page can be short while more follow). Their `offset` is deprecated (no description in
the schema, refused by sim-api beside a cursor) and goes after the release policy's four weekly cycles.
The whole-layer reads (`layer_placements_all`, `layer_digest`, simulation snapshots, placing with room) page the
same way. `layer_skeleton_get` answers at
most 150 nodes and the edges between them with `total`, the `box` every node centre lies in and `truncated`; `layer_placements_all`
answers `count`, `summary {forms [{formId, count}], box}` and the first `limit` (150) rows by `cell`. Tool groups: Console entries in `tools/list` carry `_meta: {"simulator-ai/groups": [...]}`.
Hosts can select `core` plus the domains needed for a task. A tool can belong to multiple groups.
Groups include knowledge (the knowledge-base reads below, with `graph_get`, `actors_search` and `search_all`),
graph, graph_extra (holes, pencil drawings, opening a node, layer settings, the compact and prune
engines, the group layout `layer_layout` / `layer_layout_revert`), flowchart (`flowchart_check` and the layer reads it goes with), smart_forms, forms, finance, finance_setup, triggers (make, bind and end a trigger, its call history and the re-send, with
the sharing tools a trigger's delivery needs), people, files, meetings,
jobs (with the Smart Form resources, release archive and install tools and the Market's `market_*`), charts, simulation, corezoid and long_tasks (AI Console long tasks, with `layer_get` and `attachment_upload`). The plain `console` catalog is a curated subset,
not the union of all these groups. Use `tools/list` for the current inventory. The knowledge-base write tools:
`ontology_apply` is in graph (the plain catalog's budget has no room for it), saved views in forms (and charts),
the person's memory (`memory_get`, `memory_save`) in core. The knowledge-base reads are in knowledge, and
`ontology_get` and `entity_context_get` also in core; none is in the plain catalog (its 109.5 KiB budget has under 1 KiB left, `ontology_get` alone is 2.3 KiB).

## Knowledge-base reads, long periods and AI Console dialogs

`ontology_get`, `entity_context_get`, `graph_traverse`, `graph_path_find`, `actor_backlinks_get`, `history_list` and
`graph_tree_get` call the public methods of the same name (`ontology/get`, `actor/context/get`, `graph/traverse`,
`graph/path/find`, `actor/backlinks/get`, `history/list`, `graph/tree/get`), pinned in `contracts/parity-openrpc.json`
from sim-api `feature/ai-knowledge-base` (see `parity-source.json`). They are console-only for now. `entity_context_get`
is compact unless `full: true`: data values and comment texts are cut at 300 characters, history values at 200, and
the neighbor groups of money edges (`transfersAmount_<nameId>_<currencyId>`) become `transfers [{direction, actorId,
title, amount, account, currency, transferIds}]`, the weights summed per counterparty, account and direction
(the type's last `_` segment is the currency, as sim-api reads it); a group with more edges than `perType` marks its
lines `partial` with their `edgeTypeId` (and `transfersHasMore`). `graph_get` adds `transfers [{from, to, amount,
edgeTypeId, transferId}]` for edges with a weight and a linked actor. A money edge's `linkedActorId` is the
transfer's Transfers actor (control-tasks makes one per transfer, ref = the transfer id): both tools read those
actors' `ref` in one `batch` of `actor/get` and name the transfer; one the caller may not read stays as
`transferActorIds` / `transferActorId`.

`history_list` maps `field` to the key history rows store: a template field named by its id or title (any case) is
sent as `data.<id>` (one `actor/get` + `form/get`; `fieldKey` in the answer), anything else as given; `from`/`to` in
Unix seconds are sent in ms, as on every ledger, reaction and chart read (below). `graph_traverse`, `graph_path_find` and `graph_get` add
`edgeTypes [{id, name, role}]` for the types of their edges from `ontology/get {fields: ["edgeTypes"]}`; a type that
list lacks and whose edge has a weight is `role: transactions`; a failed read leaves the answer as it is.

`layer_digest {layerId, full?}` reads the layer actor (`data.accounts`), `graph/layer/stats/get`, every node placement
and each actor's `actor/context/get` (`actor`, `data`, `accounts`, `neighbors` over every edge type, 50 per type and
direction; at most 500 actors) in non-atomic `batch`es of 25, four sent at once. A card it could not read for any
reason but `accessDenied` leaves its actor listed by id only, at level 0, and a note says how many. Levels come from each actor's hierarchy parent on the layer.
`balances` are each actor's fact credit − debit of the pairs the layer shows (every non-zero pair without such
settings, or with `full`); `balanceSums` add them per template and account (`sumOfBalances`), never across templates.
`transfers` sum the outgoing money edges (`transfersAmount_*`, every account) between two actors of the layer per payer,
receiver and account, with `count`; the 40 largest in a compact answer. A card lists at most 200 neighbors and spends
them on the hierarchy and other links first, so an outgoing money group it cut (`hasMore`, under 50 listed) is read
again alone (`edgeTypeIds: [that type]`, in the same kind of batches, at most 300 such reads). A full answer
stays within 256 KiB: past it the deepest actors, then the smallest transfers, then the deepest balances are left out,
each with a note.

`flowchart_check` reads every placement and edge of a layer (at most 20000 of each) and, for block ids that are not the
platform's own, their titles in the workspace's catalog, then judges them in the plugin ([the rules and the answer](flowchart-check.md)).

Money edges are refused by every edge write (`edge_create`, `edges_create`, `graph_build` by type name;
`edge_endpoints_update`, and `edge_update` with `linkedActorId` or `hole`, by the edge's type through `ontology/get`).
`ontology_apply` transactions without `side` follow the pair's posting side on other actors (`transaction/filter`, last
366 days, transfer legs left out); `account_create` answers it as `postingSide`.

`transfers_filter` and `transfers_filter_count` pass `dateBy` to sim-api (`transfer/filter` re-pinned for it, see
`contracts/parity-source.json` `ledgerDates`): `originalDate` bounds the window by the legs' business date (half-open, as
`createdAt`) and answers it as `originalDate`; with `formFields` or `kind: formFields` sim-api refuses it (-32602). Long
periods are split as for `createdAt`, every window carrying `dateBy`. `entity_context_get` adds `payments` from one `batch` of `transfer/filter`
(last 366 days, 10 each): `{actorIds: [actor]}` and `{query: <token>}` for up to two words of its title that hold a digit.
`graph_traverse` adds `countsByForm`.

**Dates in seconds.** sim-api reads every `from`/`to` of the ledger, history, reaction, trigger-call and chart reads
as Unix ms and answers a window in seconds without an error, as a moment in January 1970 (a balance on a date comes
back 0). The tools that document such a window in ms (`MsDates` on a parity tool; `chart_data_get`) send a value
`0 < v <= 2147483647` ×1000 before the call, silently; 0, values already in ms and absent params go as sent. A
posting's `originalDate` is not converted here: sim-api itself reads one up to 2147483647 as seconds
(`NormalizeOriginalDate`). `transaction_get`'s `createdAt` is matched exactly and is not converted; params documented
in seconds (`actors_filter`, `layer_timeline_get`, `graph_list`) are untouched. This guard is a stopgap: CE-16525 will
apply the same rule to these windows in sim-api, after which it can go.

**Text search switched off.** A host can switch the text search over transactions and transfers off (sim-api
`transactionsTextSearch`, CE-16618). A `query` of `transactions_filter`, `transfers_filter` or their counts is then refused
with -32602 `invalidParams` and sim-api's text, passed on as sent; `ref`, `transferId`, `actorIds` and `accounts` work as before.
`entity_context_get` searches comments for a contract's number, so it answers `paymentsNote` instead of leaving those
payments out in silence.

**Long periods.** sim-api reads transactions and transfers in a window of at most 366 days. `transfers_filter`,
`transactions_filter`, `transactions_list`, `account_transactions_list` and the two `*_filter_count` tools split a
longer `from`/`to` into 366-day windows, newest first, at most 5 (the filters read `from <= t < to`, the lists
`from <= t <= to`: the windows meet without a gap or an overlap on either) (about five years back from `to`; `note` names what was
left unread). Counts are summed (`windows` says how many); pages are joined up to `limit` (default 50), keeping the first
window's other keys, and `next {from, to, cursor?}` is the call that reads on. `offset` is refused for such a period.
`transfers_filter_count` also accepts `cap` (1..1000) across the combined windows. `capped: true` means
the total is a lower bound; `windows` counts only the queries actually issued. When the cap stops a
request longer than five windows, `note` distinguishes the oldest queried window from the planned
five-window ceiling, without claiming the intervening windows were read.

**AI Console dialogs** are Events actors whose `metaInfo.aiDialogParentId` names the layer or Smart Form they belong
to; the console's messages are comments under them. sim-api leaves them (and the comments under them) out of
`actor/search/list` (`actors_search`, `search_all`), `actor/context/get`, `actor/backlinks/get`, `graph/traverse` and
`graph/path/find` for an AI agent's token (a person's token keeps them); the tools pass `includeAiDialogs` through as a
contract param (re-projected from sim-api `feature/ai-knowledge-base` `a5d500b6`, `parity-source.json` `aiDialogs` and
`knowledgeBase`). What sim-api does not filter, the plugin does after the page is read: `layer_actors_search` adds
`metaInfo` to the projection and drops those rows (and the `metaInfo` it did not ask for), counting them in
`aiDialogsHidden` (a page can come back shorter than `limit`); `reactions_list` under a dialog answers
`{list: [], aiDialog: true, note}` after one `actor/get`. `includeAiDialogs: true` turns either off.

## Actor defaults and placeholders

Actors get the editor's colours: without `color`, `actor_create` and `actors_create` pick a random hue of
simulator-ui-kit `themes/actorHues.ts` (the eight chromatic ones; red and slate are never random there either),
`flowchart_layout` gives each block its form's own colour or such a hue, and `layer_placements_create` paints a
flowchart block with its actor's colour when the call has none. Holes: `actors_create`/`actor_create` with
`hole` make a placeholder actor (its data fields are the conditions that close it), `edge_create`/`edges_create`
with `hole` a placeholder edge, and `layer_get` marks `hole` and `closedHole` on nodes and edges. `hole_close`
closes an actor hole with an existing actor or a new one (atomic `actor/create` + `actor/hole/merge`; the new closer
starts from the hole's template and data, its conditions; a hole on a personal Default template the caller cannot view
needs an explicit `formId`, since `actor/create` requires view on the template). The closer must carry the hole's templates
except a Default one. `edge_hole_close` closes a placeholder link with an existing edge
or a new one from the hole's endpoints and type (`edge/create` + `edge/hole/merge`); `hole_conditions_get`,
`hole_reopen` and `edge_hole_reopen` are the dry run and the reverts (`console-full`).

`SIMULATOR_AI_PROFILE=console` can run per AI Console request under the initiator's own
`SIMULATOR_AI_AUTHORIZATION`. Hosts supply the current layer, actor or application context. Writes are plain public calls: no receipt keys and no contract
preflight, because sim-api deduplicates Console retries. Results follow each tool's declared projection; actor reads can include the full data document. The run's prompt carries sim-api's "Current context" (the layer, actor and Smart Form the user has
open): `layer_create` and `layer_placements_create` tell the agent to build on that layer unless the user names
another, never on a new one.

## Tool behavior

Expand an entry for its calls and result semantics. Profile membership is in the
[generated catalog](tool-catalog.md).

<details>
<summary>actor_get</summary>

**Public calls:** `actor/get`

**Result:** Backend actor shape, including `data`; `fields` narrows the result and `with` requests related data.

</details>

<details>
<summary>actor_create / actor_update</summary>

**Public calls:** `actor/create` / `actor/update`

**Result:** Defaults to id, title, description, formId, status, ref and color; caller-provided `fields` changes that projection.

</details>

<details>
<summary>actors_create / edges_create</summary>

**Public calls:** one atomic `batch` of `actor/create` / `edge/create` (edge types by name)

**Result:** actors / edges in input order; one failed item fails the call with its index and creates nothing.
`actors_create` keeps its actors out of the caller's recent list (`addToRecent: false`); with `operationId` they carry
refs `gb:<operationId>:<index>` and a repeated call answers the same actors (`actor/by-ref/get`) instead of new ones.

</details>

<details>
<summary>ontology_apply</summary>

**Public calls (dry run, reads only):** `form/list` (a template by title), `form/get` (its fields), `actor/get`
(existing actors and sources), `edge_type/get`, non-atomic `batch`es of `actor/by-ref/get` (the operation's own
actors), `actor/search/list` (same title) and `actor/filter/list` (`queryData {"$or": [{"aliases": {"$all":
[name]}}]}`), `account_name/list`, `account_currency/list`, `account_actor/get`, `account_form/list`, and — when the
patch posts — `ontology/get {fields: ["ledgerWrite"]}` for the ledger mode `simapi|legacy|mixed` (a stand without it
answers `unknown`; `mixed`: each account name is posted by its own API, its `ledgerBackend` from `account_name/list`
(platform names left out), and the dry run marks `skipped` what a name on the legacy API stops — every transaction (one
atom) when a transaction has one, else the first transfer with one and those after it — with the name in its `detail`);
with a layer and transfers, `actor/get` of the layer's `data.accounts`. **Apply:** with a layer, `graph/layer/actors/list` once; one atomic
`batch` of `actor/create` (ref `gb:<operationId>:<key>`), `graph/layer/actors/manage` (nodes, then edges by
`$<item>.nodes.<n>.laId`), `edge/create` (`forceDirection`) and `account_actor/create` (`ignoreIfExist`), at most 100
items; edges between actors already on the layer are drawn after it, in one `manage`, only when the layer does not
show them between those two node placements; that `manage` also removes these edges' placements without
`laIdSource`/`laIdTarget`, even of an edge already drawn. Then
`transaction/by-ref/get` + `transaction/atom/create`, and `transfer/by-ref/get` + `transfer/create` per transfer, refs
`<operationId>:<key>` (legs `…:f<i>` / `…:t<i>`; closing a hold names `parentRef` of the hold's legs). A
transaction's or transfer's `originalDate` (Unix ms, 2147483648…2147483647000: the patch refuses seconds, which sim-api
would read as seconds) is sent as `originalDate` on its leg — on every leg of a transfer, and a hold's close without
its own takes the hold's (the date a posted hold keeps, told in `detail` when the dry run showed the patch's or when
an earlier posted hold's legs are not read back; else the patch's); without it sim-api dates the leg at posting time. A posting found by its ref keeps the date it was posted with (`transaction/by-ref/get`'s
`originalDate`, `transfer/by-ref/get` `with: ["legs"]`, its own legs by ref): the answer shows the kept one when a date
was set, and a repeat asking another date says so in `detail`. With a layer
and transfers (not on a legacy ledger; after a refusal in a mixed one, only the transfers posted or found posted
before it), one `actor/update` of the layer adds the transfers' account pairs to its
`data.accounts` after the ones it has (as `layer_settings_update` writes them, the old `accountName`/`currency` keys
cleared, at most 32): the Graph Editor draws transfers only for the pairs a layer names.

**Result:** `done`, `actors [{key, status create|created|exists|existing, actorId, candidates}]`, `edges`, `accounts`,
`postings [{key, kind, status plan|posted|exists|skipped|failed, ref, originalDate, id}]`, `ledger simapi|legacy|mixed|unknown`
(an apply says `mixed` when a posting of the patch was refused with `ledgerWrongAPI` or `ledgerMixedBackends` in a mixed
workspace: phase b stops there, the rest `skipped`),
`layerAccounts` (the pairs added to the layer, or on a dry run to add),
`bulk`, `warnings`, `summary`. Problems (all of them) come back as one error before any write. The data key
`aliases` (a list of strings) holds an actor's other names; it is not a template field and not in full-text search.

</details>

<details>
<summary>saved_view_create / saved_views_find / saved_view_run, memory_get / memory_save</summary>

A saved view is an `ActorFilters` actor (`form/system/get`, `actor/create`): `data.filter` is the JSON string the filter
editor writes, with `formId`, `selectedForms`, `q` (`field=value&other>=10||…`, values without `&` or `|`), `status`
and the order; `saved_view_run` is `actor/filter/list` (and `actor/filter/count`) with `filterActorId`.
Personal memory is a section of the description of the person's twin (`actor/by-system_obj/get {objType: user}`; the
user is the one the Simulator JWT names, found via `user/list`; without viewUsers `selfUserId` finds the twin and its
access rule must carry the JWT's SuperAdmin id; a credential that names no user is refused). The memory block is the
line `[h3]AI memory[/h3]` and the memory lines right after it with no other line between them; the first line that is
not a memory line (a blank line, a paragraph, a next `[h3]`) ends it, and everything after it is the person's text,
never read as memory even when it looks like a memory line (a `- [x] done` checklist). Everything outside the block
(the agent profile `# Agent`, the person's text) is kept byte for byte. Its lines are `- [category] fact #tag` (category in
English, the fact in the person's language) and `- relation_type [actor=<id>]Title[/actor]` (`[[Title]]` and
`[[actor:<id>]]` from the model become the chip); a fact's brackets
are written as parentheses and its category as sim-api writes it (`preference`, `role`, `responsibility`, `works_with`,
`rule`, `note`); at most 8 KiB with the heading, as sim-api counts. `memory_save`
checks the change against the method's limits (at most 50 facts of up to 1000 characters) and sends it — `notes`,
`relations` (type, actor id from a chip or `[[actor:<id>]]`, or the title of a `[[Title]]`), `forget`, `forgetAll` — to
sim-api's `actor/memory/save`. sim-api (`service_ai_memory`, the writer its automatic memory shares) writes block and
edges in one transaction under the twin's lock: a relation is an edge from the twin (`hierarchy` by default), marked
`aiSource: memory`; a title resolves to the one actor of that title the caller sees, else it stays a text fact; the
relation lines follow the graph (a link deleted in the UI drops its line, a line the person deleted takes its memory
edge); forgetting deletes only memory edges; past 8 KiB the oldest links go first. The plugin draws or deletes no edge
itself. A legacy `data.aiMemory` text is shown by `memory_get` (`legacy: true`) and moved by the next `memory_save`
(notes in batches, each relation on its own); the key then keeps only what sim-api refused (a relation to an actor that
is gone, a note over the limit), cleared with an `actor/update` of that key only.

</details>

<details>
<summary>graph_build / graph_build_delete</summary>

**Public calls:** `graph/layer/actors/list` (the layer, once), then atomic `batch`es of up to 99 `actor/create` plus the
`graph/layer/actors/manage` that places them by result reference, and of up to 99 `edge/create` plus the `manage` that
draws them (on a layer with edge placements: `graph/layer/edges/list`, then one `manage` that draws the edges not drawn
between their two node placements and removes the edges' placements without anchors); `edge_type/get` per edge type;
`actor/by-ref/get`, `actor/search/list` (Layers, the title) and `actor/create` for `newLayer`: a new operation whose
title a visible layer already has (spaces and case aside) builds nothing and answers `done: false`, `existingLayerId`
(the newest of them) and a `warning` saying to build on it, unless `allowDuplicateTitle`.
Delete: the layer read,
then `batch`es of `actor/delete`.

**Input:** nodes and edges are short tuples (`[key, title]`, `[from, to, name?]`) or objects; call-level `formId`,
`kind` and `edgeType` are defaults. **Result:** `done`, `layerId`, `nodes`/`edges` `{total, done, existing}`, `area`,
`ids` only for the keys asked for; `chunks` (runs of batches by outcome), `error` and `resume`
only when something is left to build. A finished call of two or more nodes and no `edges` adds a `hint`
(not an error): the edges-only `graph_build` that would link them. Never the input back. Up to 2000 nodes and 4000 edges a call. Every actor carries the ref
`gb:<operationId>:<key>` (unique within its template) and stays out of the recent list; a repeated call builds only
the keys that are not on the layer. Layouts: ranks top to bottom with every node's children in a block under it (rank order by
barycentre; more than six childless children fold into a near-square block; a row wider than `rowCells` is narrowed,
then wrapped inside the parent's block), whole ranks for flowchart blocks, a grid, or given cells; never over an
occupied cell (the call is refused before any write). Without `origin` a section takes the highest free place within
80 columns, so sections fill rows.

</details>

<details>
<summary>flowchart_blocks_list</summary>

**Public calls:** `form/flowchart-block/search`

**Result:** formId, title, blockId, `hasMore`; with `blockIds` also ready `data` and `layerSettings`

</details>

<details>
<summary>flowchart_layout</summary>

**Public calls:** `form/flowchart-block/search` (read-only)

**Result:** per node formId, data, grid position and layerSettings; `returnEdges`. Up to 100 blocks and 500 edges;
a rank wider than 60 cells wraps; `origin` is the layout's top-left cell.

</details>

<details>
<summary>layer_create</summary>

**Public calls:** `form/system/get` (`Layers`) + `actor/create`

**Result:** layer actor

</details>

<details>
<summary>edge_create</summary>

**Public calls:** `edge_type/get` (default `hierarchy`) + `edge/create`

**Result:** id, source, target, edgeTypeId, name

</details>

<details>
<summary>layer_placements_create</summary>

**Public calls:** `actor/get` (the layer's `data.anisotropy`) + `graph/layer/actors/list` (what each placement holds: a cell, an open box, a block's box) + `graph/layer/actors/manage` (create only); a flowchart node is border-snapped and gets the block's `areaPicture`. A taken area is refused, or with anisotropy made room for: atomic `batch` of `graph/layer/actors/offset` (a seam through the area) + manage. `expand` on the only node places it open (the `layer_node_expand` bag, its push first)

**Result:** nodes `{laId, actorId, position, cell}`, edges `{laId, edgeId, laIdSource, laIdTarget}`, `moved` (each node once), `opened {expandType, area}`, `covers`

</details>

<details>
<summary>layer_positions_update</summary>

**Public calls:** `graph/layer/actors/positions/update`

**Result:** updated count

</details>

<details>
<summary>layer_get</summary>

**Public calls:** `actor/get` (`data.anisotropy`) + `graph/layer/edges/list` + `graph/layer/actors/list` (+ `graph/layer/stats/get` when `hasMore`)

**Result:** compact nodes `{laId, actorId, title, formId, cell, blockId, hole, open}` and edges `{laId, edgeId, laIdSource, laIdTarget, name, hole}` (+ `source`/`target` when a node is off the page), 100 per kind, `anisotropy`, `hasMore` with `total` (best effort: 2 s, none on an error); `full` adds `position` and edge `source`/`target` (limit 200)

</details>

<details>
<summary>layer_node_expand (console-full)</summary>

**Public calls:** `graph/layer/elements/list` (the node) + the layer read above + `form/system/get` (`Scripts`, `Dashboards`) → atomic `batch` of `graph/layer/actor_settings/save` (`expand`, `expandType`, `flaskView`, `nestedFrame`, `expandPushed`, legacy `width`/`height`) + `graph/layer/actors/offset` (anisotropy; the close mirrors `expandPushed`), as simulator-ui-kit `expandOps` / `collapseOps`

**Result:** `{laId, actorId, expanded, changed, expandType, area, pushed, moved, covers}`

</details>

<details>
<summary>layer_viewport</summary>

**Public calls:** `graph/viewport/command` (a ruler `cell` sent as its index: `"C, 7"` → `{x: 2, y: 6}`)

**Result:** `commandId`, `openTabs` (0: the layer is not open, nothing moved)

</details>

<details>
<summary>hole_close</summary>

**Public calls:** `actor/hole/merge`, or `actor/get` (the hole) + atomic `actor/create` + `actor/hole/merge`

**Result:** `{holeActorId, actorId, created, changes}` (+ `closingProgress`, `conditions` with `forceMerge`)

</details>

<details>
<summary>edge_hole_close</summary>

**Public calls:** `edge/hole/merge`, or `edge/get` (the hole) + atomic `edge/create` + `edge/hole/merge`

**Result:** `{holeEdgeId, edgeId, created, changes}`

</details>

<details>
<summary>layer_draw (console-full)</summary>

**Public calls:** `internal/drawing` PNG (2 px per unit, as the editor's Pencil confirm) → `rest/upload` → atomic `actor/create` (layer's `defForm`, `picture`, `pictureObject`) + `graph/layer/actors/manage` (`layerSettings.image`) + `attachment/attach`

**Result:** `{actorId, laId, picture, position, cell, width, height}`

</details>

<details>
<summary>layer_settings_update (console-full)</summary>

**Public calls:** names → `account_name/list` / `account_currency/list`; `form/get` for the `defForm` title; one `actor/update` of the layer's `data` (`maxVisibleChildren`: 0 off or 1–200, the layer's fan limit for every viewer)

**Result:** `{layerId, keys}`

</details>

<details>
<summary>layer_collapse_get (console-full, graph-read)</summary>

**Public calls:** `graph/layer/collapse/state/get` (the caller's own saved folds and fans, and the layer's `maxVisibleChildren`); with any fold or a fan limit `graph/layer/extent/get` (the zone of the fans, one cell of margin) + `graph/layer/collapse/resolve`; `graph/layer/elements/list` (titles of the folds and fan parents, at most 500). With `laId`: `graph/layer/collapse/children` for a folded fan (paged, `q` by title, the children the user showed excluded), else one page of the fold's hidden placements from the resolve + their titles

**Result:** `{layerId, owner ("you" | "apiUser"), maxVisibleChildren, folds[{laId, title, conditional, condition, summary, visible, gone, hiddenCount, childCount, matchedChildCount, sharedVisibleCount}], fans[{laId, title, childCount, hiddenCount, opened}], fanOpen, fanShown, hiddenTotal, truncated, under{laId, kind (fold | fan), items[{laId, actorId, title, accessDenied}], hasMore}}`

</details>

<details>
<summary>layer_collapse_count (console-full, graph-read)</summary>

**Public calls:** `graph/layer/collapse/count`

**Result:** `{count, childCount, capped}`

</details>

<details>
<summary>layer_collapse_update (console-full)</summary>

**Public calls:** `form/get` (the default `summary` of a fold by condition: "<template>: <q>", balance bounds) + `graph/layer/collapse/state/update` (writes the caller's own `graphCollapse_` / `graphCollapseConditions_` / `graphFan_` user settings and sends `graphCollapseChanged` to their tabs). Refused before any call with an API key (`ApiKey` credential): the state would be the API user's, which no person sees

**Result:** `{layerId, roots, conditional, fanOpen, fanShown, maxVisibleChildren, changed, openTabs}`

</details>

<details>
<summary>ai_console_command (console-full)</summary>

**Public calls:** `ai/console/command` (`parentActorId` a layer or a Smart Form, `command` `open` / `close`, `userId` the person, by default the caller). sim-api sends an `aiConsoleCommand` frame to the person's tabs that show the page; `open` answers the person's open dialog under the page (the Event their own console shows, created when the last one ended) and gives a caller other than the person view on it. Put messages and forms into the console with `reaction_create {rootActorId: dialogId}`. Another person's console (`userId` other than the caller) only with an API key, the system user or the workspace owner: a regular member gets `accessDenied` and drives only their own. A `userId` that is not an active member who can open the page gets one uniform `accessDenied`; the AI Console off is `notAvailable`. Refused before any call with an API key and no `userId` (an API key has no console; sim-api answers `invalidParams`). Not in the plain `console` catalog: a run's own console is already open; the tool is for an external agent or a backend bringing a person's console up

**Result:** `{commandId, command, userId, dialogId (open), openTabs (a layer: the person's tabs on it now), pending (a layer with no such tab: the open applies when they open it, while the dialog lasts)}`

</details>

<details>
<summary>long_task_* (console-full, group long_tasks)</summary>

**Public calls:** `ai/long_task/kinds` (every kind the stand runs: `targets`, `defaultTarget`, `templates` `{ref, title}`,
`estimate` and `manifest`, the kind's long Hermes profile's own `kind.yaml`, or null), `ai/long_task/prepare` (`kind` from
`long_task_kinds`, `title` (≤ 200 characters), `target` — one of the kind's targets: `{mode: template, template?}` (a new layer
from one of its templates, the first by default), `{mode: scratch}` (a new empty layer), `{mode: layer, layerId}`, `{mode: none}`;
absent: the kind's `defaultTarget` — `sources` 1..50 (a task holds at most 50 in all) of `{kind: url, url}` (http/https, no user info), `{kind: text, text}` (at most 200000 bytes),
`{kind: attachment, attachmentId}` (a file the person attached, by its id), `params` — the answers to the kind's typed
`clarify` questions by question id: a string, option ids or a bool (never null), ≤ 8 KiB, never `sources` or `target`; a
required typed question without a default must be answered; `notAvailable` while the kind's manifest cannot be read: retry), `ai/long_task/get`, `ai/long_task/list` (`status` a list: `["active"]`, `["all"]` or distinct
statuses; newest first; `limit` 1..50, default 20, `offset`), `ai/long_task/message` (`taskId`, `text` ≤ 16384 bytes after trimming,
`attachmentIds` ≤ 20; its http(s) links and files become sources, and a completed task wakes for a follow-up step), `ai/long_task/source/add`
(`taskId`, `sources`) and `ai/long_task/cancel` (sim-api CE-16314). prepare only makes a draft: sim-api estimates
it and writes a card (`treeInfo.extra.aiLongTask`) into the turn's reply; the person starts the task with Confirm,
which calls the internal `ai/long_task/confirm` under their own session. prepare answers at once: for a kind with an
estimate profile the estimate is preliminary (the sources' size, `rough`) with `estimating: true` until `estimateUntil`
(Unix ms), and the profile's estimate rewrites the card in the background — the agent does not wait or call again for
it, and the person may confirm meanwhile. Only an AI Console turn's run token may prepare
(`accessDenied` otherwise, and for a run whose turn is not the caller's in this workspace). `taskId` is the decimal id the list gives. A stand without long tasks configured answers every method `notConfigured`. The reply holds one card: a second prepare in the turn replaces it. The client refuses before any
call an empty kind, a target whose fields do not match its mode (`layerId` only and always with `layer`, `template` only with
`template`), a source whose field does not match its kind and a status filter that is not
`["active"]`, `["all"]` or distinct statuses (active leaves completed out), and refuses an answer that is not the draft, target
(mode, template, layer) or task asked for, a list page longer than `limit`, or a kind list with a kind without id, repeated, or
whose default is not among its targets. The plugin names no kind: sim-api validates it (and `params` against the kind's
manifest). `long_task_kinds` tells the agent each kind's
id, title, targets, `defaultTarget` and templates, and from its manifest the description, intro, inputs and `clarify` — the
title, description, intro, questions and option labels in `lang` where the manifest's `i18n` has them; a kind without a manifest (or with another kind's) has only the
generic fields. Where sim-api has long tasks configured, its router adds the group `long_tasks` to **every** AI Console
turn (a fallback turn's too; no words of a kind select it): its presence is no hint to use it, and the skill offers a long
task only for a listed kind. Each source of a confirmed task runs as iterations of the kind's long Hermes profile
(repository `pong/long-hermes-profiles`), which writes through this plugin's tools — `attachment_read` part by part,
`ontology_apply` / `atom_transaction_create` with each row's `originalDate`; the envelopes between sim-api and that
agent are sim-api's protocol `docs/ai-long-tasks-protocol.md` (repository `sim-api`), not the plugin's.

**Results:** kinds `{kinds: [{id, title, description?, intro?, inputs? [{name, required, description?, accepts?, prefer?}],
clarify? [{id?, question, when?, type? (text | textarea | url | select | multiselect | boolean), options? [{id, label}],
default? (a string, a bool or option ids, by type), required? (a typed question: true unless the manifest says false)}], targets, defaultTarget, templates?}]}`; prepare `LongTaskDraft {draftId, kind, title, target {mode,
template? {ref, title}, layer? {id, title, graphId?}}, sources, estimate {seconds, rough,
entities? [{kind, label?, total, matched}] (the kind's estimate profile's own kinds, in its order), notes?}, capUsd, budgetLeftUsd? (what the person's AI budget has left; 0 is spent, absent is no limit or unknown), expiresAt,
estimating?, estimateUntil?, params?}`; get and cancel `LongTask {id, kind, title, status, stage,
percent, layer?, result? {layer?, actors? [{id, title?, formId?, change?}], actorsTotal?, createdTotal?}, taskActorId, sources, question?,
usage {costUsd}, capUsd, report?, error?, createdAt, updatedAt, canCancel, params?}` (a cancel a worker still has to carry out answers the
old status with `canCancel` false); list `{list}`; message `{delivered: steer | inbox, sources}` (the sources it added); add_source `{sources}` (a duplicate is
`skipped` with `duplicateOf`). Skill `simulator-ai-long-tasks`.

</details>

<details>
<summary>smart_form_create</summary>

**Public calls:** `application/create` (`cduVersion: 2`)

**Result:** appId, ref, developEnvId, productionEnvId

</details>

<details>
<summary>smart_form_components</summary>

**Public calls:** `cdu/catalog/get`

**Result:** with `brief` every type's kind, category and label; with `types` or `kind` one line per prop, event, state key and api method (TypeScript-like, `$ref`s resolved, enums inlined, inherited HTML/aria/on* attributes left out; Stack+Form 60 KB of schema → 4.7 KB); `schema: true` the validator's JSON Schemas

</details>

<details>
<summary>smart_form_reference_grep / smart_form_reference_read</summary>

**Public calls:** `cdu/catalog/get` (all types, once per 10 minutes per process) for `components`; `protocol` and `examples` are embedded

**Result:** plain text, grep-like: case-insensitive RE2 hits `doc:line: text` with context lines and the section heading (≈ 6 000 chars at most); reads by line or by section `doc/<section>` (8 000 chars a page); see "CDU reference"

</details>

<details>
<summary>smart_form_data_form_create</summary>

**Public calls:** `form/create` (data template)

**Result:** formId and a ready page whose button submits via `form/submit` into it

</details>

<details>
<summary>smart_form_files_get</summary>

**Public calls:** `application/env/list` + `application/struct` (develop, never with sources); + `app_file/get` per file read (at most 20)

**Result:** folders/files by path with `sourceHash`, `developEnvId`, `productionEnvId`. Sources on request (`paths`: the named files and
folders; `withSource`: every file) within 40,000 characters per answer: files past that come without `source` and `note` says how to read
them; one file too long alone is cut with `next` (read on with `offset`). `outline: N` answers pages and definitions as one line per node
(`Type#id props on:events`, `+n` nodes below level N); with one file in `paths`, `nodeId` (a node id or a JSON Pointer) answers that part
as `node`, or its outline. `missing`: paths that name nothing

</details>

<details>
<summary>smart_form_page_patch</summary>

**Public calls:** `application/env/list` + `application/struct` (by `path`) + `app_file/get` + `app_file/update` (`ifMatchHash` = the hash read)

**Result:** RFC 6902 ops (add, replace, remove, move, copy, test; with `nodeId` relative to that tree node) on one develop JSON file (a page config or a definition `definitions/<name>`; a `$ref` instance takes no type, props, children or actions), all or none: `{appId, fileId, path, sourceHash, applied}`, never the source

</details>

<details>
<summary>smart_form_files_update / smart_form_files_create</summary>

**Public calls:** `app_file/update` / `app_file/create`

**Result:** id, folderId, title, sourceHash. An update with `source` requires `ifMatchHash` (the `sourceHash` read): a file changed since
is not written, and the error names its hash now and the node ids the sent source lacks (never the stored source)

</details>

<details>
<summary>smart_form_folders_create</summary>

**Public calls:** `app_folder/create`

**Result:** folders with ids (a page is `pages/<page>`)

</details>

<details>
<summary>smart_form_release</summary>

**Public calls:** `application/env/list` + `application/struct` + `app_file/get` per page config (the pending check) + `release/create` (develop → production; optional `title`, the version label, and `description`, what changed)

**Result:** `{appId, releaseId, releaseNumber, status, ready, marker, archive?}`; `archive` `{state, taskId?, size?, error?, archiveReleaseId?}` is the `.graph` archive sim-api builds of a CDU v2 release in the background (`building` right after the release; its download comes only from `smart_form_release_archive_get`)

</details>

<details>
<summary>smart_form_release_get</summary>

**Public calls:** `application/env/list` + `release/get` (without `releaseId`: `route/key/get` names the active one)

**Result:** same release result

</details>

## Smart Form resources, release archives and installs

A CDU v2 Smart Form can declare what it uses from outside itself in a root file `resources` (`accountTemplate` for
an account template, `actors` for a template's actors or one actor: a graph, another Smart Form or any other actor); pages read a member's id as `{{ $resources.<key> }}`
and `page/render` substitutes it. Every release of such a form also builds a `.graph` archive of the released env: the
form, its members and nested Smart Forms. These console-full tools (group `jobs`, with `graph_file_upload` and
`task_get`) are one public method each, pinned by `contracts/resources-openrpc.json` (`resources-source.json` names
the sim-api revision):

| Tool | Public method | Kind |
| --- | --- | --- |
| `smart_form_resources_check` | `application/resources/check` | read (Modify on the form): member status `ok` / `staleId` / `missing` / `noAccess` / `wrongKind`, usage, unresolved expressions |
| `smart_form_resources_resolve` | `application/resources/resolve` | read: `$resources` paths to ids, as `page/render` does |
| `smart_form_resources_recreate` | `application/resources/recreate` | write: an import task that brings missing members back from a release archive; touches no env or file |
| `smart_form_release_archive_get` | `release/archive/get` | read: state, size and, when ready, `fileName` and `downloadUrl` (works without a session: only for the user who asked) |
| `smart_form_release_archive_retry` | `release/archive/retry` | write: rebuild a `failed` archive |
| `smart_form_install_preview` | `application/install/preview` | read (import permission): what an install of an uploaded archive would do |
| `smart_form_install` | `application/install` | write: a new Smart Form from an uploaded archive (`fileName` mode only; `template` is not offered); `authorize` names the forms that may call the API with the installer's session |
| `smart_form_upgrade` | `application/upgrade` | write, destructive, **provisional** (sim-api P5): sync a newer archive into an installed form's develop env |

The archive is uploaded with `graph_file_upload` (its `fileName` is the storage key these tools take) and each import
is followed with `task_get`. `corezoid_project_get` and `corezoid_project_bind` also answer `embeddable` and, when it is
false, `embedBlockedBy` (`xFrameOptions`, `frameAncestors` or `unreachable`): whether the Corezoid admin may be shown in
an iframe on the stand. The release list and rollback answer each release's `archive` as the backend writes it.

## Graph templates Market

The Market is the stand's catalog of ready-made Smart Forms and graphs (sim-api CE-16500), browsed from the
workspace in the *Market* section of the platform. Its consumer side is public: these console-full tools (group `jobs`) are one
public method each, pinned by `contracts/market-openrpc.json` (`gen-graph-contract -profile market`;
`market-source.json` names the sim-api revision). Publishing a template stays in the platform and has no tool.

| Tool | Public method | Kind |
| --- | --- | --- |
| `market_access_get` | `market/access/get` | read: `state` (`notConfigured`: no Market, every other tool is refused with `marketNotConfigured`), `canInstall`, the browsable `sources` |
| `market_categories_list` | `market/category/list` | read: categories with the number of visible templates |
| `market_templates_list` | `market/template/list` | read: one page of template cards (filters `categoryId`, `kind`, `contains`, `query`; `sort`; `cursor`) |
| `market_templates_count` | `market/template/count` | read: the count for the same filter, capped by `cap` |
| `market_template_get` | `market/template/get` | read: one template with its versions, contents, requirements and statistics |
| `market_installed_list` | `market/installed/list` | read: the copies installed in the workspace, with their template, version and rating |
| `market_install_preview` | `market/template/install/preview` | read: what an install (or, with `actorId`, an update) would create and what exists already |
| `market_install` | `market/template/install` | write: an import task creating a new root Smart Form or graph (`appRef`, `title`); `members` per existing item, `authorize` never implied |
| `market_upgrade` | `market/template/upgrade` | write, destructive: an import task replacing a Smart Form copy's pages by another version (`dataPolicy` required); graph copies are refused |
| `market_rate` | `market/template/rate` | write, idempotent: 1-5 stars, by the person who installed the copy only |

Installs and updates are followed with `task_get`. Ratings and install counts are kept by the Market itself; the
tools only pass them through. `authorize` takes Smart Form refs in the archive (the preview's `root.ref` and its
`kind: smartForm` items), never the new `appRef`. Only a signed-in person uses the Market: with an API key
`market_access_get` answers empty `sources`, the lists answer empty and installs are refused (`marketPersonsOnly`).
In the AI Console the router selects `jobs` for a Market request from sim-api CE-16500 M6 on. Skills: `simulator-ai-market`
(find, install, update, rate) and `simulator-ai-market-prepare` (for publishers: check a Smart Form or graph, release it and
write the card's texts; the person publishes in the platform).

## Flowchart workflow

`flowchart_blocks_list` (kinds) → `flowchart_layout(nodes, edges)` → `actor_create(formId, title,
color, data)` per node → `layer_placements_create` nodes with the layout's `position`, `layerSettings` and the same
`color` → one `edges_create` (`name` is the label) → `layer_placements_create` edges between the node `laId`s →
`layer_get` to read it back. Cells follow the Graph Editor rulers (simulator-ui-kit `utils/src/graphCoordinates.ts`,
ported as `publicapi.CellOf` / `CellCenter`): `"C, 7"` is column C, row 7; columns run A…Z, A1…Z1, A2…, `-A`… left
of the origin, rows 1… down and `-1`… up, no 0; the cell `A, 1` is centred on the origin. `layer_get`,
`layer_placements_create` and `flowchart_layout` answer each node's `cell`, and `layer_placements_create` /
`layer_positions_update` take `cell` instead of a position (the cell's centre). Geometry follows Graph Editor: a cell is 50 units and grid lines lie on cell
boundaries (25 + 50k); a position is the block centre and a block's top-left corner sits on a grid line, so a
block of whole cells fills whole cells. The layout ranks nodes top to bottom (loop-back edges excluded from
ranking) with three free cells between blocks and ranks. Like the editor, the placement carries the block
silhouette as `areaPicture`, which makes it graphic, so sim-api keeps that position instead of snapping the centre
to a multiple of 50 (half a cell off for even-sized blocks).

## Smart Form workflow

A submitted form saves values as an actor of its own data template.
`smart_form_create` first, then `smart_form_data_form_create` creates that template from the fields and returns a ready page (a Form node, bound
inputs, a button that validates and calls `form/submit` via simapi with the template's formId). Its limits: field
types are only text, number (an `edit/float` field and a `float` TextInput), date (a calendar holding
`{startDate, endDate}`) and select, all in one section; empty values are left out of the submit (its `formData`
filters the Form's `vm` values); the actor is titled by the first text field, or in a template without one by the
template title (its first 255 characters), so every record of a template without a text field has the same
title; text of the agent holding `{{` is written as a JSONata string literal, so the renderer shows it as typed;
the stand must serve `form/submit`. A submit needs View on the template, which only its creator has, so the page
passes `appId`: `form/submit` then lets whoever may open that Smart Form (its `sharedWith`, as `smart_form_create`
set it) submit into a template its released page names. Page writes refuse a `form/submit` without a template and a `formData`
filter reading another Form, and set its `accId` to the host workspace and its `appId` to that Smart Form; other submits (via Corezoid, other
methods) are left as they are. A page that sends nothing yet (inputs with an action-less button but no Form, a Form that neither a form.submit names
nor any action passes on: `vm.<valueKey>` in a `simapi.call`, `widget.call`, `bus.publish`, `navigate.local`/`navigate.route` or `copy`, their `onError`/`notify` follow-ups not counting)
is saved with `pending` naming what is missing, so a large page can be built section by section; `smart_form_release` reads the develop
page configs (one `app_file/get` each, so a large form stays under the response limit) and refuses to release one still in that state.
`smart_form_page_render` (in the plain `console` catalog) answers `{ok, pageId, nodes, bindings, vmKeys, locales, bytes, integrations?, warnings?}`
unless `full` is sent: a written page is verified by rendering it, not by reading it back. `integrations` names the
providers the render hands the runtime, whichever they are (only their names: keys, the viewer's pseudonym and email stay
out): the analytics providers and, for a page with an `IntegrationWidget` block, the widget providers whose services the
workspace allows (`amazonConnect`; the allowed instances stay out). A widget provider that needs no workspace list is
never named: `onfido` loads its SDK from Onfido's own host and gets its token from the page's view model. It is absent
when the environment has no provider enabled with its credentials, or the workspace's rules withhold them all
(integrations switched off, a provider turned off, a self-hosted PostHog host or a Google Analytics server container no
longer allowed), and the page opens no allowed widget. `full` returns the render as it came, except `integrations`:
there too only the providers' names, so none of its keys, hosts, widget origins, the viewer's pseudonym or email reaches
the model. Nor does an Onfido SDK token: the view-model value an `onfido` `IntegrationWidget` binds as `initOptions.token`
(`{{ vm.a.b }}`) is left out, a token written or resolved into the page reads `[redacted]`, and a binding the plugin cannot
follow withholds the whole view model with a warning. Then
`smart_form_files_get` → `smart_form_files_update` of `pages/index/config` → `smart_form_release`; a later change to a page is
`smart_form_files_get {paths}` → `smart_form_reference_grep` / `smart_form_reference_read` (or
`smart_form_components {types}`) → `smart_form_page_patch` by `nodeId`. Its
`ready: true` (status `active`, snapshot kept, production env) comes with `marker: "appId: <appId>"`. The
agent ends its final answer with that line, and sim-api reads it from the Markdown (the Hermes run stream carries
no tool results) to put `appId` into the reply reaction with `appSettings.autorun`.

## CDU reference

Use `smart_form_reference_grep` to find relevant reference sections, then
`smart_form_reference_read` to read them. `smart_form_components` describes component
schemas and examples for the connected backend. The bundled protocol and example documents
cover page structure, expressions, forms, layouts and routes; they record their source
revisions so a maintainer can reproduce them.

Start with the [CDU v2 example](../plugins/simulator-ai/skills/simulator-ai-smart-forms/references/cdu-v2.md),
then check the actual component and page contracts before saving a change. A bundled example
is guidance, not proof that every backend version supports the same components.
