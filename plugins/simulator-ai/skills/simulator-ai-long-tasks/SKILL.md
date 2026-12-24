---
name: simulator-ai-long-tasks
description: "AI Console long tasks for hours, of the kinds the stand runs (long_task_kinds); their status, sources, messages, cancel. Triggers: \"how is the task going\", \"як там задача\", \"додай ще файл\"."
---

Use the installed `simulator-ai` catalog with profile `console-full`, group `long_tasks` (the
`long_task_*` tools are not in the plain `console` core). Answer the person in their language.

An AI Console turn is short (minutes, a few dozen tool calls, no internet). Work that needs hours,
the internet or many sources goes to a separate long-running agent as a **long task**. You never
start it: you prepare a draft, sim-api puts a card with an estimate and **Confirm** («Підтвердити»)
into your reply, and the **person** clicks it. Nothing runs and nothing is paid before that click.

## Is it a long task?

`long_task_kinds` lists the kinds this stand runs, each as its profile describes it: `title`,
`description` (what it is for and when to offer it), `intro` (what the person is told of it before
it starts), `inputs`, `clarify` (what to ask before prepare), `targets`, `defaultTarget` and
`templates`. Pass `lang` (the person's language, e.g. `uk`) to get the title, description, intro,
questions and option labels in it where the profile has them. The kinds differ by stand and change
without a new plugin: read them, never assume one.

A long task is right when the request matches a kind's `description` and needs reading a site or
several documents and building much from them. One record, one link or one small file you can read
now with `attachment_read` is not a long task: do it in the turn — unless the person asked for the
kind itself. A request that names a kind (its `title`, in any language, or the work its title names)
or one of its targets (a new layer from a template, a new empty layer to build from the sources) is
a long task whatever the size of its sources: prepare the draft, never do that work in the turn.

The `long_task_*` tools come with every console turn, whatever was asked: their presence is not a
hint to use them. Offer a long task only when the request fits a kind `long_task_kinds` lists (an
empty list: none here); for anything else answer in the turn and do not mention long tasks. Status
questions («як там задача?») and adding sources to a task the person already has are fine at any
time.

## Prepare: clarify → prepare → hand over to the person

1. **Pick the kind**: the one whose `description` fits the request. Two fit: ask which, by their
   titles. None fits: no long task.
2. **Clarify** what the kind's `clarify` names, briefly and only what is missing (its `when` says
   when to ask; its `default` is what stands without an answer). Its items are of two sorts:
   - **Typed** (`type` set) — a field whose answer goes into `params` under the item's `id`:
     `text`, `textarea`, `url` (http or https) → a string; `select` → the `id` of one of its
     `options`; `multiselect` → an array of distinct option ids; `boolean` → `true` or `false`
     (never `null`).
     Ask in the conversation, in the person's words: name the options by their `label`, never by
     id, and offer the `default` where there is one («перенесемо структуру й людей — підходить?»).
     Fill `params` by the right type from the answer — e.g. `{"scope": ["structure", "people"]}`;
     a text question the person leaves empty (no `default`, `required: false`) stays out of
     `params`: never fill in a value of your own.
     A typed item with `required: true` and no `default` **must be answered** before prepare (an
     empty `""` or `[]` is no answer: sim-api refuses the draft). When the person does not care
     about an item with a `default`, take it or leave the key out (the kind then applies its own);
     never invent an option id: an answer that fits no option is asked again. Do not ask
     every typed question one by one: offer the defaults together and change only what the person
     wants.
   - **Secret** (`type: secret` — an access token, a password) — **never asked, named or put into
     `params`**. The person types it into a password field of the draft card before **Confirm**;
     sim-api seals it for the task's life and no one — you, the task's agent, the dialog — sees it
     again. Say the card will ask for it («токен введете в картці перед підтвердженням»). If the
     person pastes a token into the chat anyway, do not repeat or use it: ask them to revoke it and
     type a fresh one on the card.
   - **Untyped** (no `type`; `sources` and `target` are always untyped) — asked in words; the
     answer goes into the sources, the target or the title as before, never into `params`.
   Always settle:
   - **Target** — what the task writes into, one of the kind's `targets`:
     - `template` — a new layer made from one of `templates` (name them by `title`; the first is the
       default) → `target: {mode: "template", template: "<ref>"}`;
     - `scratch` — a new empty layer, the agent builds the structure itself → `{mode: "scratch"}`;
     - `layer` — an existing layer: the one the console is open on or one the person names
       (`layer_get` to confirm it) → `{mode: "layer", layerId}`;
     - `none` — no layer → `{mode: "none"}`.
     Offer only the kind's `targets`. When the person does not choose, leave `target` out: the
     kind's `defaultTarget` applies (say which it is).
   - **Sources.** Every site (`{kind: "url", url}`, http or https), pasted text (`{kind: "text",
     text}`, at most 200000 bytes) and file. A file the person attached to the message is already
     stored: send `{kind: "attachment", attachmentId}` with its id from the request's attachments
     (never re-upload it from `attachment_read`, which gives only extracted text). A long pasted text
     (all sources of one call stay under ~900 KiB) is better attached by the person as a file. More can be added later.
