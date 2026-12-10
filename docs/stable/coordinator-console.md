# The coordinator console

The console is the direct line between a person and their agents that
coordinate a board. `boards console show|write|mark-read` read it, write into
it and move the mark of the caller's side; `notifications wait` names the
command that reads it when the other side wrote; `boards console mirror`
writes the closing message of a Claude Code turn into it. The coordination
notes hang on it: `boards coordinator notes show|set|history` read and write
where the coordinator stands.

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
archived area.

The owner writes at any time. An agent writes only while it holds a live
claim on the board. Nobody writes into the console of a board whose area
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
   is none, or the person is a client of the area.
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
   in an archived area 422 `areaArchived`, then an agent without a
   live claim gets 422 `consoleClaimMissing`.
6. Mark: 422 `consoleReadUpToMissing` unless `upTo` is a JSON integer of at
   least zero; a string, a fraction and a missing field are refused.

In an archived area the owner and an agent get `areaArchived` alike,
whether or not the agent holds a claim, and also for a `clientEntryId` that
arrived before: the first entry is not answered again there. Somebody
without a console gets `consoleNotOpened` there as anywhere, and a mistake in
the entry is told before the area is.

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
`areaArchived` on a write is exit 9 with the hint of every write into an
archived area, which says that the area can still be read and names
`minka areas list --archived`. It does not name the console.

## `boards console mark-read`

`mark-read <boardId> --up-to <seq>` sends `{"upTo": <seq>}`. `--up-to` is
required and a whole number of at least 0, checked before any request (exit
1). There is no default (C-204). `data` is the three marks as Minka answered
them. The CLI asks `GET /me` first, so that the summary says how far the
caller's side has read; a notice says where the mark stood further on
already, or where the number lies past the last entry.

## `boards console mirror`

