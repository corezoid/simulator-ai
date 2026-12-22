---
name: simulator-ai-market-prepare
description: "Prepare a Smart Form or graph for publishing as a Market template: check, release, card texts. Triggers: \"prepare a Market template\", \"підготуй шаблон до публікації\"."
---

Use the installed `simulator-ai` catalog with profile `console-full`, groups `jobs`, `smart_forms`
and `graph`. Answer the person in their language and use platform names: **Market**, template,
Smart Form, graph, account templates, actors, Corezoid processes.

The result is a template that is **ready to publish**: a checked source, a release (for a Smart
Form) and the texts of the card. **Publishing is the person's step** in the platform; there is no
tool for it. Never say a template is published because you prepared it. To find or install a
template, use `simulator-ai-market` instead.

## 1. What is published, and where

- Ask which Smart Form or graph it is, unless the page or layer the person is on says so. The kind
  is `smartForm` or `graph`; a template keeps its kind forever.
- `market_access_get`. `notConfigured`: say the stand has no Market and stop. `settingUp`: it is
  not ready yet. `local.isMarketWorkspace: false`: templates are published only from the Market's
  own workspace; you can still check the source and write the texts, and the source has to be
  brought there first (its archive, installed or imported by the person). `local.canPublish: false`
  in the Market's workspace: this person is not a publisher; say so, go on only if they want the
  texts for someone who is. `ledgerOff` does not stop a publish.
- New template or new version? `market_templates_list {query, kind}` with the words of its title.
  When one looks the same, `market_template_get {ref}` and ask: a **new version** of it, or a
  separate template. A new version starts from that card: change only what the changes require.

## 2. Check the source

Read before you write a word about it: the texts may name only what is there.

**Smart Form.** `smart_form_files_get` (pages, `viewModel`, `locale`, `resources`), and
`smart_form_page_render` for each main page: a `warnings` entry or an error is a defect to report.
`smart_form_resources_check {actorId}`: every member must be `ok`, with nothing `unlisted`, in
`numericIds` or unresolved in `expressions`; what a page uses by a literal id does not travel with
the template and breaks it in another workspace. A member with an empty `usedBy` is used by no page:
it still travels, so ask whether it belongs (Corezoid may use it). How to repair each status, and
the `resources` file: `simulator-ai-smart-forms`. `accounts` in that file must be `structure` (the
default when absent; the check does not report it, read the file): `transactions` is refused by the
Market, and `balances` would install this workspace's amounts for everyone.

**Graph.** Its layers: `graph_list {actorId: <graph>, type: "children"}`; then `layer_digest` for
each. The export stops at the graph: its layers and the actors placed on them. A link to an actor on
no layer does not travel; name such links and ask whether to place that actor on a layer. Prefer
that to following links outside the graph, which can take in far more than the person expects. An
export made by the publish dialog carries no Corezoid processes: when the graph depends on them, say
it in the description.

**What must not leave the workspace.** Everyone who installs the template receives its content:
actors with their data, descriptions, attachments, page texts and `viewModel`, and for a Smart
Form with Corezoid the API login, company and process identifiers (not the API secret). Look
through what you read for:

- names, e-mails, phones, documents and other data of real people or customers;
- keys, tokens, passwords, webhook addresses, internal hosts;
- amounts, contracts and comments of real work; test leftovers («test», «asdf», copies);
- `members` with `include: "actors"` on a template that holds working records: reference data
  (statuses, categories) belongs in a template, records of real work do not.

List each finding with where it is, and **never repeat a secret's value**. Say plainly what you did
not read (attachments you did not open, layers or actors past a page limit): your look is help, not
a guarantee. Change or delete nothing without a yes for that change; prefer sample data in a copy to
cleaning the original people work with. A found key also has to be replaced where it was issued: tell
the person.

Give the person the list: **must fix**, **better fix**, **fine**. Do not go on to the release while
something from the first group is open, unless the person decides so after seeing it.

## 3. Release (Smart Form only)

A template is made from a **production release** whose archive is ready. A release replaces what
users of this form see now: name what changes and get a yes. Then `smart_form_release {appId,
title, description}` and `smart_form_release_archive_get {actorId, releaseId}` until `ready`;
`failed`: `smart_form_release_archive_retry` once, then report the error. Do not release when the
production release already holds these files and its archive is ready. A graph needs no release: the
publish dialog exports it.

## 4. The card

Write the texts for someone who has never seen this workspace: what it does for them first, how
it is built after. Facts only from step 2: no invented numbers, customers, integrations or
promises, no «best» or «innovative», no emoji. Do not describe what the Market shows by itself
(counts of what is inside, installs, rating, version, publisher).

| Field | Rules |
| --- | --- |
| Title | What it is, 2-5 words, up to 255 characters; no version, no «template», no workspace or customer name |
| Short name (`ref`) | 5-64 of `a-z`, `0-9`, `-`, starting and ending with a letter or digit. It is permanent: a new version must use the same one. Check with `market_template_get {ref}` that a new one is free; not found may also mean a template hidden from you, so say it is free as far as you can see |
| Summary | One sentence, at most **160 characters** with spaces: who does what with it. Count them; aim for 120. It is what people read on the card before opening it |
| Description | Markdown: one paragraph on the task it solves; `## What you get`, 3-6 points in the reader's terms; `## How to start`, the first steps after an install; `## Before you install`, only when something is needed: Corezoid, access, data to fill in |
| Categories | 1-8 of `market_categories_list`, by `title`; usually one or two. None fits: say which is missing, a publisher adds it in the Market graph |
| Tags | Up to 10, each up to 32 characters: words people would type that are **not** in the title or summary, in the languages of the stand's people. Search looks for the typed phrase literally in the title, summary, publisher, short name or one tag, so a tag «відпустка» is how that word finds *Leave requests*; tag word forms people type, one per tag |
| Version | `MAJOR.MINOR.PATCH`, greater than every published one, withdrawn ones included; `1.0.0` first. Patch: fixes. Minor: something added. Major: installed copies need attention after the update |
| What changed | New versions only: 1-5 points in the reader's terms, and what an installed copy must do |
| Cover | A PNG or JPEG the person makes: suggest which page or layer to show, without real data on it. You do not make it |

Write in the language the Market's other templates use (`market_templates_list` shows it), or ask
when they are mixed.

For **What changed** of a Smart Form: `smart_form_releases_list` and `smart_form_release_diff
{actorId, releaseId: <published>, vs: <new>}`. The Market does not say which release a version came
from: match it by the release title or date and confirm with the person. An env keeps snapshots of its
newest 5 releases only; when the old one is gone, or for a graph, ask the person what changed. A
diff lists files: translate it into what a person will notice, and never paste file names.

## 5. Hand over

Show the whole card in the order of the table, each field as plain text ready to copy, and ask for
corrections. Then tell where to publish: the Smart Form editor's menu or the graph editor's export
menu, *Publish to Market…*, then the release (Smart Form) and these texts. *Save as draft* first is
a good default for a new template. The person also chooses **who sees it**: selected workspaces or
everyone; name the choice, do not make it.

After they say it is published, `market_template_get {ref}` confirms the version and what is
inside. Offer to compare its `contents` with what you meant to publish; a missing piece usually
means it was not in `resources` or not on a layer of the graph.
