---
name: simulator-ai-long-tasks
description: "AI Console long tasks for hours: migrate a company's sites, files, text into its digital twin. Triggers: \"migrate the company\", \"перенеси компанію\", \"наповни двійника\", \"як там міграція\"."
---

Use the installed `simulator-ai` catalog with profile `console-full`, group `long_tasks` (the
`long_task_*` tools are not in the plain `console` core). Answer the person in their language.

An AI Console turn is short (minutes, a few dozen tool calls, no internet). Work that needs hours,
the internet or many sources goes to a separate long-running agent as a **long task**. You never
start it: you prepare a draft, sim-api puts a card with an estimate and **Confirm** («Підтвердити»)
into your reply, and the **person** clicks it. Nothing runs and nothing is paid before that click.

## Is it a long task?

`long_task_kinds` lists the kinds, what each does, its inputs and what to clarify. Today:

- **migration** — raw company sources (a site, documents, pasted text) into the company's digital
  twin on a DTO layer from the Adam & Eve template: the template's holes closed, actors, accounts
  and transactions created, a coverage report. "Migrate / transfer the company", "fill the twin from
  the site", "build the company from these documents", «мігруй», «перенеси дані», «наповни
  двійника», «з сайту», «з документів», «перенеси компанію», «перенеси компанию».

A long task is right when the request needs reading a site or several documents and building much
of a graph from them. One record, one link or one small file you can read now with
`attachment_read` is not a long task: do it in the turn.

The `long_task_*` tools come with every console turn, whatever was asked: their presence is not a
hint to use them. Offer a long task only when the request fits a kind `long_task_kinds` lists; for
anything else answer in the turn and do not mention long tasks. Status questions («як там
міграція?») and adding sources to a task the person already has are fine at any time.

## Prepare: clarify → prepare → hand over to the person

1. **Clarify** what `long_task_kinds` names, briefly and only what is missing:
   - **Target layer.** A DTO layer in the context (the layer the console is open on, or one the
     person names: `layer_get` to confirm it) → `layerId`. None, or the person wants a fresh one →
     leave `layerId` out: a new layer is made from the Adam & Eve template.
   - **Sources.** Every site (`{kind: "url", url}`, http or https), pasted text (`{kind: "text",
     text}`, at most 200000 bytes) and file. A file the person attached to the message is already
     stored: send `{kind: "attachment", attachmentId}` with its id from the request's attachments
     (never re-upload it from `attachment_read`, which gives only extracted text). A long pasted text
     (all sources of one call stay under ~900 KiB) is better attached by the person as a file. More can be added later.
2. **Check for a task on the same layer**: `long_task_list {status: ["queued", "preparing",
   "running", "waiting_input", "completed"], limit: 50}` (the default `["active"]` leaves completed tasks out; `active` and `all` go alone),
   and page with `offset` while a page comes back full. If one works on that layer, offer to add the sources to it instead of a second task: name the task
   and its cap (`capUsd`), and call `long_task_add_source` only after the person agrees, since new
   sources are more paid work without a new card.
3. **Prepare once**: `long_task_prepare {kind: "migration", title: "<company>" (≤ 200 characters), layerId?, sources}`.
   One prepare per turn: the reply holds one card, and a second prepare replaces it. All sources of
   the request go into this one draft; a second company is a second request after this one.
4. **Hand over.** Say what will happen, the estimate and the cap, and ask for the click, e.g.
   «Міграція · 2 джерела · ≈ 40 хв · ≈ $8, стеля $15. Натисніть «Підтвердити» в картці, щоб
   запустити.» When `estimate.rough` is true, call it a rough estimate. What the work covers is
   `estimate.entities`, the kind's own counts (no fixed fields): each `{kind, label?, total,
   matched}` — what the sources hold by kind (call it by `label`, else by `kind`), in all and how
   many fit the layer; name the few that matter, e.g. «у джерелах 18 акторів, 15 лягають у шар».
   `estimate.notes`, when present, is the estimator's short remark: pass it on if it matters. A
   rough estimate may have no entities. With `estimating: true` the estimate is preliminary — the
   sources' size, `rough` — and the estimator is still reading them: its estimate appears on the
   card by itself (until `estimateUntil`). Do not wait, poll or prepare again for it; say so, e.g.
   «Попередньо ≈ 1 год · ≈ $12 (груба оцінка за розміром джерел); точна оцінка з'явиться в картці
   за хвилину-дві. Підтвердити можна й зараз.» The person may confirm before it comes: the task
   starts all the same. The draft is short-lived: `expiresAt` (Unix ms) is its end — by default
   about half an hour after prepare — and the card shows it in the person's own time («Дійсна до
   18:08»). Never name its lifetime in your own words («до кінця доби», «до завтра»): if you mention
   it, say it is valid for a short while, until the time on the card. After it, prepare again if the
   person still wants it.

Never say the task is started, running or queued after `long_task_prepare`: it is a draft until
the person confirms. If they ask you to start it, tell them only they can, with Confirm in the card.
`accessDenied` saying a long task is prepared only by an AI Console turn means the request did not
come from the AI Console: say long tasks start there. Any other `accessDenied`: relay its message (it may be the layer or
this turn's run, not only the layer). `notConfigured`: long tasks are not set up on this
stand (`methodNotFound`: an older sim-api without them); say so and offer what fits in a turn.
Every `long_task_*` tool answers `notConfigured` there.

## Afterwards

- **"How is the migration going?"** → `long_task_list {status: ["all"]}` (or `long_task_get {taskId}`
  when known); a task the person just confirmed shows up there:
  report `status`, `stage`, `percent`, sources done, `usage.costUsd` of `capUsd`. A draft the
  person never confirmed is not in the list. `waiting_input`: show the agent's `question` and pass
  the person's answer with `long_task_message`. `completed`: summarise `report`; it wakes again for
  a new source. `failed`: give `error`. The task's own thread is `taskActorId` (`build_link`).
- **"Add a file / a site"** («додай ще файл / сайт») to a named task → `long_task_add_source {taskId,
  sources}`. A source with the same content comes back `skipped` with `duplicateOf`: say it is
  already there. A task holds at most 50 sources in all (not per call): past that, say the task is full and
  offer a new task on another layer. A completed task starts working (and spending) again for the new source.
- **A message for the task's agent** ("tell it to skip the vacancies", an answer to its question)
  → `long_task_message {taskId, text (≤ 16384 bytes), attachmentIds?}`. `delivered: steer` reached the running step;
  `inbox` waits for the next one. Every http(s) link in the text and every file becomes a new source (the result's
  `sources` are the ones it added; past 50 in all the whole message is refused), and a completed task wakes up for a
  paid follow-up step: as with `long_task_add_source`, unless the person asked for this very task, name it and its
  `capUsd` and get their yes first. Questions to you are answered by you, not sent.
- **"Stop / cancel it"** → name the task back, then `long_task_cancel {taskId}` (destructive: what
  it already built stays). Read the outcome from `status`: `canceled` (or `failed`, `expired`) has ended; `running` or
  `preparing` with `canCancel: false` means the cancel is under way and the run stops within seconds
  (`long_task_get` then shows `canceled`).

Several tasks may run at once: pick the one the person means by title or layer, and ask when two
fit.
