# Changelog

## [Unreleased]

- Holes on a Default template (sim-api CE-16613): the graph skill says that a Default template of the hole is not
  required of the closer, so an actor of any template closes a hole that has only a Default; its other templates stay
  required. `hole_close` with `newActor` asks for `formId` when the hole's Default is another user's: that template is
  personal and creating an actor on it is refused.
- `attachment_read`: a part of a longer text ends with a note that names the next offset and tells the agent to write
  down what it needs before reading on. A long dialog is compressed, which drops the text of earlier parts, and the agent
  went back to the same file after every compression. The description asks for one part per step.
- Hosts with the text search over transactions and transfers switched off (sim-api CE-16618): the `query` param of
  `transactions_filter`, `transfers_filter` and their counts, and the finance skill, say that such a call is refused
  (-32602 invalid params, "disabled on this host") and what to filter by instead. `entity_context_get` answers
  `paymentsNote` there: payments that only name the actor in their comment were not searched.
- Postings to a busy account (sim-api CE-16649): `transaction_create`, `transaction_by_actor_ref_create`,
  `atom_transaction_create` and `transfer_create` wait for it up to 5 seconds, or 2 with `noRetry`, which used to fail at
  once. The `noRetry` param of the four tools says so; `atom_transaction_create` also says that a call refused after the
  wait stored nothing and can be sent again.

## [0.6.0] - 2026-12-24

- New `flowchart_check` (CE-16577, `console-full`): checks every flowchart of a whole layer against the rules of
  flowcharts — Start and End, unreachable blocks, dead ends, loops nothing leaves, branches and their labels — and
  answers each broken rule with the steps that fix it (`kindResult`, at most 40 KiB). With `suggestions` it adds the
  caller's own improvements that fit the layer and says why the others were dropped; items that cannot be approved
  together name each other in `conflictsWith`. With `approved` it tells, before the first write, whether the approved
  steps all hold together: which are done or no longer fit, which pairs undo each other, what errors the rest would
  leave. No model and no writes: the same layer gives the same answer. It uses public methods the
  plugin reads already (`graph/layer/actors/list`, `graph/layer/edges/list`, `form/flowchart-block/search`).
  - New tool group `flowchart`: `flowchart_check` with `layer_get`, `layer_edges_list`, `layer_stats_get` and
    `flowchart_blocks_list`, for the AI Console's long tasks. **An older sim-api relay does not know the name and
    leaves the group out.**
  - The `ai/long_task/get` contract has `with: ["kindResult"]`, the kind's own result for the UI. `long_task_get` does not
    offer it: up to 64 KiB would only fill the agent's context.

- `tools/list` of the console profiles is shorter, so a run spends fewer tokens on every model call. It leaves out the
  validator's `x-validation-rules`, bounds no caller comes near, the `Public <method>.` ending, param descriptions that
  repeat the param's name, and params that do nothing in their tool: paging of `transfers_filter_count` and
  `transactions_filter_count`, the `createAccount` params of `counter_get` and `counter_by_period_get`, rare editor
  state of `layer_placements_manage`. Only the list changes: calls are validated against the full schema, and a param
  that is not listed is still accepted. The trigger bindings are in the group triggers only, no longer in finance_setup
  too: sim-api's router names triggers since 0.21.0, and an older router no longer reaches them.

- Long tasks (sim-api CE-16631): the draft's estimate has no `usd` any more. A task's cost is what LiteLLM names while it
  runs, up to `capUsd`. `long_task_prepare` answers `budgetLeftUsd`, what the person's own AI budget has left, and tells
  the agent to warn when it is below the cap. An older sim-api's `usd` is ignored.

- The Smart Forms skill's Onfido advice matches the `IntegrationWidget` contract for the Onfido Web SDK v14 and later.
  It no longer suggests `useModal` or the `open` / `close` commands: the SDK has no modal, and `useModal` or
  `isModalOpen` stops the verification with `unsupported_feature`. `restart` is the only command, the container and
  callback options are ignored, `sdkVersion` names a release of v14 or later, and any change of the config, a fresh
  token too, starts the flow again. The `E40-onfido` example of the CDU v2 reference, regenerated from the current UI
  kit, now says the last two too. No tool or contract changes.

- CDU v2 reference regenerated from the current sim-api and UI kit contracts. `AvatarGroup` takes a `Tooltip` around an
  `Avatar`, the `CreateSmartForm` example preselects the Market template `smart-form-basic` (the default stays
  `empty`), and the `Market` block has a purpose line. The protocol document now covers `$language` and `$env`, and
  says how `$locale` picks a language (`?lang=`, the English fallback). No tool or skill changes.

- New skill `simulator-ai-market-prepare` (CE-16500): gets a Smart Form or graph ready to be published as a Market
  template. It checks what the template would carry (resources, literal ids, balances, personal data and secrets, links
  leaving the graph), releases a Smart Form after a yes and writes the card's texts within the Market's limits.
  Publishing stays the person's step in the platform: no new tool, no contract change.
  In the AI Console a request to prepare or publish a template brings its tools from sim-api with the matching router
  rule; on an older one the skill asks to name the Smart Form or graph.

- `layer_collapse_get` on an actor's own layer: `formFan` says how its actor's neighbors fold per template and side
  (`groups`: `formId`, `side`, `count`, `hiddenCount`, `opened`), and `laId` + `formId` + `side` lists what one group
  hides. A `layer_collapse_update` no longer drops the groups the user opened in the editor (pinned from sim-api
  develop `30104176`). An older sim-api answers without `formFans`, and the tool keeps reporting one wide fan.

- Ledger routing by account name (sim-api CE-16610, pinned from sim-api `feature/ledger-name-routing` `06922df7`,
  record `ledgerNameRouting`; **re-pin to the sim-api develop merge before release** — `TestParitySourcePin` fails
  until then): `console-full` gains `account_name_backend_update` (`finance_setup`), which switches the API that posts
  one account name's transactions and transfers (`simapi` or `legacy`) in a workspace whose ledger is `mixed`. It does
  not offer `force` (sim-api refuses it to an AI agent) and tells the agent to ask the person first and what each
  refusal means (`ledgerWorkspaceNotMixed`, `ledgerSystemAccount`, `ledgerNotReady`, `ledgerGroupIncomplete`,
  `ledgerBusy`). Those reasons and `ledgerMixedBackends` now reach the model as sent, with `reasonParams`.
  - `account_names_list` / `account_name_get` describe `ledgerBackend`, `ledgerBackendSince` and `ledgerSwitchable`;
    `transaction_create`, `transfer_create` and `atom_transaction_create` say to tell the person about
    `ledgerWrongAPI` / `ledgerMixedBackends` and never retry, split or switch.
  - `ontology_apply` understands `ontology/get` `ledgerWrite: mixed`: the dry run reads each account name's
    `ledgerBackend` and marks `skipped` the postings a name on the legacy API stops, and warns; an apply that meets
    `ledgerWrongAPI` or `ledgerMixedBackends` stops there, answers `ledger: mixed` (before: `unknown`, or `legacy` with a
    web-app sentence that is wrong for a mixed workspace) and still shows on the layer the transfers posted before it.
  - **Requires sim-api with CE-16610**; an older backend answers `account_name/backend/update` as not found.

- Graph templates Market (sim-api CE-16500 M6, pinned at sim-api develop
  `40e790aa`): `console-full` gains `market_access_get`, `market_categories_list`, `market_templates_list`,
  `market_templates_count`, `market_template_get`, `market_installed_list`, `market_install_preview`, `market_install`,
  `market_upgrade` and `market_rate` — browse the stand's catalog of Smart Form and graph templates, preview and install
  one as an import task, list the installed copies, update a Smart Form copy and rate one (its installer only). They
  are in the `jobs` group and pinned by their own projection, `contracts/market-openrpc.json`
  (`gen-graph-contract -profile market`); publishing is not public and has no tool. New skill `simulator-ai-market`.
  - **Requires sim-api with CE-16500 M6** (the `market/*` consumer methods public): an older backend answers them as
    not found for public credentials. The same sim-api routes AI Console requests about the Market to `jobs`.
  - The tools say that `authorize` takes archive refs (`root.ref`, `kind: smartForm` items; never `appRef`), how a
    preview item's `kind` becomes a member's `type`, and that an API key reads an empty Market (person-only).

- `long_task_prepare` and the long-tasks skill say what a task's `title` is: what the task is about in the person's
  language and words (the subject and its main source, when there is one), never a product, project or code name of
  the agent's own nor just the kind's title — the console card is now headed by the kind's title with the task's title under it (simulator-ui-kit
  develop `164e60ff8`). An agent named an extraction task «Fabric Migration: …», a name nothing in the stand holds.
- The forms skill describes the event key `disableCallbackSoundUsers` as it works since CE-16573 (pong-server and
  sim-api): the people and groups whose notifications of a scheduled meeting are off, written as plain `userId`
  numbers of access rules. It used to say "users whose call sound is muted". An entry in the usual `select` shape
  (`"type": "workspaceMembers"`) is skipped by both backends, so the reference says not to write it. No tool changes.
  The meetings and actors skills name the exception, and `moderator` is described as SuperAdmin ids (`saId`)
  everywhere, not a bare `userId`. **Before CE-16573 the key only silences the sound in the web clients.**

