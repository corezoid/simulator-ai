---
name: simulator-ai-market-prepare
description: "Prepare a Smart Form or graph for publishing as a Market template: check, release, card texts. Triggers: \"prepare a Market template\", \"підготуй шаблон до публікації\"."
---

Use the installed `simulator-ai` catalog with profile `console-full`, groups `jobs`, `smart_forms`
and `graph`. When the Smart Form or graph tools are missing from this run, say you cannot check the
source and ask the person to repeat the request naming the Smart Form or graph; do not write the
card blind. Answer the person in their language and use platform names: **Market**, template, Smart
Form, graph, account templates, actors, Corezoid processes.

The result is a template that is **ready to publish**: a checked source, a release (for a Smart
Form) and the texts of the card. **Publishing is the person's step** in the platform; there is no
tool for it. Never say a template is published because you prepared it. To find or install a
template, use `simulator-ai-market` instead.

## 1. What is published, and where

- Ask which Smart Form or graph it is, unless the page or layer the person is on says so. The kind
  is `smartForm` or `graph`; a template keeps its kind forever.
- `market_access_get`. `notConfigured`: say the stand has no Market and stop. `settingUp`: it is
  not ready yet. `local` absent: this credential or stand has no Market of its own to publish to.
  `local.isMarketWorkspace: false`: templates are published only from the Market's own workspace;
  you can still check the source and write the texts, and the person has to bring the source there
  first (install or import its archive). `local.canPublish: false` in the Market's workspace: this
  person is not a publisher; go on only if they want the texts for someone who is. `ledgerOff` does
  not stop a publish.
- New template or new version? `market_templates_list {query, kind}` with words of its title, and
  again with `status: "draft"` (publishers see drafts only that way). For one that looks the same,
  `market_template_get {ref}`: `manage.source.actorId` equal to this Smart Form or graph means it
  is this template. Otherwise ask: a **new version** of it, or a separate template. A deprecated
  template is in neither list: if the person remembers one, open it by `ref`. A new version starts
  from that card: change only what the changes require.

## 2. Check the source

Read before you write a word about it: the texts may name only what is there.

**Smart Form.** First ask whether to publish a **new release** of develop or one that already
exists. `smart_form_files_get` reads develop; for an existing release check and render
`production`, and say that you read develop's files, which may differ. `production` is the release
served now (`smart_form_release_get {appId}`): when the person picks an older one, say your checks
do not cover it.

- `smart_form_resources_check {actorId, env?}`. `fileError`: the `resources` file is invalid and
  its members would not travel, a must-fix. Every member must be `ok`, with nothing `unlisted`, in
  `numericIds` or unresolved in `expressions`. `truncated`: you did not see everything. The check
  reads a few known props of pages and definitions only, so look yourself for literal ids of
  templates, actors, layers, accounts and currencies in the files, the root `viewModel` included:
  such an id breaks in another workspace. A member with an empty `usedBy` is used by no page but
  still travels: ask whether it belongs (Corezoid may use it). How to repair each status:
  `simulator-ai-smart-forms`.
