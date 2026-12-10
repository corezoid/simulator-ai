---
name: simulator-ai-chat
description: "Simulator messages, chats and a person's AI Console: write to a user, open a 1:1 or group chat, open N's AI Console. Triggers: \"send N a message\", \"open a chat with\", \"напиши користувачу\"."
---

Use the installed `simulator-ai` catalog (profile `console`). A chat is an actor of the Events
system template with `data.chatType` `p2p` or `group`; its participants are the actor's access
rules; its messages are `comment` reactions. `chat_open` finds or creates the chat; the message
is `reaction_create` in it.

## Message user N

1. **Resolve N.** `users_search {query: "N"}` → N's `id`. Several matches: ask which one.
2. **Open the chat.** `chat_open {type: "p2p", userIds: [<N>], selfUserId: <you>}`. You are the
   user the run's credential names; `selfUserId`, the userId the request names ("userId … — the
   user you act for"), is checked against it and is needed where the credential cannot tell (an API
   key, or a member without the viewUsers permission: a reused chat must then hold its rule). It reuses the 1:1
   chat of exactly the two of you, as the web UI does (`ref` `p2pConversation_<min id>_<max id>`),
   else creates it titled `<nick>:p2p:<nick>` and shares it with N (view, modify, remove; N is
   notified): at once when the credential names you, otherwise only after the new chat's creator
   proved to be `selfUserId` (a chat made under a wrong id is removed again, and nobody hears of
   it). You own a chat you create: do not add yourself.
3. **Post the message.** `reaction_create {rootActorId: <chatId>, type: "comment",
   description: "<the text>"}`. A message notifies N: confirm the text with the user first
   when it speaks for them.

Read the conversation back with `reactions_list {rootActorId: <chat id>, view: "flat",
orderValue: "ASC"}`; `readTime` is when the other side last read it.

## Variations

- **Group chat:** `chat_open {type: "group", title, userIds: [...]}` always creates a new one
  (the UI does not reuse group chats) and shares it with every participant.
- **Reply in a thread:** `parentId` of the reaction replied to.
- **A file in a message:** `attachment_upload` first, then `attachmentIds: [id]` in
  `reaction_create` (see `simulator-ai-attachments`).
- **Quietly:** `notify: false` on `reaction_create`.

**Chat refusals** (do not retry them): creating a chat needs the workspace permission
`actors:management` (an API key: scope `actors.management`), else `accessDenied`. A 1:1 chat holds
exactly two people, the owner and the peer, both with `view`. A group as the peer, a third person,
or taking the peer out (`remove`, all-false privileges, a grant without `view`) fails with
`notAllowed`; so does `actor_update` that changes the chat's `data.chatType` away from `p2p` or makes
an actor with more than two people a `p2p` chat. A chat that already has more people can only shrink,
down to two. The same rule applies when an access request for a third person is confirmed or an
invite is accepted, and a Graph or Layer share does not cascade into direct chats. For more people
open a group chat; sharing rules are in `simulator-ai-access`.
The system and an API key are exempt from the two-people rule on a share (a process builds case
chats that way), so add nobody to a person's direct chat unless asked; the `chatType` rule and the
permission are not waived for a key.

Participants are access rules, never `data` fields. An Events actor without `chatType` is an
event or a task (`simulator-ai-tasks`), not a chat.

## Talk to a person in their AI Console

`ai_console_command` (profile `console-full`) brings a person's AI Console up on one page — a
layer (the Graph Editor's console) or a Smart Form (its main menu's console) — and closes it. It is
for an agent or a backend outside that console ("open the console for N on this layer and ask them
to confirm"); a run inside the person's own console does not need it.

1. **Resolve the person and the page.** N's `id` from `users_search`; the page is the layer or
   Smart Form actor id. Without `userId` the person is you; with an API key `userId` is required
   (an API key has no console of its own).
2. **Open.** `ai_console_command {parentActorId: <page>, command: "open", userId: <N>}` →
   `{commandId, dialogId, openTabs, pending}`. `dialogId` is the person's own dialog under the
   page, the one their console shows. Calling `open` again while that dialog is open returns the
   same `dialogId` and never makes a second console: repeat it freely, e.g. before every message.
3. **Write into it.** `reaction_create {rootActorId: <dialogId>, type: "comment", description:
   "<text>"}`; a Smart Form in the console is `appId` (+ `appSettings`) on the reaction. You are
   given view on the dialog for this, nothing more; the dialog stays the person's. A message
   speaks to them: confirm a text that speaks for the user first.
4. **Read the answers.** `reactions_list {rootActorId: <dialogId>, view: "flat", orderValue:
   "ASC", includeAiDialogs: true}` (a dialog's thread is hidden without it).
5. **Close** when done: `ai_console_command {parentActorId, command: "close", userId}`.

**Pending.** For a layer `openTabs` counts the person's tabs that show it now. `0` means the
open is `pending`: their console opens when they open the layer, as long as the dialog lasts
(a later `close` takes it back). Tell the user so ("N will see it when they open the layer"),
not "done". A Smart Form reports no tabs (`openTabs` absent): only tabs open at that moment get
the command. Only the person's tabs that show the page react; their other pages do not.

**Whose console.** Someone else's console (`userId` not you) is driven only with an API key (an
external agent, a Corezoid process, a Smart Form's backend) or by the workspace owner: an open
shares the person's own conversation with the AI with you. Signed in as a regular member you open
only your own console; for another person you get `accessDenied` — say so, and do not retry.

**Refusals** (do not retry them): you lack the page, or drive another person's console without
the right above (`accessDenied`); `userId` is unknown, not a person, not an active member or cannot
open the page — one `accessDenied` for all of these, which tells nothing more about the id; an API
key without `userId` (`invalidParams`); the page is neither a layer nor a Smart Form
(`invalidParams`); the workspace has the AI Console off (`notAvailable`).