- The Smart Forms skill teaches row colours of an events list and the tabs of an actor a list opens (sim-api
  CE-16541: `EventsList.rowStyle`, `detailTabs` on `EventsList` and `ActorList`, the `events` tab kind). The
  components reference reads these props from the stand's own catalog; the new `references/lists.md` adds what a
  one-line prop cannot say: how a field's stored value differs between the actor's own form and a Smart Form, that
  `rowStyle.color` is JSONata without `{{ }}` and with field ids in backticks, and that `detailTabs` replaces the
  standard tabs (without `meeting` the rows lose Join). The CDU v2 reference is regenerated from the current sim-api
  and UI kit contracts and gains a row colour example of `EventsList`. No tool changes.

## [0.5.0] - 2026-12-17

- `page/render` is re-pinned at sim-api develop `0325ee48` for its new `refreshCatchUp` param (record
  `pageRenderRefresh`): with it, a page whose Corezoid `/get` declares no `refreshOn` is scoped to its Smart Form
  actor and re-rendered on other changes at most every 15 s (`refresh.catchUpMs`). `smart_form_page_render` does not
  send it, so its answer is unchanged. The Smart Form logic skill now tells process authors to always return
  `refreshOn` and what happens without it.

- A create-edge item of `layer_placements_manage` without `laIdSource` / `laIdTarget` is now anchored by sim-api:
  `graph/layer/actors/manage` fills in a missing anchor when that end's actor is on the layer exactly once (the
  creates and deletes of the same call counted) and returns it in `edges`, or the whole call is refused with
  `invalidParams` naming the edge and the end (it used to be stored without anchors, counted but not drawn). The
  graph skill says when an anchor may be left out and how to find a placement's `laId`. The anchor descriptions of
  the method are re-projected (record `edgeAnchors`).
  - **Requires sim-api with pong/sim-api!692** in the same release train or earlier: an older backend stores such an
    edge placement without anchors, counted but not drawn.

- Release process: a production hotfix no longer needs main's branch protection lifted. The required Develop only
  check admits a same-repository `hotfix/*` PR into main when it starts from main or the latest tag, brings no
  develop commit (cherry-picks pass), main carries no unreleased develop work, and its head is at the next patch
  version with a CHANGELOG section; sim-deploy `github hotfix` then tags, publishes and opens the back-merge PR
  (docs/release.md, Production hotfix). The non-required Branch policy no longer admits `release/*` into main.

- Actor avatar from the AI Console: `actor_update` takes `picture` (the fileName of an image stored in the
  workspace, e.g. another actor's avatar; `""` removes it) and `clearPictureObject` (`actor/create`
  and `actor/update` re-pinned at sim-api develop `2e34b1c8`, pong/sim-api!695, where `picture` is described as
  a stored file name), and `actor_create` / `actor_update` describe `picture` as the avatar and `pictureObject` as the graph picture. A
  `picture` that is not a stored file name (a web address, which legacy shows broken, inline data or markup),
  or a `pictureObject` without `img`, with an `img` that is an address, a root path, padded, markup or too
  long, with other keys or with values of another type (the avatar written into `pictureObject.picture`, which the legacy graph draws broken),
  is refused with a hint before the call. The actors skill says how to set, copy and remove an avatar and how to
  repair an avatar written into `pictureObject`.

- Smart Form resources (sim-api `feature/smart-form-resources`, pinned at `38001299`; re-pin to develop once it
  merges): `console-full` gains `smart_form_resources_check`, `smart_form_resources_resolve` and
  `smart_form_resources_recreate` (the root `resources` file: member status and usage, `$resources` paths, missing
  members back from a release archive), `smart_form_release_archive_get` / `smart_form_release_archive_retry` (the
  `.graph` archive each release of a CDU v2 form builds), `smart_form_install_preview` and `smart_form_install` (a new
  form from an uploaded archive; `fileName` mode only, `authorize` never implied) and `smart_form_upgrade`
  (provisional, sim-api P5). They are in the `jobs` group with `graph_file_upload` and `task_get`, and are pinned by
  their own projection, `contracts/resources-openrpc.json` (`gen-graph-contract -profile resources`).
  `smart_form_release` takes `title` and `description`, and it and `smart_form_release_get` answer the release
  `archive`; `corezoid_project_get` / `_bind` describe `embeddable` / `embedBlockedBy`. In the `smart-forms` profile
  `release/create` is re-pinned with `title` / `description` and the `archive` of the release/create and release/get
  results (a backend without them now fails that profile's contract check closed). The smart-forms skill documents
  the `resources` file (schema, keys, canonical storage, the `$resources` grammar), the release archive, install
  with preview and the provisional upgrade.

- "Where is X mentioned" answered "nowhere" for a name typed in a comment: `actor_backlinks_get` finds only chips
  (`[actor=<id>]`) and the default semantic `actors_search` leaves comments out. The knowledge skill adds the text
  search (`search_all`, or `searchType: "text"`) and how to read a comment hit; the backlinks description points there.
- `layer_actors_search` said it searches by title; sim-api matches the word starts of the title and the description
  (and an exact ref), so a hit whose title lacks the query was read as a wrong match. The description says so, at the
  same length.
- `attachment_read` said "quarantined by the antivirus and never served" for a file it simply did not find: where
  downloads come straight from S3, a wrong fileName (the title or the id instead of the storage key) answers 403
  AccessDenied. That answer, and a 404, now say there is no file under this fileName and where the storage key comes
  from; a 403 that says "quarantined" keeps its message, and any other 403 names both causes.
- Access texts tell the truth about sharing a graph or a layer: the owner of every changed actor gets an "Access
  changed" e-mail and an in-app notice whatever `isNotify` says, and only a Graphs or Layers actor cascades. The access
  skill gains a procedure to share a graph or a layer (count other owners' objects and ask first). Meeting invites
  send `isNotify`; task assignments leave it out unless the user asks.
- A graph is nodes and the edges between them on a layer; creating and placing the edges the user states or the
  content makes plain is the default (not when the user says otherwise; an actor field's edge is placed, not created
  again; ask when unclear): static MCP `instructions` for `console`, `console-full`, `graph-create` (definition only
  in `graph-read`), the guide and graph skills, a `hint` from `graph_build` for nodes without edges, edge steps in
  `docs/graph-create.md`.
- CE-16544: layers are paged by keyset cursor. sim-api `26597d3a` gave `graph/layer/actors/list` and
  `graph/layer/edges/list` a `cursor` param and `nextCursor` + `hasMore` in the answer, because offset pages skipped
  or repeated rows while a layer was written (a 1563-edge Middleware layer read as 1211). Every whole-layer read
  (`layer_placements_all`, `layer_digest`, simulation snapshots, graph build, placing with room, charts) now passes
  `nextCursor` until `hasMore` is false and never stops on a short page; an answer without `hasMore`, or with it and
  no cursor, or the cursor it was read by, is an error rather than a silent end. `layer_placements_list` /
  `layer_edges_list` take `cursor`; the read profile's `layer_actors_list` takes `cursor` and answers `hasMore` /
  `nextCursor`; `layer_get` reports sim-api's `hasMore` instead of guessing it from a full page, and like
  `layer_actors_list` refuses a page without it. The read contract (`contracts/public-openrpc.json`) and the two
  parity methods are re-pinned to sim-api `26597d3a`; the skills teach the cursor.
  - **Deprecated:** `offset` of `layer_placements_list`, `layer_edges_list` and `layer_actors_list` (it shifts while
    the layer is written; sim-api refuses it beside a cursor). It stays for four weekly cycles.
  - **Requires sim-api `26597d3a`** (on `develop` now) in the same release train or earlier: against an older backend
    the layer reads answer no `hasMore` and are refused.
- CE-16514: secret questions and the git tool of long tasks. `long_task_kinds` reads a clarify item of type `secret`
  (an access token) as typed, required unless it says otherwise and never with a default; the tool descriptions and
  the long-task skill tell the agent never to ask for one, name it or put it into `params` — the person types it into
  a password field of the draft card before Confirm (sim-api takes it as `secrets` and seals it for the task's life),
  and a token pasted into the chat is not repeated. A draft carries `secretsGiven` (ids only) and a task's
  `result.links` (`kind: pull_request`, `url`, `title`) the pull requests its run opened through the long Hermes
  gateway's own `git_pull_request` (`ai/long_task/git/pull_request`, a public sim-api method only a task's own run
  may call: not a tool of this plugin). The contract projection is re-pinned to sim-api `e66a7f58`
  (`develop`, CE-16514 squash).
- CE-16514: long tasks take the answers to a kind's typed questions. `long_task_prepare` takes `params` - the answers
  to the kind's `clarify` items that have a `type` (kind.yaml schema v2), by question id: a string for text, textarea,
  url and select (an option id), option ids for multiselect, a bool for boolean, at most 8 KiB; sim-api checks them
  against the kind's manifest: a required typed question (its `required` absent or true) without a default must be
  answered, a boolean is never null, and `notAvailable` (retry) comes while no pod of the kind has served its manifest.
  The draft and the task (`long_task_get` / `long_task_list`) carry `params` back; a draft without the answers sent
  (a sim-api that does not take `params` yet drops them) is refused, telling the person not to confirm its card. The
  8 KiB bound is measured on params as sent. `long_task_kinds` gives each question's `type`, `options {id, label}`,
  `default` (an empty one too: sim-api counts it) and `required` (a typed question without one reads as required), the
  kind's `intro` and the inputs' `accepts` / `prefer`, with `lang` the questions and option labels in the person's
  language. A question is typed only where sim-api takes it for a field (it decodes as one, its id is not `sources` or
  `target`, the first of its id). A question whose `default` was a bool or a list was dropped whole before (the
  default was read as a string only); every part of the manifest is now read key by key. The long-task skill teaches filling `params` and helping with a draft the
  person launched from the UI's AI menu (`ai/long_task/launch`, internal). The contract projection is re-pinned to
  sim-api `ede136e0` (CE-16514 branch).
- sim-api `access_rule/actor/share` (!687) now refuses the workspace's Actor Bag graph and its layers (`systemObjType`
  `actorBagGraph` / `actorBagLayer`) with `notAllowed` "You can not share that system actor", as legacy pong does:
  such a layer holds every actor of its template, so its share cascaded onto all of them. The `access_rules_save`
  description and the access skill say so and point to `templateActors` or per-actor shares instead.
- Edges stored on a layer but not drawn: `graph_build`, and `ontology_apply` for edges between actors already on the layer,
  count an edge as drawn only between its two node placements and remove its placements without anchors, also when it
  is already drawn.
- A read window sent in Unix seconds is converted to ms. sim-api reads `from`/`to` in ms and answered a window in
  seconds silently as January 1970: "the balance of the dev department on 31.03.2026" came back 0 instead of 750 000.
  `account_by_id_get`, `accounts_list`, the transaction, transfer, counter-period, history and reaction reads and
  `chart_data_get` now send a `from`/`to` of `0 < v <= 2147483647` ×1000 (0 and ms as sent); `history_list` uses the
  same rule instead of its own (it no longer adds `note`). A posting's `originalDate` is left to sim-api, which already
  reads one up to 2147483647 as seconds. The knowledge skill names `account_by_id_get {accountId, to}` (it said `id`),
  and both it and the finance skill give the balance-on-a-date recipe.
- AI Console works with account and field triggers end to end, in a new `triggers` group (`console-full`) and the
  `simulator-ai-triggers` skill. `trigger_create` validates a trigger as ui-kit's trigger dialog does (both thresholds,
  a period with its length, `=` / `!=` for a data trigger, an end date ahead) and, in one atomic batch, creates it on
  the AccountTriggers template, binds it to an account pair, one actor's account or an actor's field (the target's
  other triggers kept) and gives an API user `view` on it, as a trigger calls only the API users that see it; the
  binding is read back and triggers someone else unbound meanwhile come back as `lost`. `trigger_update` replaces the
  configuration (an `endDate`, in ms or seconds, ends the trigger), `trigger_bind` / `trigger_unbind` change one
  trigger of a target. `trigger_calls_list` / `trigger_calls_count` read what triggers called (sim-api
  `trigger/calls/filter` and its new `…/filter/count`, which takes `cap`; a `from`/`to` in Unix seconds is sent in ms,
  as on the ledger reads), `trigger_call_resend` sends a recorded call again. The six binding tools are in `triggers`
  too (they stay in `finance_setup` while a router without the group routes there). Needs sim-api with the trigger
  call methods public (pong/sim-api!684); the three methods are pinned at sim-api develop `164bc465`.