- `accounts` in the `resources` file (not in the check's answer) must be `structure`, the default:
  the Market refuses `transactions`, and `balances` would install this workspace's amounts.
- `smart_form_page_render {ref, envTitle, page}` for each main page: an error or a `warnings` entry
  is a defect. It runs the page's Corezoid initialization, so ask first when that writes something.
- A member that is a Smart Form travels in its **production** state with its own members, and a
  graph member with its layers: repeat this step for each.

**Graph.** Its layers: `graph_list {actorId: <graph>, type: "children"}`; then `layer_digest
{full: true}` for each, reading its `notes` for what was cut. The export takes the graph, its
layers and the actors placed on them, and more than it seems:

- a graph placed on a layer comes with its own layers: check them too;
- a Smart Form placed on a layer comes with **all** its environments, the unreleased develop
  included, and its Corezoid identifiers, but without the processes: say in the description what
  has to be connected. What its `resources` file lists comes only when it is on the graph too: run
  `smart_form_resources_check` on that form and compare, or offer to publish it as its own template;
- actors named in a template's filters or select options, and actors whose account feeds a formula
  inside, come too.

A link to an actor on no layer does not travel; the publish dialog shows what stays outside. Prefer
placing that actor on a layer to following links outside the graph, which can take far more than
the person expects.

**What must not leave the workspace.** Everyone who installs the template receives its content:
actors with their data, descriptions and attachments, page texts and `viewModel`. A Smart Form
template bound to Corezoid carries the **whole Corezoid project**: the code of every process in it,
also those the form does not use, its API gateway, and the login, company and process identifiers
(the API secret is removed). Keys, addresses and customer names written into process nodes go with
it. Look through what you read for:

- names, e-mails, phones, documents and other data of real people or customers;
- keys, tokens, passwords, webhook addresses, internal hosts;
- amounts and contracts of real work; test leftovers («test», «asdf», copies);
- `members` with `include: "actors"` or `"selected"` that carry working records: reference data
  (statuses, categories) belongs in a template, records of real work do not.

List each finding with where it is, and **never repeat a secret's value**. Then say plainly what you
did **not** read: Corezoid processes, attachments and descriptions you did not open, whatever a
limit cut. Ask the person to look through the Corezoid project themselves before the release. Your
look is help, not a guarantee. Change or delete nothing without a yes for that change; prefer sample
data in a copy to cleaning the original people work with. A found key also has to be replaced where
it was issued: tell the person.

Give the person the list: **must fix**, **better fix**, **fine**. Do not go on to the release while
something from the first group is open, unless the person decides so after seeing it.

## 3. Release (Smart Form only)

A template is made from a **production release** whose archive is ready. For an existing release go
straight to its archive. A new release replaces what users of this form see now: name what changes
and get a yes, then `smart_form_release {appId, title, description}`.

`smart_form_release_archive_get {actorId, releaseId}`: wait while it is `building`; `ready` is the
goal, and its `size` (bytes) must be at most 26214400, the Market's limit of 25 MB. `failed`:
`smart_form_release_archive_retry` once, then report the error. `none` (a CDU v1 form, or a release
made before archives) or `pruned`: this release cannot be published; explain, and offer a new
release where that helps. When the release you just made answers `none`, do not release again:
report it. Never show its `downloadUrl`: the link opens without signing in.

A graph needs no release: the publish dialog exports it, for which the person needs the
`import_export:management` permission and access to everything on it. The 25 MB limit holds here too
and shows only when publishing: warn when the graph has many or large attachments.

## 4. The card

Write the texts for someone who has never seen this workspace: what it does for them first, how
it is built after. Facts only from step 2: no invented numbers, customers, integrations or
promises, no «best» or «innovative», no emoji. Do not describe what the Market shows by itself
(counts of what is inside, installs, rating, version, publisher).

| Field | Rules |
| --- | --- |
| Title | What it is, 2-5 words, up to 255 characters; no version, no «template», no workspace or customer name |
| Short name (`ref`) | 5-64 of `a-z`, `0-9`, `-`, starting and ending with a letter or digit. Permanent: a new version must use the same one. Check with `market_template_get {ref}` that a new one is free; not found may also mean a template hidden from this person |
| Summary | One sentence, at most **160 characters** with spaces: who does what with it. Count them; aim for 120. It is what people read before opening the template |
| Description | Markdown: one paragraph on the task it solves; `## What you get`, 3-6 points in the reader's terms; `## How to start`, the first steps after an install; `## Before you install`, only when something is needed: Corezoid, access, data to fill in |
| Categories | 1-8 of `market_categories_list`, by `title`; usually one or two. None fits: say so; a publisher can add one in the Market graph (others do not see empty categories) |
| Tags | Up to 10, each up to 32 characters: words people would type that are **not** in the title or summary, in the languages of the stand's people. Search looks for the typed phrase literally, so a tag «відпустка» is how that word finds *Leave requests* |
| Version | `MAJOR.MINOR.PATCH`, greater than every existing version, drafts and withdrawn ones included; `1.0.0` first. Patch: fixes. Minor: something added. Major: installed copies need attention after the update |
| What changed | New versions only: 1-5 points in the reader's terms, and what an installed copy must do |
| Cover | A PNG or JPEG the person makes: suggest which page or layer to show, without real data on it. You do not make it |

Write in the language the Market's other templates use (`market_templates_list` shows it), or ask
when they are mixed.

For **What changed** of a Smart Form: `manage.source.release` of `market_template_get` is the
**number** of the production release behind the current version. Numbers are counted per
environment: find that `releaseNumber` in `smart_form_releases_list {actorId, envId}` with the
`productionEnvId` of `smart_form_files_get`, and pass the two releases' ids to `smart_form_release_diff {actorId,
releaseId: <published>, vs: <new>}`. Without `manage`, for a graph, or when the old snapshot is gone
(an env keeps its newest few), ask the person what changed. A diff lists files: translate it into
what a person will notice, and never paste file names.

## 5. Hand over

Show the whole card in the order of the table, each field as plain text ready to copy, and ask for
corrections. Then tell where to publish: the Smart Form editor's menu or the graph editor's export
menu, *Publish to Market…*, then the release (Smart Form) and these texts. *Save as draft* first is
a good default for a new template; it goes live with *Publish* in the template's *Publishing* block
in the Market.

The person chooses **who sees it**; name the choice, do not make it. A new template starts at
*everyone in this environment*; *selected workspaces* narrows it. *Available to linked environments*
also offers it to other stands and works only together with *everyone*. A new version keeps the
template's current choice, linked environments included, so it reaches those people at once.

After they say it is published, `market_template_get {ref}` confirms the version and what is inside.
Compare `counts` with what you meant to publish; the lists in `contents` are partial (processes are
only counted). A missing piece usually means it was not in `resources` or not on a layer of the graph.
