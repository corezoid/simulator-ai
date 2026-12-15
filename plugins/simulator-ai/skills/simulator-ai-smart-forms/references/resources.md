# The `resources` file and `$resources`

A CDU v2 Smart Form lists what it uses from outside itself in one file: `resources`, a root file
(next to the root `viewModel`, `locale`, `theme`) of type `application/json`. It is optional: no
tool creates it by default. A CDU v1 form cannot have one (`notAllowed`).

## Shape

```json
{
  "accounts": "structure",
  "members": [
    {"key": "deal", "role": "accountTemplate", "ref": "crm.deal", "res": {"type": "form", "value": 4412}},
    {"key": "dealStage", "role": "actors", "ref": "crm.deal-stage", "res": {"type": "form", "value": 4413},
     "include": "actors", "onInstall": "reuse"},
    {"key": "pipeline", "role": "actors", "ref": "crm.pipeline", "res": {"type": "actor", "value": "9c1e…"}},
    {"key": "billing", "role": "actors", "ref": "crm.billing", "res": {"type": "actor", "value": "a319…"}}
  ]
}
```

| Field | Rules |
| --- | --- |
| `members` | Required (may be empty), at most 200, in the author's display order. |
| `members[].key` | `^[A-Za-z_][A-Za-z0-9_]{0,63}$` (no hyphen: JSONata reads `-` as minus); unique. |
| `members[].role` | `accountTemplate`: an account template (`res.type: "form"`). `actors`: a template's actors (`res.type: "form"`, reference data) or one actor (`res.type: "actor"`; no `include`/`actorRefs`): a graph, another CDU v2 Smart Form or any other actor, never the form itself. What a single actor is follows its template (an actor of the Graphs template travels with its layers; one of the Scripts template is a nested Smart Form), never the role; check reports it as `kind`. |
| `members[].ref` | The ref the entity carries (1–255, no control characters); unique per `res.type`. Install, recreate and the resolver find the entity again by it. |
| `members[].res` | `{"type": "form", "value": <template id, a JSON number>}` or `{"type": "actor", "value": "<lowercase uuid, a JSON string>"}`; unique. |
| `members[].include` | Form members only: `schema` (default, the template alone), `actors` (with all its actors, bounded) or `selected` (with `actorRefs`, 1–1000 refs). |
| `members[].onInstall` | `reuse` (default) or `copy`: the strategy an install preselects when the target workspace already has this ref. |
| `accounts` | `structure` (default), `balances` or `transactions`: how much of the accounts travels in the release archive. |

The keys `filter`, `source` and `fileName` are refused anywhere in the file. A write is checked
like a page config: the error names the code (`invalidJson`, `notObject`, `forbiddenKey`,
`schema`, `duplicateKey`, `duplicateEntity`, `duplicateRef`, `selfReference`) and the JSON pointer.
Whether an entity still exists is not a write check: that is `smart_form_resources_check`.

The server stores the file **canonical**: keys sorted, compact, no trailing newline. Its
`sourceHash` is the canonical one, so after a write read the hash back before the next
`ifMatchHash`. The file cannot be deleted, renamed or moved out of the root: remove its members
instead. A release carries it; rolling back to a release without it removes it (no entity is touched).

## `$resources` in pages

A prop value that is exactly one expression reads a member:

| Path | Value |
| --- | --- |
| `{{ $resources.deal }}` | the member's id: a number for a template, a string for an actor |
| `{{ $resources.deal.ref }}` | its ref, straight from the file |
| `{{ $resources.pipeline.layers.<ref> }}` | the id of a layer of a member whose actor is a graph, by the layer's ref (`null` for any other actor) |
| `{{ $resources.deal.actors.<ref> }}` | the id of an actor of a template member, by its ref |

`<ref>` runs to the end of the expression, so a ref with dots needs no quoting; a ref with spaces
or braces cannot be addressed. Only the **whole** string is substituted: text around the
expression or a function of it (`{{ $string($resources.deal) }}`) is not, and check reports it as
`partialExpression`. An unknown key, a path that does not resolve or a path of the wrong kind
(`.layers` on a template) becomes `null`. A member is found by its id first, then by its ref, so a
page keeps working after the entity was recreated under a new id until the file is updated.
`page/render` (and so `smart_form_page_render`) substitutes them, and a page's Corezoid `/get` and
`/send` bodies get a `resources` object `{key: {id, ref, type, role}}` when the file has members.

## Tools (`console-full`)

- `smart_form_resources_check {actorId, env?, source?}`: each member's `status` (`ok`, `staleId`
  with `resolvedId`, `missing` with `recreatableFrom`, `noAccess`, `wrongKind`), `usedBy`, and what
  pages use that is no member (`unlisted`, `numericIds`) or does not resolve (`expressions`).
  `source` checks a draft without storing it.
- `smart_form_resources_resolve {actorId, paths?, env?, source?}`: the ids pages would get.
- `smart_form_resources_recreate {actorId, releaseId, keys}`: bring `missing` members back from a
  ready release archive (an import task; `task_get`). Then check reports them `staleId`: write
  each `resolvedId` into the file.
