# Event lists and the actors a list opens

`EventsList.rowStyle`, `detailTabs` (on `EventsList` and `ActorList`) and the `events` tab kind.
The components reference cuts their lines short; this is what the lines leave out.

## Row colours: `EventsList.rowStyle`

`eventActor` is the row's event, `cardActor` the actor shown as its card. Colours: `violet`,
`blue`, `sky`, `emerald`, `lime`, `amber`, `orange`, `red`, `rose`, `slate`. The rule replaces
the event's own colour: a row it does not match is plain.

`<field>` below is the field's `id` in that actor's template (`form_get`), or
`__form__<formId>:<fieldId>` for a field of another template of the same tree. `<value>` is an
option's stored value, not its title.

**One field**: `{"colorBy": "cardActor.data.<field>", "colors": {"<value>": "orange"}}`. Prefer
it: it reads a select, radio, text or number however it was stored. The path takes the id as it
is, no `$` and no backticks, and never ends in `.value`; of a multi-select only the first choice
is read. A checkbox is `true` from the actor's own form and a list of option values from a Smart
Form's submit, so give both keys: `"colors": {"true": "red", "<value>": "red"}`. One never ticked
may have no value at all.

**A condition**: `{"color": "<condition> ? 'orange'"}`, JSONata over `$eventActor` and
`$cardActor`; it wins over `colorBy`. Write it **without** `{{ }}`: in braces the page saves and
there is no rule, because braces are computed once for the page, where there is no row. Put the
id in backticks: without them an id with `:`, a space or a leading digit is an error, and one
with `-` is read as a subtraction, often with no error at all.

The actor's own form and a Smart Form's submit store some fields differently, so test both:

- A choice is `[{value, title}]` or the bare value:
  ``'high' in [$cardActor.data.`<field>`, $cardActor.data.`<field>`.value]``
- A checkbox is `true` or a list of option values:
  ``$cardActor.data.`<field>` = true or '<value>' in $cardActor.data.`<field>` ``
- A number may be text, and a cleared one is `""`, on which `$number` fails:
  ``$cardActor.data.`<field>` != '' and $cardActor.data.`<field>` != null and $number($cardActor.data.`<field>`) > 1000``

**Rows without a card.** Under a rule over the card, an event without a card, or with one the
viewer may not see, stays plain unless the condition holds without it (an else colour,
`$not(…)`): then guard it, `$cardActor ? (<condition> ? 'emerald' : 'red')`.

The chat list and the calendar are not painted. A rule that fails colours nothing and says why
only in the browser console. When rows stay plain, recheck the backticks, the field id and the
stored values (`actor_get`) first.

## Tabs of the actor a list opens: `detailTabs`

`detailTabs` replaces the standard tabs after Details, it does not add to them: to add one, list
every tab to keep. The standard set with `events` added (the events linked to the actor: a row
opens its event, a new event is linked to the actor):

```json
{"detailTabs": [
  {"id": "agenda", "kind": "agenda", "title": "Agenda"},
  {"id": "meeting", "kind": "meeting", "title": "Meeting"},
  {"id": "forms", "kind": "forms", "title": "Forms"},
  {"id": "events", "kind": "events", "title": "Events"},
  {"id": "attachments", "kind": "attachments", "title": "Attachments"},
  {"id": "accounts", "kind": "accounts", "title": "Accounts"},
  {"id": "graph", "kind": "graph", "title": "Graph"}
]}
```

Leave a tab out only when the user wants it gone; on `EventsList`, a list without `meeting` also
takes Join off the rows and call cards. A kind that does not fit the opened actor is not shown.
`[]` leaves Details; beside the list (`panel`) the actor's own Shared and Linked actors tabs stay
either way. The chat list (`variant: "compact"`) ignores `detailTabs`.

An entry is `{id, kind, title}` only: `props` and the `custom` kind belong to `ActorView.tabs`,
which takes `events` too. `title` is required and not translated for you: on a page with several
languages write `{{ $locale.<key> }}`. Ids are unique and never `details`, `context`, `access` or
`relations`; a repeated or taken id saves, and the opened actor then shows an error instead.