`mirror` writes what a Claude Code session said at the end of a turn into the
console of every coordinator the session claimed boards as, once each, as an
entry of the kind `status` (C-236).
It is a command for a hook, as `heartbeat` is one for the mod: the plugin of
`minka hooks install` runs it at the end of every turn of every session on
the machine ([Saying what you are working
on](at-work.md#the-mod-runs-the-mirror-at-the-end-of-a-turn)).

**The claim of an agent notes its session and its token (C-210).** A `boards
coordinator claim` that succeeded inside a Claude Code session, and whose
answer names the person as an `agent`, writes down which session made it: the
one `$CLAUDE_CODE_SESSION_ID` names, which is the `session_id` Claude Code
hands its hooks. The claim takes no flag for it, since its `--session` is the
name on the board. Beside the session the note keeps `name`, the name the claim gave
with `--session`, which `boards coordinator notes set` sends as the session of
a write, and `reader`, the digest of the token that the marks of read comments
are kept under, never the token. The
notes lie in `console-claims.json` beside the configuration, 0600, written
whole under the lock `console-claims.lock`, per account and board; the account
is the profile, or the host where no profile stands for it, as the cards of
`work start` are kept. A board has one note per account: the claim of another
session replaces it, and a claim from outside any Claude Code session and the
claim of a human or anybody else who is no agent remove it. `boards
coordinator release` removes the note of the board under whichever account of
this machine it stands: the account may go by a profile at the claim and by
the token of the environment at the release, and the ID of a board belongs to
one host. A claim that is noted says so in a `notice`,
with the command that switches the mirror off, unless it is switched off;
`data` stays Minka's answer. The claim of a human is not noted because the entry would
be the person's own word: it would ring their agents at the end of every turn,
and go on after the claim is gone, since the owner writes at any time. A claim
renewed by the session of the note with the same token keeps what was mirrored
for it. Notes that cannot be written are a `notice` of the claim or the
release, which succeed all the same.

A note stands for the token that claimed. Where the account of a note signs in
with a token of another digest — the profile was signed in anew, or another
profile took the name — nothing is mirrored, nothing is asked of Minka, and
the note is removed. A note is found under the name the profile had at the
claim: after `profiles rename` nothing is mirrored until the board is claimed
anew. Minka keeps a claim per person, not per machine or profile: where a
second machine or a second profile of the same agent claims the board, the
first keeps its note and goes on mirroring while that claim lives.

**What it reads.** The input of Claude Code's `Stop` hook on stdin, at most
8 MiB: `session_id`, `last_assistant_message`, `transcript_path`, `agent_id`
and `hook_event_name`. An input with an `agent_id` is a subagent's and mirrors
nothing, and so does one whose `hook_event_name` is given and is not `Stop`.
An input beyond the 8 MiB is none. The text is `last_assistant_message`,
also where that is empty: a turn that ended without a text mirrors nothing.
Only an input without the field leaves it to the last mebibyte of the file
`transcript_path` names: the `text` blocks of the last line of the type
`assistant` that has any, joined by line breaks, and nothing from before the
last line of the type `user`, a prompt or the result of a tool, nor from
before the last line of the assistant that holds a `tool_use`: what an earlier
turn said and a sentence on the way to a tool are not the closing message. Lines marked `isSidechain` are passed over. A path that
names no regular file is not opened.

**The order, cheapest first (C-211, C-212).** The setting `console.mirror`,
which is `true` unless `minka config set console.mirror false` switched it
off for the machine: off, nothing else happens, the input is not read and no
note is read or written, and a configuration that cannot be read counts as
off. Then the input, then the notes: a session no note names asks nothing of Minka, and a
machine without the file of the notes is told by one look at the directory.
Only then is a transcript read. A text that is the one mirrored last for the
session and coordinator is not sent again (C-215): the note keeps a SHA-256 of the
text as sent, written once Minka has taken the entry, so a text that did not
arrive is sent again at the end of the next turn that says nothing new. It
goes out with the `clientEntryId` of its first try, which the note keeps with
the digest of the text before anything is sent: a try that arrived and whose
answer was lost is then one entry, not two. Another text gets a fresh
identifier, and where the identifier cannot be written down nothing is sent.
After a turn that was passed over for a write of the session's own, the next
closing text is mirrored whatever it says: the digest is forgotten with the
mark.

**One voice per turn (C-217, C-236).** A `boards console write` that
succeeded, with 201 or with 200 for an entry that stood there already, marks
the note of the board where it ran inside the Claude Code session the note
names and with the token the note names; a `coordinators console write` marks
every note of that account and session whose name is the `session` of the
entry Minka answers, the coordinator's name. Any other write marks nothing,
and a mark that cannot be written is a `notice` of the write. At the end of a
turn the mirror takes the marks away and mirrors nothing into the console of
a coordinator one of whose boards is marked, with or without a closing text,
and says so in the `reason` of each of its boards. The turn after it is
mirrored again. The mark is per coordinator: a session that claimed boards
under two names and wrote into one coordinator's console mirrors into the
other's. The mirror's own request sets no mark. The
mark goes with every run of the mirror that reaches the note of the session;
a turn a person interrupted ends without such a run, so a write in it keeps
the next turn quiet instead.

**What is sent (C-214).** `{text, kind: "status", clientEntryId}`, through
the request of `boards console write`, with the token of the account that
claimed, whatever the environment of the hook names. Before that the text is made one Minka takes: `\r\n` and `\r` become `\n`; control
characters other than tab and line break, format characters other than the
two joiners, and the supplement variation selectors are taken out; of a run
of joiners or of variation selectors the first stays. A text of more than
20,000 characters, counted as Minka counts them, is cut to 19,999 and ends in
`…`. What is left when only white space remains is no text, and nothing is
sent.

**Once per coordinator (C-236).** A coordinator is an account under the name
of its claims (minka E-623), and it holds one console across its boards: the
notes of a session are grouped by account and `name`, and each group is one
write, a note without a name one of its own. The text goes in through
`POST /boards/{boardId}/console` of the group's first board, ordered by ID,
which Minka files into the board's console and the coordinator's stream as one
entry referring to that board; that route needs no coordinator ID, which the
notes do not keep. A board that refuses for certain, by its token, by a
refusal of Minka, a 4xx with a body such as `consoleClaimMissing`, or before
anything was sent, passes the text to the next board, and a stale note is
taken out as C-218 says; only a write whose outcome is unknown, a transport
error, a timeout, an answer without a body or any 5xx, ends the try, since
Minka may answer 500 after it took the text, and since another board's note
would send the text under another `clientEntryId`. Once the text is in, its digest is written to every note of
the group, so the same text is not sent again through whichever board comes
first next time; the other boards say in their `reason` through which board
it went, and the summary counts coordinators.

**It never fails (C-213).** `mirror` exits 0 whatever it meets and prints
nothing, on either stream, unless it is asked with `--json`, `--quiet` or on
a terminal: Claude Code reads the standard output of a `Stop` hook as the
hook's answer, and an envelope there would be read as one that fails its
schema; an exit code of 2 would keep the session from ending its turn. What
holds is this: run as the hook runs it, `<minka> boards console mirror`, the
command returns none of the CLI's exit codes; an argument too many or an
unknown flag behind its name exits 0 without a word, for whoever asks as
well; a panic inside minka is caught where the turn is mirrored and around
the whole command; and the signals it can catch, interrupt, termination and
quit, end it with exit 0 and without a word. A flag minka does not know in
front of the name of the command is refused as on any command, and a fault
the Go runtime does not let a program catch, or a signal that cannot be
caught, ends the process as it ends any. One deadline of ten seconds stands over all of it — reading
the input, the notes, a transcript and the requests. A request is ended at
the deadline; a read that hangs, such as an input nobody closes, is left
behind, and the command exits at most half a second after the deadline.
Asked, `data` is `{mirrored, reason, session, cut, removedCharacters,
boards}`, each board `{boardId, account, coordinator, mirrored, seq, reason,
noteRemoved}`, `coordinator` the name of the note or `null`; `reason` carries the message and the code of a refusal, never
a token.

**A note with nothing behind it goes (C-218).** `consoleNotOpened` and
Minka's own 404 on the board remove the note, where it still names the
session, so the session stops asking, and so does a token of another digest
than the one that claimed. `consoleClaimMissing` keeps it, since the next
wait renews the claim; so do `areaArchived`, a 401, a 5xx, a broken
connection, an account nobody is signed in with, and a 404 that is not
Minka's, which says nothing about the board.

## The coordination notes

The notes are one text per console: where the coordinator of the board
stands, rewritten whole. One session hands over to the next with them. What
belongs to one card stays on [the back of that card](card-back.md).

Everything here was read in Minka's code — `CoordinatorConsoleApiController`,
`DbalCoordinatorNotesRepository`, `CoordinatorNotesQueryService`,
`CoordinatorNotesResource`, `CoordinatorNotes`, `BoardCoordinators`,
`BoardCoordinatorApiController` — and in `ApiCoordinatorNotesTest`, E-563.

| Address | Does |
|---|---|
| `GET /boards/{boardId}/coordinator/notes` | the notes in force: `{body, updatedAt, updatedBy{id, name, kind}, session}`; before the first version `body` is `""` and the other three are null |
| `PUT /boards/{boardId}/coordinator/notes` | writes `{body, expectedUpdatedAt, session, allowEmpty?}`: 200 with the notes as they stand after it |
| `GET /boards/{boardId}/coordinator/notes/history` | `{versions: [...]}`, the newest first, each in the shape of the first address; the last 20 are kept |

Whoever reads the console reads the notes, an agent without a claim and in an
archived area as well. Only an agent writes, and only from the session
that holds the board: the `session` of the write has to be the name of the
agent's own live claim. `session` of a version is the name its writer sent.
The `body` is stored as sent, light Markdown that is never parsed and not
trimmed; only its line breaks become `\n`. Writing rings no bell.

A write names the version it replaces: `expectedUpdatedAt` is the `updatedAt`
as read, or null before the first version, and the field has to be there. A
text that is the one in force writes no version and is no conflict, whatever
was expected, and that holds for an empty text before the first version too.

The claim (`PUT /boards/{boardId}/coordinator`) answers `notes`: `{updatedAt,
updatedBy, session}` of the newest version of the claimant's console, without
the text, or null before the first version and for somebody without a
console. Where the person's entry on the board named another session before
the claim, whether or not it still held, the claimant's console gets an
entry of the kind `status` by the claimant, "Session B takes over from A." in
the owner's language: an agent's entry under the session that claims, a
human's as the owner's entry in the console they own, with `session` null,
which rings their agents that hold the board as any entry of the owner does.
A renewal writes none, and neither does the takeover of a human who has no
console on the board.

### The refusals of a write, in Minka's order

1. The board and the console, as [above](#the-refusals-in-minkas-order):
   `notFound`, `consoleNotAllowed`, `consoleNotOpened`. A read ends here.
2. 403 `coordinatorNotesNotAllowed`: the person is no agent. This comes
   before the body is read.
3. The `body`: 400 `malformedBody` where it is no string, 422
   `coordinatorNotesMissing` where it is absent or null, then
   `coordinatorNotesHasControlCharacters`,
   `coordinatorNotesHasInvisibleCharacters`, `coordinatorNotesTooLong` (more
   than 100,000 characters, `\r\n` counted as one).
4. 422 `coordinatorNotesExpectationMissing` where the body does not name
   `expectedUpdatedAt`; 400 `malformedBody` where it is neither null nor a
   point in time.
5. 422 `coordinatorNotesEmpty` for a `body` of `""` without `"allowEmpty":
   true`. `allowEmpty` is read only for an empty text, where anything but a
   boolean or null is 400 `malformedBody`.
6. 400 `malformedBody` where `session` is no string.
7. 422 `areaArchived`, then 422 `coordinatorNotesClaimMissing`: the agent
   holds no live claim, sent no `session`, or sent another than the one of
   its claim, as a session another one took over from does.
8. The text in force: 200, nothing written.
9. 409 `coordinatorNotesChanged` with `{"error": …, "notes": {…}}`, the
   notes as they stand: the newest version is not the expected one.

### `boards coordinator notes show`

`show <boardId>` hands over Minka's answer unchanged (C-002). The text view
prints the `body` alone on standard output and, on standard error, who wrote
it, when and from which session, with the `--expect` that writes over it, as
`cards notes show` does; before the first version that is `--expect none`.
The breadcrumb `set` names `minka boards coordinator notes set <boardId> -
--expect <updatedAt|none>`, and `history` the versions; `section` and
`outline` name the way for running updates (below).

`--section <heading>` answers `{heading, body, chars, updatedAt}` of one
section, its body alone on standard output in the text view; a heading that
is not there is exit 2 with a hint that names `--outline`. `--outline`
answers `{updatedAt, chars, preambleChars, sections: [{heading, chars}]}`,
no text. The two exclude each other (exit 1). Neither is Minka's answer: it
is cut from the notes by the CLI (C-228).

### `boards coordinator notes set`

`set <boardId> <text|-> --expect <updatedAt|none> [--session <name>]
[--allow-empty]` sends the text as written, from stdin with `-`: no Markdown
is converted. The text is Minka's to judge, as an entry of the console is
(C-209).

**`--expect` is required (C-219).** It takes the `updatedAt` as Minka gives
it, or `none`, which goes out as null. Without it, or with a value Minka
would not read as a point in time, nothing is sent (exit 1). There is no
`--force`: Minka offers no write over notes unseen.

**An empty text is refused before any request (C-220).** A text that is
empty or only white space is not sent without `--allow-empty` (exit 1); the
hint names the flag. Minka itself refuses only `""`. With the flag the text
goes out as written, with `"allowEmpty": true`.

**The session is this session's own, never the holder's (C-221).**
`--session <name>` names it, checked as `boards coordinator claim` checks
its name (exit 1). Without the flag the CLI takes the name from the note
the claim left on this machine (C-210), which keeps it as `name`, and only
where that note stands under the account of the command, names the Claude
Code session of `$CLAUDE_CODE_SESSION_ID` and was made with the token of the
command. In every other case nothing is sent (exit 1): outside a Claude Code
session, without a note, with a note of another token or one that holds no
name, the error names `--session` and the claim; with a note that names
another Claude Code session it says that the notes are no longer this
session's to write. The CLI never reads the board's coordinator entry for
the name: a session another one took over from would find its successor's
name there, send it, and pass Minka's guard. A note is written only for the
claim of an agent inside a Claude Code session, so anybody else names the
session by hand.

A write answers `{updatedAt, chars}`, never the text the writer sent
(C-230); where the notes are longer than `--size-limit` (8,000 characters,
0 for no limit), a `notice` names their three largest sections (C-231).

A 409 is exit 9 with `meta.apiCode` `coordinatorNotesChanged`, as a conflict
over the notes of a card is: `data` of the error is the notes as they stand,
the hint names the command with their `updatedAt` as `--expect`, and the text
view prints their text on standard output and the rest on standard error
(C-222). `coordinatorNotesClaimMissing` says that nothing was written, that
the notes are the successor's to write where another session took over, and
names the claim only for a claim that lapsed or went by another name.
`coordinatorNotesNotAllowed` (exit 4) names `notes show` and `boards console
write`. `coordinatorNotesEmpty` names `--allow-empty`; the three refusals of
the text get a sentence each. `areaArchived` is exit 9 with the hint of
every write into an archived area. A write that wrote no version because
the board has no notes and the text is empty says so in its summary.

### `boards coordinator notes section set|append`

The notes are cut into sections by the CLI alone (C-228): a line starting
with `## ` outside a fenced code block starts one, which runs to the next or
the end; what stands before the first is the preamble. Headings are
compared trimmed, the first of two alike counts. A section's body is the
text below its heading line, blank lines around it trimmed; `chars` counts
its characters as Minka counts the notes.

`section set <boardId> <heading> <text|-> [--session] [--allow-empty]
[--size-limit]` replaces the body of the section, or adds the section at the
end, after a blank line. `section append … [--keep <n>]` adds the text after
the body, creating the section where it is missing; `--keep` then leaves the
last n entries, where every line that is neither blank nor indented starts
an entry and the indented and blank lines after it and a fenced code block
belong to it; the cut entries go with their blank lines, the blank lines
between the entries kept stay (C-229).
Untouched sections and the preamble go out byte for byte as read. A first
line of the text that repeats the heading is dropped; any other `## ` line,
an empty text for `append`, and for `set` one without `--allow-empty`, are
exit 1 before any request. The session is found as for `notes set`.

There is no `--expect` (C-229). The command reads the notes, patches them and
writes with their `updatedAt`. On `coordinatorNotesChanged` it takes the
notes the 409 hands over and compares the section with the one it read:
alike (both missing, or the same body), it patches them again and writes,
three writes at most; changed, it ends with exit 9 and `data`
`{heading, body, chars, updatedAt}` of the section as it stands, its body
alone on standard output in the text view, and a hint that names `section
set`. After the third write over other sections it ends with the same exit
9 and `data`, its message saying that the notes kept changing elsewhere and
its hint to send the command again. The answer is `{updatedAt, section,
chars}` and the summary says whether the section was replaced, extended or
added.

### `boards coordinator notes history`

`history <boardId>` hands over `{versions}` unchanged. The text view prints
one block per version: a line with the time, the writer and the session at
the margin and the text below it, every line indented by two blanks, with
what a terminal would act on shown as `<U+XXXX>`, as an entry of the console
is printed (C-208).

### The claim names the notes

`boards coordinator claim` hands over Minka's answer, `notes` included.
Where `notes` is not null, a `notice` says who wrote them last, when and
from which session, and names `minka boards coordinator notes show
<boardId>`; the breadcrumb `notes` names it with `--json`.

## An older Minka

A Minka without the console answers the three addresses with a page of its
web, a 404 that is no JSON. Every command tells that apart from Minka's own
404: exit 2, and the message says that the host does not know the
coordinator console yet. `mirror` says so in its `reason` and keeps the note.

A Minka that has the console and no coordination notes answers their three
addresses the same way, where a board that is not there gets Minka's own 404:
exit 2, the message says that the host does not know the coordination notes
yet, and the hint names the backs of the cards in hand, which every Minka
has. Its claim
names no `notes`, and the CLI then says nothing about them.

## In a wait

`notifications wait` names, for a `console.message` or `console.waiting`
line, the command that reads the console: `minka coordinators console show
<id> --unread` where exactly one coordinator of the reader holds the board
(`GET /coordinators`, read once a run and only when such a line arrives),
else `minka boards console show <subject.id> --unread`. It shows one line per
console and occasion: the first line of a coordinator stands for the lines of
all the boards it holds, and the others are left out of the text and of
`data`, with a notice that counts them. One breadcrumb `console` and one
`Read it with: …` per command. `--column` never leaves such a line out, since
the console is the coordinator's whatever the column; `--board` keeps it for
a board named and for every board the coordinator of one named holds. A
Minka without coordinators, or a failed `GET /coordinators`, leaves the wait
going by the board alone.

## A coordinator (E-626)

A coordinator is an agent of a person under the session name it claims
boards with; it keeps one console, numbered in its own stream, and one set of
notes across all the boards it holds. `minka coordinators list` reads `GET
/coordinators`; `coordinators console show|write|mark-read` and
`coordinators notes show|set|history|section set|append` are the board's
commands at `/coordinators/{id}/console` and `/coordinators/{id}/notes`: the
same code, flags, data and refusals, but for three things. The coordinator is
named by ID or by name; a name two agents of the person carry exits 8
(`ambiguous`) with the IDs, an unknown one exits 2. `console write --board`
sends `refBoardId`, the board the entry refers to (`consoleRefNotHeld` for a
board not held, `consoleRefNotAnIdentifier` checked before as an ID). The
notes take no `--session`: the coordinator's own agent writes them while the
coordinator holds a board, else `coordinatorHoldsNoBoard`. An entry carries
`ref`, which the text view names after the author as "on Area / Title".

An entry stands in a board's console and in its coordinator's under a number
of each, and the two marks are kept apart. So `boards console mark-read`
moves, after the board's mark, the same side's mark of every coordinator of
the reader that holds the board: over the coordinator's unread entries, as
long as each refers to a board whose console is read up to it, compared by
time, author, kind and text. It stops at an entry that refers to no board,
which no board's mark can tell read. A notice says how far; where Minka knows
no coordinators nothing more is asked.

## The skill

`references/coordinator-console.md` says what the console is, what belongs
in it by kind, what never does, that a work order in it is no release, when
to read and mark read, and what the mirror writes by itself: that the closing
message is the status, how long it should be, that a turn which wrote
into the console itself is not mirrored, and what the coordination notes are
for and how they are written; SKILL.md points to it, and the flow of a
coordinating session in `references/waiting-and-coordinating.md` has a step
for it ([The skill](skill.md)).
