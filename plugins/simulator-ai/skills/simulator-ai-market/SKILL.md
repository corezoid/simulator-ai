---
name: simulator-ai-market
description: "The stand's Market of Smart Form and graph templates: find, preview, install, update, rate. Triggers: \"install from the Market\", \"знайди шаблон у Маркеті\", \"встанови шаблон\"."
---

Use the installed `simulator-ai` catalog with profile `console-full`, group `jobs` (the `market_*`
tools are not in the plain `console` core). Answer the person in their language and call things by
their platform names: **Market**, template, Smart Form, graph, account templates, actors.

The **Market** is the stand's catalog of templates: ready-made Smart Forms (`kind: smartForm`) and
graphs (`kind: graph`), each with versions. Installing one imports its archive into this workspace
as a **copy** that belongs to the workspace: later versions reach it only through an update. The
Market keeps installs and ratings itself; you only read them. Publishing a template is done in the
platform by Market publishers and has no tool here; getting a Smart Form or graph ready for it
(checks, release, card texts) is `simulator-ai-market-prepare`.

## Start with access

`market_access_get` first, once per conversation:

- `state: notConfigured` — the stand has no Market: say so and stop (every other `market_*` tool
  is refused with `marketNotConfigured`).
- `settingUp` — it is being deployed; lists are empty for now: say so.
- `ledgerOff` — the catalog and installs work, but there are no statistics and rating is refused.
- `canInstall: false` — the person may browse, not install: say the workspace's import permission
  is needed before you offer an install.
- `sources` — the catalogs the person may browse: `local` first, then linked environments. Pass
  an `id` as `source` to the reads; leave it out for `local`.
- Empty `sources` with `state: ready` — this credential reads nothing: only a signed-in person uses
  the Market, and an API key (`whoami`: `apiKey`) sees empty lists and is refused installs
  (`marketPersonsOnly`). Say a person's login is needed; never report it as an empty Market.

## Find a template

- `market_templates_list` with what the request gives: `query` (the person's words: matched in
  title, summary, publisher, tags and ref), `kind`, `contains` (e.g. `["processes"]` for templates
  with Corezoid processes), `categoryId` (from `market_categories_list`), `sort` (`popular` by
  default, `topRated`, `trending`, `new`). Show the cards by `title` and `summary`, with the rating
  when there is one; never show only refs.
- More pages: pass `nextCursor` as `cursor` with the same filter while `hasMore`. A total is a
  separate call, `market_templates_count` with the same filter and a `cap`; ask it only when the
  person wants the number.
- `market_template_get {ref}` for the one the person picks: its description, what it **contains**
  (account templates, actors, graphs with layers, Smart Forms with pages, Corezoid processes),
  `requires.corezoid` (an install creates a Corezoid project), versions and statistics. Unknown and
  hidden templates answer the same `marketTemplateNotFound`: say you did not find it.

## Install

1. `market_install_preview {ref}` (and `version`/`source` if named). Tell the person, briefly, what
   the install creates (`root`, `counts`) and which `items` already exist here (`existing`).
2. For each existing item ask, in plain words, whether to **reuse** the existing one (its fields and
   data stay; new fields of the template are not added), make a **copy** beside it (`replace`) or
   stop (`error`). Items the person does not care about keep their `defaultStrategy`: leave them out.
   A member is `{type, id, ref, strategy}` with the item's `id` and `ref`; `type` is `form` for an
   item of `kind: form` and `actor` for every other kind.
3. Ask for the new root's `title` and propose an `appRef` (5-255 of `0-9a-zA-Z_-`, unique among the
   workspace's Smart Forms); `sharedWith` stays the default (its access list) unless the person
   wants it wider.
4. `authorize`: only if the template runs Corezoid processes and the person explicitly agrees that
   its Smart Forms may call the API with **their** session; name which. It takes refs **in the
   archive**: the preview's `root.ref` and the `ref` of each item of `kind: smartForm` — never the
   new `appRef` (sim-api refuses a ref the archive does not hold). Never fill it on your own.
5. Get a clear yes, then `market_install {ref, appRef, title, members?, authorize?}`. It answers an
   import task: follow it with `task_get` until `completed` (or `failed`: tell the person the error),
   then give the copy by `title` (`actor_by_ref_get {ref: appRef}` or `market_installed_list`) and
   a link (`build_link`).

Refusals to explain: `marketVersionYanked` (that version was withdrawn: offer the current one),
`marketSettingUp`, `marketArchiveCorrupted` (the template's archive is damaged: the person cannot fix
it, the Market publishers can), a taken `appRef` (propose another).

## Installed copies, update, rating

- `market_installed_list` lists the copies in this workspace with `templateRef`, installed `version`
  and the person's `rating`. Compare with `market_template_get` to say whether a newer version exists.
- **Update** (`market_upgrade`) is for **Smart Form** copies only; a graph copy is refused
  (`marketUpgradeNotSupported`): offer to install the new version as a second copy with `reuse`.
  Before it: `market_install_preview {ref, actorId}` and tell the person plainly that the copy's
  pages and files are **replaced** by the version's (their own page edits are lost, files not in the
  version are deleted) and ask about the data: `dataPolicy` `keep` (keep the copy's data) or
  `overwrite` (take the version's) — required, never assumed. Then follow the task with `task_get`.
- **Rating** (`market_rate {actorId, stars}`, 1-5) only when the person asks to rate a template they
  installed. Only the person who installed the copy may rate it (`marketNotInstaller` otherwise:
  say who can); rating again replaces the old stars, at most 10 changes per copy
  (`marketRatingLimit`). Never rate on your own or suggest a number.