- CE-16524 correction: `graph_export_create` and the graph skill said a whole-workspace export (`allWorkspace`) fails
  with `exportTooLarge` past 20 000 objects. It does not - the worker gives it no budget, it is meant to take
  everything. The 20 000 budget is for the unbounded walks only: `ops.followExternalLinks` and an export of an actor
  that is neither a graph nor a layer.
- CE-16501: AI Console can file an account in a tag (a folder of accounts). `account_create` takes `tags` (up to 10
  titles): the same atomic batch that opens the account files its pair under each tag with `account/tags/create`
  (an existing tag of that canonical name is reused, else created; a title repeated by that name is sent once), so
  nothing is opened unless every tag is filed, and the answer lists them as `tags [{id, title}]`. `account_tag_add`
  joins the `finance` group, so a run routed only to everyday finance ("open an account in folder X", "put it in
  folder X") has it; a refused tag is named in the error. The `account_create`, `account_tag_add`, `account_tags_list`
  descriptions and the finance skill say a tag is a folder of accounts.

## [0.4.1] - 2026-12-16

- Go 1.27.5 (`go.mod`) for GO-2026-7038 (`encoding/json`), GO-2026-7049 / GO-2026-7051 (`net/http`) and GO-2026-7052
  (`net/http/internal/http2`), which made `make security` (govulncheck) fail on 1.27.4; a source build needs Go 1.27.5
  or a toolchain download.

## [0.4.0] - 2026-12-10

- CE-16520: sim-api `actor/create` and `actor/update` (develop `a15f541d`, also inside a `batch`) now keep the
  `hierarchy` edge of an actor field, as legacy pong does: a data value `[{"type": "actor", "value": "<id>"}]` (a
  parent / children field, any select over actors) links the actor to each actor it names once the write commits, the
  actor as the parent unless the field's `extra.reverseEdge` reverses it, flagged `formField: true`; an edge drawn
  earlier in that direction becomes the field's, one already running the other way stays (a plain field then draws
  none, a reverseEdge field a second edge). Taking the actor out of the field removes the `hierarchy` edge between the
  two in either direction; `edge/delete` / `edge/by-node/delete` refuse a field's edge ("edges of this type cannot be
  deleted"). A value naming a deleted, unknown or other workspace's actor gets no edge and no error. The
  `simulator-ai-actors`, `-forms`, `-graph`, `-tasks` and `-ontology` skills say so (an `ontology_apply` `parent` /
  `edges[]` item for such a pair only in the field's direction, which also places it): nest through the field and do
  not draw that pair's edge; unlink or re-point by changing the field, never `edge_delete` / `edge_endpoints_update`;
  get the edge id to place it from `edge_create` in the field's direction (it returns the field's edge unless one ran
  the other way) or, with `console-full`, `edge_exist {bidirected: true}`; `layer_prune_long_edges` reports field
  edges as failures and they stay. The `actor_create`, `edge_delete` and `edges_by_nodes_delete` descriptions say it
  in a few words within the unchanged console catalog and graph group budgets (their other text is compacted to make
  room). Tool input schemas and pinned contracts are unchanged.
- CE-16382: the chat skill states the direct-chat refusals of sim-api: creating a chat needs `actors:management`
  (an API key: scope `actors.management`); a third person, a group or taking the peer out of a 1:1 chat, also on
  access-request confirm and invite accept, and an `actor_update` that moves `data.chatType` away from `p2p` or puts
  more than two people in a `p2p` chat, fail with `notAllowed` (the `chatType` rule holds for a key too). Skill text only.
- CE-16369: `attachment_update` and the attachments skill say how sim-api's `attachment/update` now treats a new
  name: it is trimmed, keeps the file's extension without doubling it, and a blank name is refused
  (`invalidParams`) with the old name kept. `contracts/parity-openrpc.json` re-pins the `title` param text of
  `attachment/update` at sim-api develop `1b7bddf3` (record `attachmentRename` in `parity-source.json`).
- Smart Forms integration widgets: an Amazon Connect softphone and an Onfido identity verification. The CDU reference
  is regenerated with the `IntegrationWidget` block: for `amazonConnect` `config` `{provider, ccpUrl, phone,
  immediateCall?}`, for `onfido` `{provider, sdkVersion?, initOptions: {token, …}}`, `labels`, the `invoke` commands,
  the `ready`/`changed`/`failed` events and the states; the examples `E39-amazon-connect` and `E40-onfido` join the
  embedded examples. `smart_form_page_render` names the widget providers whose lists the render hands the page
  (`integrations.widgets`: `amazonConnect` for any page with an `IntegrationWidget`, once the workspace allows an
  instance) beside the analytics providers, never the allowed instances; Onfido needs no workspace list, so it is
  never named there. `full: true` never hands over an Onfido SDK token: the view-model value the block binds as
  `initOptions.token` is left out, a token in the page reads `[redacted]`, and a binding the plugin cannot follow
  withholds the view model. The CDU reference comes from sim-api `f150f17b` and simulator-ui-kit `69a884d0`, the heads
  of the CE-16384 merge requests (sim-api !671, ui-kit !600): one Onfido verification per tab, a second node
  `ignored`. The `simulator-ai-smart-forms` skill and its CDU v2 starter explain the block: the workspace must allow
  an Amazon Connect instance; Onfido's SDK token is always a binding to the view model the page's backend fills, never
  a value in the page, and `complete` is not a verdict; either widget starts only on a published runtime page.
- CE-16382: `access_rule/actor/share` keeps a direct (p2p) chat to two people with `view`. The `access_rules_save`
  description and the access skill say that a rule for a third person, or removing or narrowing the peer's `view`,
  fails with `notAllowed` for a person's call (the owner always keeps `view`); an API key is not held to it.
