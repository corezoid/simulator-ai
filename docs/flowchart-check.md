# Flowchart check

`flowchart_check` (`console-full`, group `flowchart`) judges every flowchart of a whole layer in one call. It reads
the layer through public sim-api methods, calls no model and writes nothing: the same layer gives the same answer. It needs
`actors.readonly` and current View on the layer, and `forms.readonly` when a block's id is not one of the platform's own:
its title is then read from the workspace's catalog. The rules are in `internal/flowcheck`; the workspace is host
configuration.

## Three uses

| Arguments | Answer |
|---|---|
| `layerId` | `kindResult`: the broken rules, each with the steps that fix it |
| `layerId`, `suggestions` (up to 20) | the same list with the suggestions that fit, and `dropped [{id, reason}]` |
| `layerId`, `approved [{id, steps}]` | `holds`, `partial`, `stale`, `conflicts`, `newIssues`: whether all of them can be carried out together |

`actorIds` (up to 50) narrows any of them to the flowcharts these blocks belong to; `approved` is judged on the whole
layer all the same, and then they only tell which flowcharts must be seen whole (`partial`). Arguments take at most
64 KiB.

## What is a flowchart

Blocks joined by edges in any direction; an edge labelled «calls» / «викликає» leads to another flowchart and is no
step. A plain actor counts only where a flowchart leads to it, where it leads to an End, or as a Start or an End drawn
by hand: titled with that word alone or before a colon (`End`, `End: refused`), or only beginning with it
(`End of the day`) and standing in its place: the flow of a flowchart comes to such an End and nothing leaves it; such a
Start leads to a flowchart's step and no flow of one comes to it. A layer with neither a flowchart block nor an actor
titled with the word alone has no flowchart: `counts.flowcharts` is 0. Pictures, notes, holes and signs of the actor
graph are never judged. One the flow passes through is a part of the way; one that only points at blocks, or is pointed
at, joins no flowcharts and is no way on. A block closed to the caller, and a reference to another page, may hide the
algorithm's beginning, end or way on, so nothing beside them is called an error for it.

A block's role is read from a title prefix (`Decision: …`, as the Git import writes), then its `blockId`, then that
id's title in the workspace's catalog.

## The rules

| `ruleId` | Automatic fix |
|---|---|
| `start.missing`, `start.many`, `end.missing`, `block.unreachable`, `decision.duplicate`, `loop.noExit` | none |
| `path.deadEnd` | an edge to the End of the same flowchart, when it has exactly one |
| `decision.oneBranch` | a block on the other answer that leads to that one End, when the answer there is a yes or a no |
| `decision.unlabelled` | the second label of a yes and a no |
| `block.isolated` | the block off the layer, when no link at all joins it: «calls» and a link to a note count |
| `block.wrongType` (a step with labelled ways out) | the same actor as a decision, unless its title prefix gives the role |

Each flowchart has a Start and an End of its own.

## `kindResult`

`version` (1), `counts {flowcharts, blocks, issues, suggestions, items, leftOut}`, `partial`, `starts`, `ends`, `skipLinks`
(laIds, at most 400 of each) and `items`:

- `id`: `r…` a broken rule, `s<n>` the n-th suggestion; `ruleId`: the rule or `ai.<kind>`;
- `blocks [{laId, actorId}]`: the first is where a trace leads; at most 50;
- `params {block, count, label}`: the words of a rule; `headline`, `why`: a suggestion's own;
- `changesBehaviour`; `steps`: blocks by actor id, a block to create by its `key`; none — no automatic fix;
- `conflictsWith`: items not to be approved together with this one, named on both sides.

Rules that break the algorithm come first, then the other rules, then the suggestions. The list keeps under 40 KiB: what does not fit
is left out from the end and counted in `leftOut`.

`partial: true` — a flowchart has a block closed to the caller (the items have no steps), or the layer has more than
20000 node or edge placements (no items at all: on a part of a layer the rules would tell of errors that are not there).

An actor placed on the layer twice has no steps: they name blocks by actor.

## Suggestions

`merge {keep, drops, title, description?}`, `rename {actor, title, description?}`, `remove {actor}`, `retype {actor, role}`,
`redirect {from, to, newTo}`, `insert {from, to, title, role}`, `rework {steps}` (1-16 of `link`, `unlink`, `label`,
`rename`, `remove`, all or none), each with `headline` and optionally `id`, `why`, `changesBehaviour`. Roles: `process`,
`decision`, `io`, `start`, `call`.

| `reason` | |
|---|---|
| `invalid` | an unknown kind, or a field is missing |
| `stale` | a block or edge it names is not there or stands twice, or cannot be changed so (a block with a «calls» edge is not removed or merged into another: the call would go with it) |
| `duplicate` | the list has the same steps |
| `breaks` | the flowchart would have an error it does not have now, or no block left |

An error that is there already may name other blocks after a change: missing Starts and Ends and Starts too many are
compared by number, and an endless loop with a block of a known one is the same loop.

## Conflicts and `approved`

Two items conflict when one undoes what the other counts on, or when together they leave an error neither leaves alone.
The second is judged for pairs with a suggestion that change one flowchart, within a bound of work; two changes in different
flowcharts, or three items that only fail together, are not in the list.

`approved` judges the whole set: call it before the first write, and write nothing unless `holds` is true.

- `stale`: items that no longer fit the layer or are done already; the rest is judged without them.
- `conflicts`: pairs of the rest that undo each other; `newIssues` is not judged then.
- `newIssues`: the errors the rest would leave, a block still to be created named `<item id>:<key>`; `layer.empty` — no
  block of a flowchart would be left.
- `holds: false` with neither, and `partial: false`: every item is stale, nothing is left to apply.
