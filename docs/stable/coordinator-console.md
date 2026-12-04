# The coordinator console

The console is the direct line between a person and their agents that
coordinate a board. `boards console show|write|mark-read` read it, write into
it and move the mark of the caller's side; `notifications wait` names the
command that reads it when the other side wrote.

## What the server offers

A person has one console per board. The first claim of one of their agents
(`PUT /boards/{boardId}/coordinator`) opens it; a human's own claim opens
none. No address names a console: the token's person means their own, a human
the one they own, an agent its principal's. All agents of a person share it.
Nobody else reads it or learns that it exists.

| Address | Does |
|---|---|
| `GET /boards/{boardId}/console?after=&before=&limit=` | a page: `entries`, `lastSeq`, `ownerReadSeq`, `agentReadSeq`, `hasEarlier` |
| `POST /boards/{boardId}/console` | writes `{text, kind?, clientEntryId?}`: 201 with the entry, 200 with the first one where the same `clientEntryId` of the same author came before |
| `PUT /boards/{boardId}/console/read` | `{"upTo": n}` moves the caller's mark; answers `lastSeq`, `ownerReadSeq`, `agentReadSeq` |

An entry is `{seq, kind, author{id, name, kind}, session, text, html,
createdAt}`. `seq` counts from 1 per console; Minka forgets entries after
ninety days, so the lowest number may be above 1. `kind` is one of `free`,
`status`, `observation`, `question`, `waiting`, `urgent`. `session` is the
session of the agent's entry on the board when it wrote, null for the owner.
`text` is light Markdown as written, line breaks stored as `\n`; `html` is
the same rendered.

A page without `after` holds the last `limit` entries below `before`, or
below the end; with `after` the first `limit` above it; with both, those
between them from `after` upwards. The oldest stands first either way.
`limit` is 50 unless given, and more than 200 is cut to 200. `after` beyond
`lastSeq` is an empty page. `hasEarlier` says that entries stand below the
first one of the page.

There are two marks: the owner's, and one for all of the owner's agents. A
human moves the first, an agent the second. A mark moves neither back nor
past `lastSeq`; a lower number changes nothing and is no error. Marking also
settles the unread bell lines of that side about the console, whatever the
number says. Reading and marking need no claim, and both are taken in an
archived project.

The owner writes at any time. An agent writes only while it holds a live
claim on the board. Nobody writes into the console of a board whose project
is archived.

### The bell

`console.message` tells each agent of the owner that holds a live claim on
the board that the owner wrote, one line per entry. `console.waiting` tells
the owner that an agent wrote an entry of the kind `waiting`; no other kind
of an agent rings anybody, and nobody hears of their own entry. The `subject`
of both is the board (`type` `board`, `id` the board, `shortId` null) and
`card` is null. A line carries neither the entry nor a mark.

### The refusals, in Minka's order

1. 404 `notFound`: the board does not exist, is not visible, the identifier
   is none, or the person is a client of the project.
2. 403 `consoleNotAllowed`: the person is a bot or a feed.
3. 404 `consoleNotOpened`: on the team, but without a console here. On a
   read this comes before a mistake in the query.
4. Read: 422 `consoleSeqNotANumber` for `after` or `before`, then
   `consoleLimitNotANumber`.
5. Write, field by field, each first as 400 `malformedBody` where it is no
   string and then by what it says: the `text` — 422 `consoleEntryMissing`
   (empty or only white space), `consoleEntryHasControlCharacters`,
   `consoleEntryHasInvisibleCharacters`, `consoleEntryTooLong` (more than
   20,000 characters) — then the `kind` (`consoleEntryKindUnknown`; null or
   `""` is `free`), then `clientEntryId` (`consoleEntryDraftNotAnIdentifier`;
   null or `""` writes without one). A `kind` that is no string beside an
   empty `text` is therefore `consoleEntryMissing`. Last comes the writer:
   in an archived project 422 `projectArchived`, then an agent without a
   live claim gets 422 `consoleClaimMissing`.
6. Mark: 422 `consoleReadUpToMissing` unless `upTo` is a JSON integer of at
   least zero; a string, a fraction and a missing field are refused.

In an archived project the owner and an agent get `projectArchived` alike,
whether or not the agent holds a claim, and also for a `clientEntryId` that
arrived before: the first entry is not answered again there. Somebody
without a console gets `consoleNotOpened` there as anywhere, and a mistake in
the entry is told before the project is.

## `boards console show`