- `form_account_create` opens a pair on a template's existing actors in batches of 25, four in flight (as reads
  do since `eachItems`), and one call covers up to 2000 actors (was 500, one 100-actor batch after another): an AI
  Console turn on a ~30k-actor template spent 1090 s of 1181 s in 61 such calls (prod 2026-12-09). `failed` lists
  the first 20 actors that did not get it and the new `failedCount` counts them all; a batch that fails as a whole,
  or a cancelled call, names the offset to repeat from.
- CE-16488: layer analysis for agents. `layer_histogram_get` spreads a whole layer's actors over templates,
  statuses, dates and form fields, with crossfilter `matched` counts under a filter; `layer_filter_match` lists the
  placements (`laId`) that pass conditions on form fields; `layer_timeline_get` lists the actors and edges that left
  the layer, as intervals. Public sim-api `graph/layer/histogram/get`, `graph/layer/filter/match` and
  `graph/layer/timeline/get`, pinned in `contracts/layer-filter-openrpc.json` (`cmd/gen-graph-contract -profile
  layer-filter`, sim-api develop `af69c2c7`). Read-only, in `graph-read` and `console-full` (`graph_extra`); at
  most 50 categories per facet, 500 laIds per answer and 500 timeline rows of each kind, with the panel-only
  `color`, `colors` and `xs`/`ys` left out. The graph skill says when to use which. `graph_elements_get` now returns
  each placement's `createdAt` (`contracts/graph-elements-openrpc.json` refreshed from sim-api develop).
- CE-16489: layout contract re-pinned at sim-api develop `ac7025f7`: `density` now says compact 3×2 and comfortable
  4×3 cells (the backend's param text was stale), so the tool schema takes it from the contract again.
- CE-16489: group layout of a layer. `layer_layout` (`console-full`, graph_extra) sorts a layer into one block per
  template, status or field value with nothing overlapping, over the new public `graph/layer/layout/plan` and
  `…/apply`: a dry run by default answers the plan's `planHash`, totals and groups (never coordinates: the plan is
  read without `moves`); `apply: true` with that `planHash` (required) writes exactly that plan, and a layer changed since writes nothing and answers
  the fresh plan to review. `layer_layout_revert` (`…/revert`) undoes a layout within 24 hours and its own `layoutId`
  redoes it. Contract pinned in `contracts/layout-openrpc.json` from sim-api develop `da34454e`
  (`cmd/gen-graph-contract -profile layout`). The graph skill says when to use it instead of `layer_compact`.
- CE-16410: meeting cards on a graph layer. Contracts re-pinned at sim-api develop `ab655082`: placements carry
  `layerSettings.meeting` (`focusUserId`, `focusSource`, `room`; `null` clears) and `expandType: "meeting"`,
  and a placement the caller cannot view keeps a meeting card's frame beside `accessDenied`. Placement reads pass
  them through; the graph skill explains them. No tool writes them.
- CE-16378: exact actor-pair transfer history and optional capped counts, preserving the cap
  across long-period windows. Public schemas, tool descriptions and finance guidance updated.