3. **Check for a task on the same layer** (a `layer` target): `long_task_list {status: ["queued", "preparing",
   "running", "waiting_input", "completed"], limit: 50}` (the default `["active"]` leaves completed tasks out; `active` and `all` go alone),
   and page with `offset` while a page comes back full. If one works on that layer, offer to add the sources to it instead of a second task: name the task
   and its cap (`capUsd`), and call `long_task_add_source` only after the person agrees, since new
   sources are more paid work without a new card.
4. **Prepare once**: `long_task_prepare {kind: "<id>", title (≤ 200 characters), target?, sources,
   params?}` (`params` at most 8 KiB, only the typed questions' ids).
   `title` names what the task is about in the person's language and words — the subject and its main
   source (a site or a file name) when there is one, e.g. «Обробка замовлень — shop.example» — never a
   product, project or code name of your own and never just the kind's title: the card is headed by the
   kind's title, and the `title` goes under it.
   One prepare per turn: the reply holds one card, and a second prepare replaces it. All sources of
   the request go into this one draft; a second subject is a second request after this one.
   `invalidParams` naming the kind, target, template or a `params.<id>` answer: the stand does not
   take it — read `long_task_kinds` again and ask (`params.<id>: required` — that question is
   unanswered: ask it). `notAvailable`: the kind's questions cannot be read right now (its agent is
   starting); prepare again in a moment with the same `params` — never drop the answers to get past
   it; still refused after a couple of tries, tell the person to try again later. A refusal saying
   the draft does not hold the answers sent means this Simulator does not take a function's answers
   yet: tell the person not to confirm that card, and prepare again without `params` only if they
   agree to the kind's defaults.
5. **Hand over.** Say what will happen (the kind's title, the draft's `target`), the estimate and the
   cap, and ask for the click, e.g. «<назва виду> · 2 джерела · ≈ 40 хв · ≈ $8, стеля $15. Натисніть
   «Підтвердити» в картці, щоб запустити.» When `estimate.rough` is true, call it a rough estimate. What the work covers is
   `estimate.entities`, the kind's own counts (no fixed fields): each `{kind, label?, total,
   matched}` — what the sources hold by kind (call it by `label`, else by `kind`), in all and how
   many fit the target; name the few that matter, e.g. «у джерелах 18 акторів, 15 лягають у шар».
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

**Launched from the UI.** The person can also start a function directly from the AI menu of the
interface, without you: the console dialog then already holds their request (the kind, their answers,
sources and target) and a draft card from the AI Assistant, with an estimate and Confirm. Do not
prepare another draft for it. Help with that card: explain what the kind will do (its `intro`,
`description`), what the answers and the target mean, the estimate and the cap; if the person wants
something changed (another branch, more sources, another layer), prepare a new draft with the
changed `params`, sources or target — a new card in your reply — and ask them to confirm that one,
not the earlier card (an unconfirmed card simply expires). The task's `params` (in `long_task_get` /
`long_task_list`) are the answers it was started with.

Never say the task is started, running or queued after `long_task_prepare`: it is a draft until
the person confirms. If they ask you to start it, tell them only they can, with Confirm in the card.
`accessDenied` saying a long task is prepared only by an AI Console turn means the request did not
come from the AI Console: say long tasks start there. Any other `accessDenied`: relay its message (it may be the layer or
this turn's run, not only the layer). `notConfigured`: long tasks are not set up on this
stand (`methodNotFound`: an older sim-api without them); say so and offer what fits in a turn.
Every `long_task_*` tool answers `notConfigured` there.

## Afterwards

- **"How is the task going?"** («як там задача?») → `long_task_list {status: ["all"]}` (or `long_task_get {taskId}`
  when known); a task the person just confirmed shows up there:
  report `status`, `stage`, `percent`, sources done, `usage.costUsd` of `capUsd` (and, when it
  matters, the answers it started with, `params`, by their questions' words). A draft the
  person never confirmed is not in the list. `waiting_input`: show the agent's `question` and pass
  the person's answer with `long_task_message`. `completed`: summarise `report`; it wakes again for
  a new source. `failed`: give `error`. The task's own thread is `taskActorId` (`build_link`).
  A task that opened a pull request lists it in `result.links` (`kind: pull_request`, `url`): give
  the person the link. The task writes code only through the platform's own git tool, into the
  repository the person named, with the token they typed on the card.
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