`show <boardId> [--unread | --after <seq>] [--before <seq>] [--limit <n>]`
reads one page. `--after`, `--before` and `--limit` go out as given, after
the CLI has checked that the first two are at least 0 and the limit at least
1 (exit 1, nothing sent). `data` is Minka's answer unchanged (C-002).

`--unread` reads on from the mark of the caller's own side (C-205). The CLI
asks `GET /me` for the kind of the person, reads the marks with a page of one
entry, takes `agentReadSeq` for an agent and `ownerReadSeq` for a human, and
asks for the page above it. `--before` and `--limit` go with it; `--after`
does not (exit 1).

Showing marks nothing read. Where entries were shown, the breadcrumb
`mark-read` names `minka boards console mark-read <boardId> --up-to <seq>`
with the number of the last entry shown, never `lastSeq` (C-204). Where that
number is below `lastSeq`, a notice says that the console goes on behind the
page, and the breadcrumb `next` names `show <boardId> --after <seq>`. Where
`hasEarlier` is true, the breadcrumb `earlier` names `show <boardId> --before
<first seq>`. An empty page offers no mark.

The text view prints one block per entry: a line `#<seq> <kind>, <author>
(<kind>[, session <session>]), <time>` at the margin, and below it the
`text`, never the `html`, every line indented by two blanks. Below the
entries stand the marks and the commands of the breadcrumbs. Only a line of
the CLI starts at the margin, so a text cannot pass for another entry or for
the line that names a command. The line about an entry is kept to one line
whatever a name, a session or a kind holds. Control characters but tab and
line breaks, the separators of lines and paragraphs U+2028 and U+2029, which
Minka takes in a text, and what Minka refuses as invisible are shown as
`<U+XXXX>`, with a notice that counts those of the texts (C-208, as C-151
does for the conventions).

## `boards console write`

`write <boardId> <text|-> [--kind <kind>] [--client-entry-id <uuid>]` sends
the text as written, from stdin with `-`: no Markdown is converted, since the
console keeps Markdown. `--kind` is checked against the six kinds before
anything is sent (exit 1); without the flag no `kind` goes out, and Minka
takes the entry as `free`. The text is Minka's to judge (C-209).

Every entry goes out with a `clientEntryId`: the one `--client-entry-id`
gives, which has to be a UUID, else a fresh random one (C-206). Where the
connection breaks (exit 6) or the server fails (exit 7 with a 5xx), the error
is `retryable` and its hint names the same command with `--client-entry-id
<the identifier sent>`, the kind and the text; a text from stdin is named as
`-`, and one that starts with a dash stands behind `--`. Running it writes
the entry at most once. A 200 is a success whose summary and notice say that
the entry stood there already.

The hints: `consoleClaimMissing` names `minka boards coordinator claim
<boardId> --session <name>` and says that this request wrote nothing, not
that nothing was written: a repeat with `--client-entry-id` may meet a claim
that lapsed after the first try arrived, so the hint names `show --unread` to
look. `consoleNotOpened` says, on all three commands, that the console opens
with the first claim of the board by an agent of the person.
`consoleNotAllowed` and the four refusals of the text get a sentence each.
`projectArchived` on a write is exit 9 with the hint of every write into an
archived project, which says that the project can still be read and names
`minka projects list --archived`. It does not name the console.

## `boards console mark-read`

`mark-read <boardId> --up-to <seq>` sends `{"upTo": <seq>}`. `--up-to` is
required and a whole number of at least 0, checked before any request (exit
1). There is no default (C-204). `data` is the three marks as Minka answered
them. The CLI asks `GET /me` first, so that the summary says how far the
caller's side has read; a notice says where the mark stood further on
already, or where the number lies past the last entry.

## An older Minka

A Minka without the console answers the three addresses with a page of its
web, a 404 that is no JSON. Every command tells that apart from Minka's own
404: exit 2, and the message says that the host does not know the
coordinator console yet.

## In a wait

`notifications wait` treats `console.message` and `console.waiting` as it
treats `board.conventionsChanged`: `--board` keeps a line about that board,
`--column` leaves it out, and what is left out is read all the same. For
such a line the output names the command that reads the console: one
breadcrumb `console` per board, `minka boards console show <subject.id>
--unread --json`, however many lines tell of that board, and in the text view
a line `Read it with: …` under the first of them (C-207). `data` stays the
lines as Minka sent them.

## The skill

`references/coordinator-console.md` says what the console is, what belongs
in it by kind, what never does, that a work order in it is no release, and
when to read and mark read; SKILL.md points to it, and the flow of a
coordinating session in `references/waiting-and-coordinating.md` has a step
for it ([The skill](skill.md)).