- Smart Forms integrations: Google Analytics 4 (`googleAnalytics`) next to PostHog. The pinned `application/create`
  and `application/env/list` results in `contracts/smartforms-openrpc.json` carry `envs[].integrations.googleAnalytics`
  (`{enabled, measurementId, debugMode?, serverContainerUrl?}`) from the backend's public contract on develop; nothing
  else in the projection changes, and `smartforms-source.json` records that revision and the hash of its baseline. The
  CDU reference is regenerated (sources in the integration widgets entry): `Integration.provider` takes
  `googleAnalytics`, consent is one answer for every provider on the page, `ignored` is a second configuration of the
  same provider only, `IntegrationSettings.saved` carries `disabledProviders` and `hosts.googleAnalytics`, and the
  example `E38-analytics-ga4` (both providers on one page) joins the embedded examples. The `simulator-ai-smart-forms`
  skill says one block per provider, GA4's Measurement ID and server-side Tag Manager container are the environment's
  (never the block's props), GA4's event and property name limits, and that an admin can turn one provider off.
  `smart_form_page_render` already names whichever providers a render hands the runtime: its test and the Smart Forms
  tools' test now feed a Measurement ID and a server container too, and neither reaches any tool output.

## [0.3.0] - 2026-12-03

- Reads run per item (`layer_digest`'s cards, the ontology lookups, `actor/get` by id lists) go out in batches of 25,
  four at a time, instead of batches of 100 one after another. sim-api runs a batch's reads four at a time and stops a
  batch at 25 s: a 0.3–0.5 s card made a 100-card batch take 10 s, 25 s with one slow card, and on prod (2026-12-02)
  `layer_digest` spent 81 s of a 98 s AI Console turn on four such batches, two of them cut off at 25 s. A digest now
  also says how many cards it could not read (anything but a refusal): such an actor is listed by id only, at level
  0, without its fields, balances or the payments it made, where before that happened without a word.
- `attachment_read` answers 40 KiB of text per part instead of 100 KiB, so a part stays under Hermes' 50,000-character
  threshold for an MCP result: past it Hermes swapped the answer for a 1,500-character preview and a saved file, which
  an AI Console agent cannot read on (a 57 KB document reached the agent as its first 1,500 characters). The
  `simulator-ai-attachments` skill says to never answer from part of a document as if it were all of it: say how much
  was read and, where a long-task kind fits, offer a long task.
- Smart Forms integrations (product analytics today). The `simulator-ai-smart-forms` skill teaches the invisible
  `Integration` block without tying it to one provider: the providers and their `config` come from
  `smart_form_components`, consent and its «Privacy settings» entry (`privacyButton`, `openPrivacySettings`),
  `pageview` and `respectDnt` on the block, and the `integration.capture` action (only with the block: a stand
  whose `smart_form_components` has no `Integration` gets neither). It says what the agent cannot do: a person sets
  each provider's credentials per environment in the Smart Form editor, no tool here sets them or the workspace's
  rules, a key never goes into a page, and a workspace admin can switch integrations off. The CDU reference is
  regenerated from sim-api and simulator-ui-kit develop: `protocol/integration.capture`, the `Integration` and
  `IntegrationSettings` types, and the example `E37-analytics-integration`, which now joins the embedded examples
  (with the catalog's other changes since the last refresh). `smart_form_page_render`'s summary adds `integrations`
  (the names of whichever providers the render hands the runtime), absent when the environment has none enabled with
  its credentials or the workspace's rules withhold them; `full: true` names them the same way, so none of
  `integrations`' keys, hosts, viewer pseudonym or email reaches the model either way. The pinned `application/create` and `application/env/list`
  results in `contracts/smartforms-openrpc.json` gain `envs[].integrations` (keyed by provider, `posthog` today) from
  the public contract; nothing else in the projection changes, and the Smart Forms tools still return only the
  environment fields they name (their test feeds them two providers' keys). `TestSmartFormsSourcePin` checks the
  projection against `smartforms-source.json`, which also records the sim-api develop revision and the hash of the
  public contract baseline the property comes from; the integrations test takes its methods from that record.
- `ontology_apply` (CE-16314): a transaction or transfer of the patch takes `originalDate`, its business date in Unix
  milliseconds (2147483648…2147483647000; seconds are refused), sent to sim-api as `originalDate` on its leg in
  `transaction/atom/create` and on every leg in `transfer/create` — the field `atom_transaction_create` and
  `transfer_create` already take. Without it a posting is dated when it is posted, as before: an eval (CE-16314)
  posted twelve June statement lines dated 02.12. The dry run's and the apply's `postings[].originalDate` show it; the
  tool description and the ontology skill say the date of the document's line goes here (noon UTC of that day).
  A hold's close without its own date takes the hold's — the date a posted hold keeps (the apply's `detail` says so
  where the dry run, which reads no ledger, showed the patch's, or that an earlier posted hold's date was not read back), else
  the one the patch gives it (sim-api copies none to the closing legs). A posting found already posted answers the date the ledger keeps (read
  back from `transaction/by-ref/get` and `transfer/by-ref/get` `with: ["legs"]`, each posting by its own legs); a
  repeat asking another `originalDate` says so in `detail`, never echoes the patch's.
- `long_task_prepare` (CE-16314): sim-api now answers at once and estimates in the background — a draft of a kind with
  an estimate profile comes `estimating: true` with a preliminary estimate (the sources' size, `rough`) until
  `estimateUntil` (Unix ms), and the profile's estimate appears on the card by itself. `LongTaskDraft` gains both
  fields; the tool description and the long-tasks skill tell the agent to give the rough figures as preliminary, say
  the card will show the exact estimate, and not wait or prepare again. The description and the skill also say the draft is short-lived
  (`expiresAt`, Unix ms, about half an hour by default, shown on the card): the agent never names its lifetime in its own
  words (a live run told the person «до кінця доби» beside a card valid for half an hour).
- `actor_picture_set_from_url {actorId, url}` (`console-full`, group `files`, CE-16314): an agent that found a logo or an
  avatar on the web (the long-task agent has only `web_extract` text, no bytes) sets an actor's picture from the
  image's address. sim-api's new public `actor/picture/set_from_url` downloads it behind an SSRF guard (public http(s)
  only, ≤ 3 redirects, 10 s, 5 MiB), takes only a png/jpeg/gif/webp by content (no SVG), stores it as an upload of
  the workspace and sets `picture` as `actor/update` does. Pinned in `contracts/parity-openrpc.json` (record
  `pictureFromURL`, sim-api develop `f232b934`);
  the attachments skill teaches it.
- AI Console long tasks (sim-api CE-16314): a new `console-full` tool group `long_tasks` delegates work for hours
  — of the kinds the stand runs — to a separate long-running agent. The plugin names no kind: `long_task_kinds`
  proxies public `ai/long_task/kinds` and tells the agent each kind's id, title, `targets`, `defaultTarget` and
  `templates` `{ref, title}`, and from its `manifest` (the kind's long Hermes profile's own `kind.yaml`, opaque to
  sim-api) the description, `inputs` and `clarify` — the title and description in `lang` where the manifest's `i18n`
  has them; a kind without a manifest has only the generic fields. A new kind is a profile and a sim-api config entry,
  no plugin release; sim-api validates the kind (the static catalog and the `migration` enum are gone).
  `long_task_prepare` (public `ai/long_task/prepare`, only an AI Console turn's run token: `accessDenied` otherwise)
  takes `target` — what the task writes into, one of the kind's targets: `{mode: template, template?}` (a new layer
  from one of its templates), `{mode: scratch}` (a new empty layer, the agent builds the structure), `{mode: layer,
  layerId}` or `{mode: none}`; absent: the kind's `defaultTarget` — and makes a draft whose `target {mode, template?,
  layer?}` replaces its `layer`, with an estimate (seconds, usd, rough;
  `entities [{kind, label?, total, matched}]`: what the sources hold by kind — the kind's estimate profile's own kinds,
  in its order — in all and fitting the target; `notes`: the profile's short remark; no fixed holes / actors / accounts /
  transactions fields, which sim-api dropped when everything of a kind moved to the long Hermes profiles) and puts a card with Confirm into the reply: the person starts the task with that click (internal
  `ai/long_task/confirm`; it and `decline` are never tools), and the tool description forbids saying it runs before then.
  `long_task_get`, `long_task_list`, `long_task_message` (steer or inbox), `long_task_add_source` (duplicates come
  back skipped) and `long_task_cancel` (destructive) follow the task. The group also carries `layer_get` and
  `attachment_upload`, so with `core` it covers the new `simulator-ai-long-tasks` skill (read `long_task_kinds`, offer
  the kind whose description fits, clarify what its `clarify` names and the target among its `targets` — which
  template, from scratch, or an existing layer checked with `layer_get` — and without an answer leave the
  `defaultTarget`; then the hand-over to Confirm, status, sources, messages, cancel). The input schemas come from
  `contracts/long-tasks-openrpc.json`, projected by `cmd/gen-graph-contract -profile long-tasks` from the public OpenRPC
  of sim-api develop `f232b934` (the same projection as that revision's committed public baseline).
  `contracts.LongTaskSchemas` refuses a changed method set, scope, param, source kind or target shape (modes
  template/scratch/layer/none, `layerId` ≤ 64, `template` ≤ 128), and adds the bounds sim-api
  keeps only in validation rules (1..50 sources, ≤ 20 attachment ids) after checking those rules are still there; the
  client refuses before any call a target whose fields do not match its mode and an answer whose target is not the one
  sent; the
  list's `status` is a list of `["active"]`, `["all"]` or distinct statuses. A test compares the client's Go input and
  result types with the field names and JSON types of every level of the params and results. Title ≤ 200 characters, message
  ≤ 16384 bytes after trimming (as sim-api counts it), text source ≤ 200000 bytes, `taskId` a canonical decimal id, URLs without user info; a task holds at most 50 sources in all.
  `notConfigured` (a stand without long tasks set up; sim-api answers it for every `ai/long_task/*`) is a kept error
  reason, which the skill and the prepare description name.
  The skill takes the person's files by their attachment ids, looks for a task on the layer including completed ones,
  prepares once per turn (one card per reply) and asks before adding paid work to an existing task. sim-api's router
  and the Hermes relay need the group name too.
- `attachment_read` reads a PDF inside a signature envelope (bytes before `%PDF-` and after `%%EOF`) and a PDF
  whose writer puts a space after the header or `startxref` (CE-16314: two bank statements of the eval corpus read as
  no text at all).
- `attachment_read` reads a whole document (CE-16314 long-task evals): `offset` reads the text on in parts
  of 100 KiB (`hasMore`, `nextOffset`, `textLength`; a part ends at a line end), where it used to stop at the first
  100 KiB. A PDF's text is laid out from its glyph positions — a table row per line, cells at their columns, two
  spaces or more apart, Identity-H (Type0) fonts measured by their `W` widths — instead of the text layer's draw
  order, which ran columns together or put a statement on one line. The text goes as its own text block with its
  line breaks; the structured answer no longer carries `text` (inside the JSON it was one escaped line that Hermes'
  line reads cut). `truncated` now means only that the text stops short of the file (over 32 MiB, 200 PDF pages,
  262,144 characters on one PDF page, 16 MiB of extracted text or an Office decoding budget). Text running another
  way (a rotated page, a stamp) is laid out along its own baseline, after the main text. Text files keep their line breaks (CRLF/CR become LF).

- `groups_list` and `group_actor_stats_get` read user groups through public `group/list` and the new
  `group/actor/stats/get` (sim-api CE-16322, group details). `groups_list` pages the workspace's groups (`query`
  by name); `saIds` (up to 200) keeps those groups, and naming at most 20 also finds a group created since sign-in
  (matched by name). When that page holds at most 20 groups, their `userCount`/`apiCount` are re-read from SuperAdmin
  where it answers; otherwise they are as of sign-in. A group's `id` is the `userId` of access rules, its `saId` what
  `group_actor_stats_get {actorId, groupId}` takes: how many members signed (`sign`), signed digitally (`ds`) and
  did (`done`) the actor, out of `total` (numbers only), with `capped` when a very large group was read only in part.
  It needs view on the actor and `viewUsers`, and the group must be on the actor's (or its template's default) access
  rules; `notFound` most often means the group's `id` was passed instead of its `saId`.
  Both are reads in the `console-full` catalog (`people` group); the access skill teaches them. `contracts/parity-openrpc.json`
  adds the two methods only, from sim-api develop (pong/sim-api!620), recorded under `groupDetails` in
  `parity-source.json`; `TestParitySourcePin` now refuses any record not pinned to a sim-api develop commit. The
  people console smoke calls both tools.

- `ai_console_command` drives a person's AI Console on one page through public `ai/console/command` (sim-api
  CE-16273): `parentActorId` is a layer (the Graph Editor's console) or a Smart Form (its main menu's console),
  `userId` the person (by default the caller), `command` `open` or `close`. Another person's console is driven only
  with an API key (an external agent, a Corezoid process) or by the workspace owner; a regular member's agent opens
  only the member's own (`accessDenied` otherwise). An API key has no console and must name `userId` (refused before
  the call, as sim-api's `invalidParams` would). Any `userId` that is not an active member who can open the page gets
  one uniform `accessDenied`. `open` answers the person's own dialog under the page as `dialogId`, the same id on
  repeated calls while it is open; messages and forms go into the console with `reaction_create {rootActorId:
  dialogId}` (the caller is given view on the dialog, without notifications). A layer answers `openTabs`, and with
  none the open is `pending` until the person opens it. An idempotent, non-destructive write in `console-full`
  (`people` group), not in the plain `console` catalog: an AI Console run opening its own console is not the use, an
  external agent or backend opening a person's is. The chat skill teaches open → `dialogId` → `reaction_create`,
  repeats, pending, close and who may drive whose console. Pinned as its own projection
  (`contracts/console-command-openrpc.json`, sim-api develop `e333d9c5`) by
  `cmd/gen-graph-contract -profile console-command`.

- `reactions_list` with `view: "tree"` is bounded on big actors, as the legacy API was (sim-api
  develop c002b5b3): on an actor with more than 100 reactions, a tree read without
  `childrenLimit` answers `view: "thread"`. Each top-level reaction comes with its 3 newest direct replies, and
  every row carries `childrenCount`. Up to 100 reactions keep the full tree. The tool description and the
  reactions skill say how to read the rest (`view: "tree"`, `parentId`, cursor paging).
  `contracts/parity-openrpc.json` re-projects `reaction/list` only: two param descriptions change, and
  `parity-source.json` records it under `treeBound`.

- `lastReaction` leaves views out (sim-api CE-16332): `with: ["lastReaction"]` on `actor_get`, `actors_filter` and
  the other actor reads is the newest reaction other than a view, so opening an actor no longer replaces its last
  comment, sign or rating. The actors skill says so and points to `reactionsStats` for views. Only field
  descriptions changed in the public contract; params and result schemas did not, so the pinned projections keep
  their pins.

- `graph_list` with `sysLinkTypes` pages by `hasMore` (sim-api CE-16312): public `graph/list` now answers `hasMore`
  for the synthetic system relations — `true` when a relation read a full page of rows, so the next `offset` may
  hold more. Their pages are cut before the view check, so a page can come back short or even empty while more
  follow; the length of a page no longer tells the end. The tool description and the graph skill say so, and that
  `workspace`, `creator` and `owner` are not paged (they repeat on every page); `graph_get` now names `actorsOwner`
  among its synthetic relations too. Tool input
  schemas are unchanged and the pinned parity projection carries no results, so `contracts/parity-openrpc.json`
  keeps its pin.

## [0.2.0] - 2026-11-27

- `chart_data_get` says what an answer without series means: sim-api's public `dashboard/get` now reads a chart
  nobody configured (a `Dashboards` actor without a saved source) as an empty chart instead of refusing it with
  `invalidParams`. The tool description and the charts skill state that an answer without series
  is a chart with none to show — never configured, without accounts, with its series hidden or gone, or `actorIds`
  that matched none — and not a period without movement; the skill no longer lists a missing source among the
  `invalidParams` causes. Params and result schema are unchanged, so the pinned `dashboard/get` contract stays as is.
  `chart_update` on such a chart now says to set it up in the web app (`build_link`) instead of pointing to
  `chart_create`, which would make a second chart.

- The person's memory is a graph (sim-api `service_ai_memory`): `memory_save` sends relations by actor id or by title
  and `forgetAll`; sim-api draws each relation as an edge from the person's actor (`hierarchy` unless another type
  fits) marked `aiSource: memory`, resolves a `[[Title]]` to the one actor of that title (else a text fact), keeps the
  relation lines in step with the graph and deletes only memory edges. The plugin no longer draws or deletes memory
  edges itself. `ontology_apply` refuses a person's actor as a hierarchy parent; `layer_digest` levels ignore memory
  edges. `aiSource` (`console` for an AI Console run's edges) is named in the ontology skill. `actor/memory/save`,
  `edge/create` and `graph/layer/elements/list` re-pinned.

- `memory_save` no longer writes the person's description itself: it sends the facts, relations and `forget` to
  sim-api's new public `actor/memory/save`, which merges them into the `[h3]AI memory[/h3]` block as it is at the
  write, under the same locks as the automatic memory after a dialog. The known risk — a fact sim-api remembered
  between the save's read and its `actor/update` was lost — is closed; the rest of the description stays byte for
  byte. The block's text rules move to `internal/aimemory` (shared with the test fake, the same vectors as sim-api's
  `e_ai_memory`). One save takes at most 50 facts of up to 1000 characters; the relations' edges are drawn and deleted
  after the write (a refused save touches none); a legacy `data.aiMemory` moves in its own save and its key keeps only
  the relations no actor answers to. `actor/memory/save` is pinned
  in `contracts/parity-openrpc.json`.

- sim-api review follow-ups of the knowledge base (sim-api develop, see its `docs/api/audience.md`): `ontology/get` no
  longer lists a template with part of its accounts — a page ends before such a template, and one with over 2000
  accounts alone on its page says `accountsHasMore` (the knowledge skill points to `form_accounts_list` for the rest);
  `attachment/search` leaves AI Console dialog files out unless `includeAiDialogs` (no tool here calls it yet). The
  knowledge-base record of `contracts/parity-source.json` is re-pinned to that sim-api revision; the projected params
  and summaries of its methods are unchanged (the projection carries no results).

- `layer_digest` answers money a person can repeat (eval r11251105 layer-01, layer-07): `balances` lists what each
  actor holds now (credit − debit, as `entity_context_get`), `balanceSums` add them per template and account as
  `sumOfBalances` — the old `totals` added every actor's balance into one figure (2 000 000 over company, departments
  and counterparties), which read as the departments' money. `transfers` cover every money account (the cards are read
  over every edge type, no longer 19 types; `ontology/get` is not read), per payer → receiver × account with `count`.
  Notes are written for the person, without edge-type details.

- Skill descriptions cut to at most 200 characters each (4 496 characters across the 24 skills; the first 22 were
  11 586): what the skill does, its first ~57 characters naming the task (the Hermes index shows that much), named
  as Simulator's, plus a few EN/UK/RU trigger phrases and the words that tell look-alike skills apart (chat / meetings / tasks, agents / tasks, the Smart Form skills). Hosts load every description into every
  session that has the plugin, Simulator task or not, and once Claude Code's skill listing overflows it shows skills
  by name only. Skill bodies are unchanged. A `cmd/client-smoke` test fails `make test` when a description is over 200
  characters or a skill's `name` differs from its directory; it parses the frontmatter as YAML, so a folded or
  multi-line description is measured whole.
- `ontology_apply` `source: reaction:<id>` writes an actor chip of the comment (`[actor=<id>]comment: <its text
  without markup, up to 80 characters>[/actor]`) instead of `[quote=…]`: `[quote]` is not in the actor-description
  tag set (bbcode-tags.json; ui-kit's description editor shows it as literal text), the actor chip is, and backlinks
  find it.

- Personal memory moves into the description of the person's twin, so they see it in the UI (owner's decision):
  `memory_save` / `memory_get` read and write the block of the line `[h3]AI memory[/h3]` and the memory lines right
  after it: the first other line (a blank line, a paragraph, a next `[h3]`) ends it, and what follows is the person's
  text, never read as memory even when it looks like it (a `- [x] done` checklist); the rest of the description (the
  agent profile `# Agent`, the person's text) is kept byte for byte. Lines are `- [category] fact #tag` (category in English, the fact in the person's language, English
  when unclear or mixed) and `- relation_type [actor=<id>]Title[/actor]` (the model's `[[Title]]` / `[[actor:<id>]]`
  become the chip; the edge from the twin stays). At most 8 KiB with the heading; a fact is
  text (brackets as parentheses), its category as sim-api writes it. A save
  reads the twin again right before writing and merges into the section as it is then, so a section sim-api writes
  after a dialog is not lost. A legacy `data.aiMemory` is shown by `memory_get` (`legacy`) and moved into the section,
  and the key cleared, by the next `memory_save`. The ontology skill and the guide say the fact's language.
- `graph_build {newLayer}` no longer makes a second layer of the same title when a build is repeated in a new turn
  with a new `operationId` (eval build-01): before creating the layer it searches the layers the caller sees
  (`actor/search/list` on the Layers template) for the title, spaces and case aside; one found answers `done: false`,
  `existingLayerId` and a warning to build on it (`layerId` with `existing`/`use`) and nothing is written.
  `allowDuplicateTitle: true` makes the second layer on purpose. The same operation still finds its own layer by ref.
  The graph skill says a repeat builds on the existing layer.

- `actorLocked` passes through: sim-api answers it while another write holds the actor, and after sim-api !598
  (CE-16160) any call that writes an actor can — `actor/update`, status and read-only changes, Smart Form edits, the
  Corezoid bind, `transfer/form-fields/create` and `reaction/create` / `reaction/delete` of freeze, sign, done and
  reject among them. The refused write changes nothing in Simulator. The client used to report it as
  `remote_error`; it now keeps the reason, and the main skill says to retry a few times, reusing anything a
  multi-step tool already created, and then to tell the user the actor is busy.
- `timeout` passes through as well: `graph_build` reads a server timeout as an unknown outcome ("repeat the
  call"), but the client turned it into `remote_error`, so it was reported as a refusal to fix.

- Eval fixes (transfers-14, transfers-07, multihop-14):
  - `transfer_get`, `transfers_filter` and `transfer_by_ref_get` are in the `knowledge` group too.
    `entity_context_get` answers `payments`: the transfers of the last 366 days the actor is a party to or whose
    comment holds a number token of its title (`№22`), from one batch of `transfer/filter`; payments between actors
    nobody may see are only counted (`paymentsHidden`). `payments` is a section of `fields`, never sent to sim-api.
  - `transfers_filter` / `transfers_filter_count {dateBy: "originalDate"}` filter by the legs' business date on the
    server: sim-api `transfer/filter` and `transfer/filter/count` take `dateBy` (feature/ai-knowledge-base 7a91aefa:
    042766e1, 0ed345c8, review de912af4). The two methods are re-pinned, deliberately and only they
    (`parity-source.json` `ledgerDates`); the plugin's own walk over `transaction/filter` is removed. `dateBy:
    "originalDate"` with `formFields` or `kind: formFields` is refused by sim-api (-32602): a form-field transfer has
    no business date. Long periods keep the 366-day windows, each with `dateBy`.
  - `graph_traverse` answers `countsByForm` (reached actors per template, start and denied ones left out); the
    knowledge skill reads "how many" from it.

- Eval fixes (write-10, write-18, layer-07):
  - Money edges (`transfersAmount_*`, `transfersFormField_*`) are refused by every edge write, not only
    `ontology_apply`: `edge_create`, `edges_create` (before any read) and `graph_build` (in its validation) by the
    type name; `edge_endpoints_update` and `edge_update` with `linkedActorId`/`hole` read the edge's type by id from
    `ontology/get` (per-account types included) and refuse to re-point or relink one. Labels and looks stay editable.
  - Posting side: `ontology_apply` gives a transaction without `side` the side other actors post the pair on (one
    `transaction/filter` over the last 366 days, transfer legs left out, each actor counted once), else credit; the
    dry run's detail says "convention: credit (N actors, M on the other side)" and a side against it is a warning.
    `account_create` answers `postingSide`; the finance skill puts the convention before "spending on debit".
  - New `layer_digest` (groups `knowledge` and `graph`): a layer in one call — stats, actors per template and per
    hierarchy level, each actor's filled fields and fact balances (credit − debit; the pairs the layer shows, else
    every non-zero one), totals per account, transfers between its actors; one batch of `actor/context/get` per 100
    actors. Compact (80 actors, 4 fields, values cut) unless `full`. Skills route "summarise this layer" to it.

- Eval fixes (asof-07, multihop-08): `history_list` sends a template field named by its title («Сума») or bare id
  (`amount`) as the stored key `data.<id>` (`fieldKey` says so; sim-api's `history/list` matches a bare id itself since `a5d500b6`, a title or a column in another case never) and
  reads a window given in Unix seconds as seconds (`note`); its `from`/`to`/`field` descriptions say milliseconds and
  how to ask for the whole history. `graph_traverse`, `graph_path_find` and `graph_get` answer `edgeTypes [{id, name,
  role}]` for the types their edges hold (one `ontology/get {fields: ["edgeTypes"]}`; a per-account money type by its
  weight), and `ontology_get` says it is the list of edge types; the knowledge skill explains Gantt dependencies.

- Knowledge-base reads (AI Console brief `ai-knowledge-base-architecture-2026-11-24`, phases 1–2; eval baseline 14/19):
  - New tools on public sim-api methods: `ontology_get` (`ontology/get`), `entity_context_get` (`actor/context/get`),
    `graph_traverse`, `graph_path_find`, `actor_backlinks_get`, `history_list` (`history/list`, now public) and
    `graph_tree_get` (`graph/tree/get`). Console only for now. `contracts/parity-openrpc.json` adds these eight methods
    (with `ontology/count`), deliberately and only these, from sim-api `feature/ai-knowledge-base` `b4e60674`
    (`parity-source.json` records it under `knowledgeBase`; the other 156 keep the develop `87dd69ce` pin), 164 methods.
  - New tool group `knowledge` (the name sim-api's router uses): the seven reads plus `graph_get`, `actors_search` and
    `search_all`; `core` also takes `ontology_get` and `entity_context_get`. The plain `console` catalog stays as it
    was (no room under its 108 KiB budget).
  - "Who paid whom how much": `entity_context_get` sums the money edges (`transfersAmount_*`) per counterparty into
    `transfers` (direction, amount, account, currency, transferIds — the edges' Transfers actors resolved to transfer
    ids; `partial` when the group had more edges than `perType`; `full: true` keeps the edges), and `graph_get`
    lists its money edges as `transfers`. The finance skill starts there and reads details with `transfer_get`.
  - Long periods: `transfers_filter`, `transactions_filter`, `transactions_list`, `account_transactions_list` and the
    two `*_filter_count` tools split a period over sim-api's 366-day window into windows (at most 5, newest first):
    counts summed, pages joined up to `limit` with `next` to read on; `from`/`to` say so.
  - AI Console dialogs (Events with `metaInfo.aiDialogParentId`) and their comments are left out unless
    `includeAiDialogs: true`: by sim-api itself for an AI agent's token in `actors_search`, `search_all`,
    `entity_context_get`, `actor_backlinks_get`, `graph_traverse` and `graph_path_find` (the switch is passed through;
    these methods and `history/list`'s bare-id `field` re-pinned from sim-api `a5d500b6`), by the plugin in
    `layer_actors_search` (`aiDialogsHidden` counts them) and `reactions_list` under a dialog.
  - `ontology_apply` takes the ledger mode from `ontology/get`'s `ledgerWrite` instead of a legless `transfer/create`
    probe, and with a layer and transfers adds the transfers' account pairs to the layer's `data.accounts`
    (`layerAccounts`), so the Graph Editor draws them.
  - Skills: new `simulator-ai-knowledge` (mentions, an actor's card, links, history and a value on a date); the guide
    says to read `ontology_get` first and `entity_context_get` for one actor, and routes the knowledge tasks; the
    first words of the guide, finance, ontology and graph descriptions name their tasks (Hermes shows ~57 characters).

- Knowledge-base write (AI Console brief `ai-knowledge-base-architecture-2026-11-24`, W1–W4, W7):
  - `ontology_apply` writes an "ontology patch" by the model's own keys: actors (new by `form`/`formId`, or
    `existing`), `parent` (a hierarchy edge), edges (`hierarchy`, `gantt` = the Gantt dependency type
    `directedInteraction`, or any workspace type), accounts (name × currency), transactions (one account) and
    transfers (an exchange; `authorized` holds, `hold` closes). `dryRun` checks the patch strictly — the template
    exists, `data` keys are its field ids (an unknown key is refused with the template's fields), choice values are
    its options (stored as `[{value, title}]`), the account name and currency exist, every posting's account will
    exist, transfers are balanced in one currency, `existing` is visible — and answers a diff (create / exists /
    existing, edges, accounts, postings) with the ledger mode and the bulk warning (> 50 objects). Recognition finds
    the operation's own actors (ref `gb:<operationId>:<key>`) and candidates by title and `data.aliases`; the apply
    refuses a candidate unless the patch names it `existing` or sets `new`. Phase a is one atomic `batch` with result
    references (actors, placements on an optional layer, edges and their placements, `account_actor/create`);
    phase b posts `transaction/atom/create` and `transfer/create` with ref `<operationId>:<key>`, looked up first, so
    a repeated patch writes nothing twice. A `transfersAmount_*` edge is refused (a transfer draws it). A workspace
    still on the legacy ledger (`ledgerWrongAPI`) keeps the structure and skips the postings with a sentence for the
    person; the dry run says so beforehand. `source` adds a chip (`[file=…]`, `[actor=…]`, `[quote=…]`) to the
    description.
  - Saved views on `ActorFilters`: `saved_view_create` (conditions written in the filter editor's `q`),
    `saved_views_find`, `saved_view_run` (`filterActorId`, with `count`).
  - Personal memory on the person's twin actor: `memory_save` / `memory_get` keep Basic Memory's micro-syntax in
    `data.aiMemory`; a relation `- type [[Actor]]` is also an edge from the twin, and `forget` deletes that edge.
    Whose memory is the credential's to say (the run's JWT), never the model's `selfUserId`.
  - `transfer_form_fields_create` (`transfer/form-fields/create`): `contracts/parity-openrpc.json` projects one more
    method from the same pinned document (sim-api `87dd69ce`, sha256 unchanged; develop `056c970f` serves the same
    document), 156 methods.
  - Groups: `ontology_apply` in `graph` (the plain `console` catalog has no room under its 108 KiB budget);
    saved views in `forms` (and `saved_views_find`/`saved_view_create` in `charts`); memory in `core`;
    `transfer_form_fields_create` in `forms` and `finance_setup`. `ledgerWrongAPI` is a known error reason.
  - Skills: new `simulator-ai-ontology`; the guide routes to it; `simulator-ai-finance` explains transactions vs
    transfers and the legacy ledger.

- Form-field transfers (sim-api !587 / CE-16150, `formFields` from !547 / CE-16152): `transfers_filter` /
  `transfers_filter_count` take `kind: "formFields"` (only form-field and owner transfers, any field) and
  `formFields` (narrow to `(formId, fieldId)` pairs); neither combines with `accounts` / `accountType`. `actorIds`
  now also matches an owner change that moved the actor (`value[].value`), with `kind` and without. The finance
  skill says how to search transfers. `contracts/parity-openrpc.json` is re-pinned as a whole at sim-api develop
  `87dd69ce`: besides the two transfer methods it brings `ownerId` / `extraData` on `actor/create` /
  `actor/update` (pinned only: `actor_create` / `actor_update` keep their params), the Gantt placement keys on
  `graph/layer/actors/manage` items, drops the `ds` type from `reaction/create`, and refreshes descriptions of
  seven more methods.

- Template avatar on actor reads (sim-api !585 / CE-16164): with `with: ["avatar"]` sim-api adds `formColor` and
  `formPictureObject` — the account template's colour and picture a graph draws an actor with when it has none of its
  own. The pinned contracts already carry both (re-pinned at sim-api `b2d4aeb9`); `actor_get` and the actors skill now
  say what they mean (`actor_by_ref_get` / `actor_system_get` get no avatar from sim-api, and their
  descriptions now say so), and a test holds that placement compaction keeps them.

- Gantt placement keys (CE-16071): sim-api types four placement `layerSettings` keys of the Graph Editor's Gantt
  view — `baseline {startDate, endDate}`, `neighbors`, `ganttOrder`, `ganttPhase` — on public
  `graph/layer/actor_settings/save` and `graph/layer/actors/manage` creates (`null` clears one; a broken value is
  `invalidParams` naming the key). The graph skill explains them; `layer_placements_list` / `layer_actors_search`
  already return them (a test now holds that). No tool edits them on an existing placement; `layer_placements_manage`
  passes them through on a create. `contracts/public-openrpc.json` and `contracts/graph-elements-openrpc.json` are
  re-pinned at sim-api `b2d4aeb9` (also brings additive actor fields on `actor/get` / `graph/layer/actors/list`
  and `form/get`, and the elements `timeZoneOffset` -840..720 bounds, a param the tool does not send);
  `cmd/gen-client` decodes a nullable type list (`["number","null"]`) and refuses it on a projected field.
  `parity-openrpc.json` keeps its pin until its next whole-projection re-pin (a re-pin rewrites many tool input
  schemas, e.g. `actor/create` gains `ownerId`/`extraData`); `graph-create-openrpc.json` keeps its pin because its
  `*/operation/get` receipt methods are not on sim-api develop.

- The layer's default collapse (CE-16245): `layer_collapse_get` / `layer_collapse_update` read and change what the
  user sees — the layer author's default (`data.collapseDefault`) under the user's own changes; expanding a default
  fold expands it for the user only. The collapse contract is re-pinned (`state/get|update` answer `default` and
  `expanded`; `graph/layer/collapse/children` lists a collapsed actor's hidden children with `roots`/`conditional`).

- Collapsed branches for AI (CE-16204): `layer_collapse_get` reads the user's own Graph Editor collapse of a layer
  (folds whole or by condition with their hidden counts and titles, wide fans over the layer's limit, one page of
  what hides under a fold or a fan), `layer_collapse_count` previews a fold by condition, and `layer_collapse_update`
  (console only) folds and unfolds for the user through public `graph/layer/collapse/state/update` — their open
  editor follows at once. The write is refused with an API key (it would change the API user's view, which nobody
  sees). Reads are also in `graph-read`; all three are in the `graph_extra` group, not the plain console catalog.
  `layer_settings_update` takes `maxVisibleChildren` (0 off or 1–200: the layer's fan limit for every viewer).
  The new public methods are pinned in `contracts/collapse-openrpc.json` (`cmd/gen-graph-contract -profile collapse`).

- The Release workflow fills the draft GitHub release from the tag's `## [X.Y.Z]` section of `CHANGELOG.md`
  (a ` - YYYY-MM-DD` suffix on the heading is fine) and falls back to generated notes only when that section is
  missing or empty. `[Unreleased]` moves back to the top of this file, and the entries that shipped in 0.1.0 (left
  under `[Unreleased]` when that release was cut) move into its section, so the next release lists only what is new.

- `reactions_list` and the reactions skill say that `with: ["parentActor"]` leaves the parent out when it is a
  hidden reaction the caller cannot read (no `execute` on the actor) — sim-api now omits it for a still-visible
  reply to such a note (CE-16234 follow-up); `parentId` keeps naming it. Description-only; tool schemas unchanged.

- `reaction_create` / `reaction_update` and the reactions skill say how sim-api now treats hidden reactions
  (CE-16234): a reply to a hidden reaction is always hidden and only a user who reads that reaction may answer it
  (others get "Parent actor not found"); `reaction_update {hidden: false}` on such a reply fails with `notAllowed`;
  a hidden reaction never goes into a live meeting transcript, and hiding a transcribed one takes its line out.
  Tool input schemas are unchanged; the pinned parity projection (`contracts/parity-openrpc.json`) keeps its older
  `hidden` field descriptions until its next whole-projection re-pin.

- `chart_data_get` reads what a chart (dashboard actor) shows over a period through public `dashboard/get`
  (CE-15981): one series per account, `data[]` buckets for line/stackedBar charts or with `with: ["series"]` for any
  chart type, and with `with: ["total"]` the sum of every series as a whole and per bucket; `actorIds` keeps only
  those actors' series. The period is the caller's (a chart's saved range is not applied); an answer over 256 KiB is
  refused with a hint to narrow it. Read-only, in `graph-read` (workspace mode) and `console-full` (`charts` group,
  not the `console` core). Pinned as its own projection (`contracts/dashboard-openrpc.json`, sim-api `d13fc772`: `timezoneOffset` -840..720, JS sign) by
  `cmd/gen-graph-contract -profile dashboard`. The CDU v2 reference is regenerated from sim-api `d13fc772` and
  simulator-ui-kit `edefb4b5`.

## [0.1.0]

- Sign in as yourself, without an API key: with no host credential the server starts in login mode, and `login`
  opens the SuperAdmin page in the browser (OAuth2 PKCE, the legacy plugin's public client), `workspaces_list` and
  `workspace_set` choose the workspace, `whoami` and `logout` complete the set. The session and the chosen workspace
  are kept per API origin in `~/.config/simulator-ai/credentials.json` (0600) and renewed with a refresh token when
  SuperAdmin issues one. `SIMULATOR_AI_API_KEY` / `SIMULATOR_AI_AUTHORIZATION` / `SIMULATOR_AI_DELEGATED_TOKEN` and
  `SIMULATOR_AI_WORKSPACE` keep precedence, and a host Authorization process (AI Console) gets no new tools.
  In login mode `SIMULATOR_AI_ORIGIN` defaults to `https://mw.simulator.company` (host credentials still need it, and actor-bound profiles still need a host credential); new optional `SIMULATOR_AI_ACCOUNT_URL`,
  `SIMULATOR_AI_OAUTH_CLIENT_ID` and `SIMULATOR_AI_CONFIG_DIR`. `make client-smoke` gains `-profile login`.

- Go 1.27.4 (`go.mod`) for GO-2026-6859 in `net/http`; a source build needs Go 1.27.4 or a toolchain download.
- Build and edit large multi-page Smart Forms from the AI Console. `smart_form_files_get` answers at most 40,000
  characters of sources (files past that come without `source` and a `note`; one long file is cut with `next` and read
  on with `offset`), reads a page or definition as an outline (`outline: N`, one line per node) and one node by
  `nodeId` (an id or a JSON Pointer), and no longer asks `application/struct` for sources. `smart_form_files_update`
  requires `ifMatchHash` with `source`; a stale one is refused with the file's hash now and the node ids the sent
  source lacks. `smart_form_release` reads page configs one by one for its pending check. `smart_form_page_render`
  joins the plain `console` catalog (62 tools), takes `ref`, `envTitle`, `page`, `query` and answers a summary
  (`full: true` for the whole render).

- `graph_build` groups a hierarchy: ranks are ordered by their neighbours (barycentre sweeps) and every node's
  children sit in a block under it, the parent centred, so an org chart no longer interleaves departments over wrapped
  rows. More than six childless children fold into a near-square block (25 make 5 by 5); a row wider than `rowCells`
  is narrowed first and wrapped inside the parent's block only then. Flowchart blocks keep whole ranks, now in the
  same order, as does `flowchart_layout`. Without `origin` a section takes the highest free place within 80 columns of
  the layer's content, so a layer built in sections fills rows instead of one strip; the answer's `next` is gone.

- Build large graphs from the AI Console: `graph_build` creates actors, placements, edges and edge placements in one
  call from caller-chosen keys (up to 2000 nodes and 4000 edges, atomic batches of 99, layered / grid / given layouts
  with rank wrapping and an origin), repeats safely under an `operationId` (actor refs `gb:<operationId>:<key>`) and
  answers a compact result; `graph_build_delete` removes one operation. `actors_create` takes an `operationId` too.
  Both are in the plain `console` catalog.
- New tool group `graph_extra` (holes except `hole_close`, `layer_draw`, `layer_node_expand`, `layer_settings_update`,
  `layer_stats_get`, `layer_compact`, `layer_prune_long_edges`), split from `graph`: hosts that filter by group must
  know the name.
- `layer_placements_create` and `layer_positions_update` take 500 items (the server's limit); `layer_compact` moves
  layers of any size in ordered calls of 500; `flowchart_layout` wraps wide ranks and takes an `origin`.
- Bulk creations send `addToRecent: false`. Layer occupancy is read in pages of 200 until an empty page (a short
  page is not the last).

- Run the main-promotion check (Develop only) on `pull_request`: GitHub's default block of `pull_request_target`
  for public repositories stopped it from starting (startup_failure during the 2026-11-09 brownout).

- Answer "how many templates" exactly and cheaply: `forms_count` joins the plain `console` catalog and core group,
  and `forms_list` rows are compact (id, title, type, isDefault; `full` for the rest). `reactions_list` drops the
  AI reasoning trace (`treeInfo.reasoning`) and `accounts_list` its per-row noise unless `full` is sent.

- Add `layer_stats_get`, `layer_node_expand`, `layer_settings_update` and `account_pair_create` to the plain
  `console` catalog: AI Console runs on the baseline (router fallback) asked for them and missed them.

- Define repository quality criteria and attach verified CI/archive evidence to every release.
- Add a PR template; automated AI review and mandatory review approval remain disabled.

- Generate tool/profile availability from MCP registrations and check documentation drift in CI.
- Organize public documentation by workflow and keep complete inventories out of agent instructions.

- Add a Kiro Power with shared skills and read-only MCP configuration.
- Refresh public documentation and remove obsolete development-stage notes.

- Add Windows x64 ZIP packaging, PowerShell setup and native Windows MCP verification.

- Enforce develop as the only PR source for main; prepare release metadata before pre promotion.

- Add MIT licensing, packaged dependency notices and checksum/install verification.
- Support release archive rehearsals without publishing and protected-PR weekly promotions.

### Added
- Required CI for formatting, lint, contracts, tests, race detection and vulnerability/secret scans.
- Reproducible CDU reference checks from committed public input projections.
- Version inspection without credentials: `simulator-ai --version`.
- Verified release artifacts for Linux and macOS, coordinated by sim-deploy.

### Changed
- Rewrite the public README around installation, profiles and examples; move the detailed tool catalog into its own reference.
- record verified release quality evidence without review gates
- use a repository link in copied PR descriptions

### Fixed
- Upgrade the Go toolchain to 1.27.3 for GO-2026-6809.
- Resolve static-analysis findings and refuse redirects in the live smoke HTTP client.
