# Decisions

A Decisions tool holds **decisions**: the sentence that holds, why, who
decided, when and in which event, a status of the tool and who set it, and a
short identifier such as `ENT-14`. `decisions …` reads and writes them;
`decisions comments …` the comments under one. Wherever a command below says
`<decision>`, give the ID or the short identifier.

## Commands

```bash
minka decisions tools <areaId> --json
minka decisions tool <toolId> --json
minka decisions statuses <toolId> --json
minka decisions list <toolId> [--holds | --status <id|role|all>] [--label <label>] [--set-by-agent] --json
minka decisions list <toolId> --archived --json
minka decisions show <decision> --json
minka decisions show <decision>... --brief [--body]
minka decisions search <toolId> <term>... [--limit <n>]
minka decisions create --tool <toolId> --title "The sentence" [--reason "Why."] [--body - < more.md] [--status <id|role>] [--decided-on YYYY-MM-DD] [--decided-by <id|me|name>]... [--event <eventId>] [--votes "5 : 1"] [--review-on YYYY-MM-DD] [--supersedes <decision> | --revokes <decision>] [--audience everybody|chosen|nobody] [--notify <person>]... [--visible-to-clients] [--label <label>]... [--number <n>] --json
minka decisions create --tool <toolId> (--title "First" --title "Second"... | --titles-from <file|->) [--decided-on …] [--decided-by …]... [--event …] [--status …] [--audience … [--notify …]...] [--visible-to-clients] [--label <label>]... [--number <n|-> per sentence] --json
minka decisions create --tool <toolId> --from decisions.json --json
minka decisions edit <decision> [--title "…"] [--reason "…"] [--body -] [--body-format markdown|html] [--status <id|role>] [--decided-on YYYY-MM-DD] [--decided-by <id|me|name>]... [--event <eventId>] [--votes "…"] [--review-on YYYY-MM-DD] [--supersedes <decision> | --revokes <decision>] [--audience …] [--notify <person>]... [--drop-attachments] [--no-reason] [--no-decided-on] [--no-decided-by] [--no-event] [--no-votes] [--no-review-on] [--no-earlier] --json
minka decisions status <decision> <id|role> [--audience everybody|chosen|nobody] [--notify <person>]... --json
minka decisions supersede <decision> --title "The new sentence" [the flags of create but --label and --titles-from] --json
minka decisions revoke <decision> --title "What holds instead" [the flags of create but --label and --titles-from] --json
minka decisions archive <decision> --json
minka decisions unarchive <decision> --json
minka decisions delete <decision> --json
minka decisions label <decision> <label>... --json
minka decisions unlabel <decision> <label>... --json
minka decisions versions list <decision> --json
minka decisions versions show <decision> <versionId> --json
minka decisions comments list <decision> --json
minka decisions comments create <decision> - --json < comment.md
minka decisions comments edit <decision> <commentId> - --json < comment.md
minka decisions comments delete <decision> <commentId> --json
minka decisions comments react <decision> <commentId> 👍 --json
minka decisions comments unreact <decision> <commentId> 👍 --json
```

## Looking up what holds

- To look a decision up, `decisions show ENT-14 E-003 --brief` prints for
  each one line of identifier, status and sentence, then reason, who decided
  and what took its place; `--body` adds the body. The short identifier is
  enough, under a former prefix and with leading zeros as well. `decisions
  search <toolId> <term>` prints one line per decision found in that tool.
  Both print plain text even when piped; add `--json` for every field.

- Before you work in an area, read what holds: `decisions tools
  <areaId>` names the tools, `decisions list <toolId> --holds` the
  decisions in force, each with its ID, sentence and reason. Nothing is paged.
  `decisions show <decisionId>` gives the whole decision, with the votes
  counted: `votesFor`, `votesAgainst`, `abstentions` (each null where
  nobody counted) beside the note `votes`; a version carries them too.
  `decisions create` and `edit` have no flag for the counts.
- Every status is listed unless `--status` names one. A status is named by
  its ID or by its **role**, in any case: `draft`, `proposed`, `holds`,
  `superseded`, `revoked`, `rejected`. "In force" is no role (exit 9
  `decisionStatusUnknown`). A status the team added has no role; `decisions
  statuses <toolId>` lists all with their IDs. A client is never offered
  `draft` and never meets a draft.
- `--label` takes a label's ID or the name of a label of the area.
  `--set-by-agent` narrows to the decisions whose status an agent set,
  an earlier decision an agent superseded or revoked among them: check those
  before you rely on them.
- `statusSetBy` says who set the status and when: `person`, `agent` (true
  where an agent set it by hand), `at`; null where nobody is known. The text
  of `list` says "set by an agent", `show` names who.
- A document or a post can list the decisions of a tool, narrowed by label,
  status or the event they were decided in, read afresh
  on every reading: a decisions block, see
  [texts.md](texts.md#decisions-blocks).

## Naming a decision

- Every command and flag that takes a decision takes its ID or its short
  identifier (`ENT-14`, any case, also under a former prefix of its tool).
  `shortId` is null for a decision its tool has not numbered yet: use the ID
  then.
- In a comment, a description or a message, point at a decision as
  `#ENT-14` or by its `shortUrl` (`https://<host>/go/decision/ENT-14`); Minka
  links either.
- Outside Minka — a commit, a pull request — name a decision by its
  `shortUrl`, or by its `appUrl` where `shortUrl` is null. The text views give
  that same address.

## Writing one down

- `decisions create --tool <toolId> --title "..."` writes a decision down;
  without `--status` it holds. Write the title as the sentence that holds
  and `--reason` as one sentence of why. The body is Markdown, for what more
  there is to say.
- `--decided-by` is repeatable, in the order the names are to stand: an ID or
  `me` names a member of the area, anything else is a name given freely
  ("Board") and links nobody. `--event <eventId>` is the event it was decided
  in; without `--decided-on` the decision takes its day.
- `--review-on` is the day Minka reminds those who follow it to look at it
  again.
- `--audience` says whom a decision reaches once it is proposed or in force:
  `everybody` (what Minka takes without the flag), `chosen` with one
  `--notify <person>` each (ID, `me`, e-mail or name; they then follow it), or
  `nobody`. It takes effect only where the decision comes into proposed or
  in force: on `create`, `supersede`, `revoke`, and on `status` or `edit
  --status` that moves it there. A draft tells nobody, and `edit` refuses
  `--audience` without `--status` (exit 1). Minka refuses `--notify` without
  `chosen` (`notifyIdsWithoutChosenAudience`), `chosen` without a person
  (`notifyIdsMissing`), a non-member (`personNotAnAreaMember`) and a client
  who is not shown the decision (`personCannotSeeIt`).
- `--label <label>`, repeatable, puts a label of the area on: its ID or
  its name. An unknown one exits 2 and two of one scope exit 9
  (`labelsShareAScope`), before anything
  is written. One decision takes its labels right after it is written; should
  one fail, the error carries `data.created`, `data.labelled` and
  `data.notLabelled` — the decision is written, put the rest on with
  `decisions label`.
- `--number <n>` gives the decision that number instead of the next, such as
  `--number 14` for `DEC-14`, spelled as the tool's sequence spells it (digits,
  or base 32 without I, L, O and U). It has to be free: a taken one, or one
  given twice, exits 9 with `decisionNumberTaken`, an unreadable one
  `decisionNumberInvalid`; nothing is written. One at or above the next number
  moves the sequence behind it. Several decisions take `--number` once per
  sentence in their order, `-` for one left to the next, or not at all;
  another count exits 1 before anything is sent.
- Several decisions that share their fields, such as several taken in
  one session: `--title` more than once, or `--titles-from <file|->` with one
  sentence per line (empty lines are left out, everything else goes as
  typed: the CLI strips no list markers as the web form does, so leave them
  off; `--titles-from -` beside `--body -` exits 1). They go in one request, all or none, in
  their order, numbered one after the other, each with `agendaNumber` 1, 2, 3.
  They share `--decided-on`, `--decided-by`, `--event`, `--status`,
  `--audience`/`--notify`,
  `--visible-to-clients` and `--label`, and take `--number` per sentence; any
  other flag beside them exits 1. At
  most 100. A refused sentence refuses all: exit 9, `meta.apiCode`
  `decisionLinesRefused`, and `data.lines` names each by `index` (from 0),
  `title`, `from` (`--title 2`, `line 5 of agenda.txt`) and `code`
  (`decisionTitleMissing`, `decisionTitleTooLong`,
  `decisionTitleHasControlCharacters`). Correct those and send all again;
  nothing was written. On success `data` is the list of the decisions.
- `--from <file|->` writes several with fields of their own, and is not all
  or none: a JSON list of objects with the fields
  Minka takes (`title`, `reason`, `body` as Markdown, `decidedOn`, `status`,
  `decidedBy` as `[{"personId": …}, {"name": …}]`, `decidedInEventId`,
  `votes`, `supersedes` or `revokes` (an ID or a short identifier),
  `reviewOn`, `audience`, `notifyIds` (IDs), `visibleToClients`, `labelIds`
  (IDs of labels of the area), `number` (free, as for `--number`; `null` for
  the next)). Moving a register over keeps its numbers this way. A field Minka
  does not take exits 1 before anything is sent. A short identifier is looked
  up before the first write, so it cannot name a decision of the same list:
  write that one first, then supersede it in a second run. The first refusal stops the
  run: the error carries `data.created` (as Minka answered) and
  `data.notCreated` (the titles of the rest) — do not write those again.

## Changing, superseding, revoking

- `decisions edit` sends only what is given; each field is cleared by its
  `--no-…` flag, the earlier decision by `--no-earlier`. `--decided-by` gives
  the whole list anew. `decisions status <decisionId> holds` changes the
  status alone.
- When what holds changes, do not edit the old decision: write the new one
  with `decisions supersede <decisionId> --title "..."` (it takes the old
  one's place) or `decisions revoke <decisionId> --title "..."` (it lifts
  it). **The earlier decision moves into superseded or revoked only while the
  new one holds**; with another status it stays where it is, and `notice`
  says so. Nothing ever moves it back.
- A decision in the archive is read, not changed: an edit, a status or a
  label exits 9 `decisionArchived` until `decisions unarchive` brings it back.

## The archive

- `decisions archive <decision>` takes a decision off the list of its tool and
  answers with it, now `archived: true`; its status stays, and nobody is told.
  Archiving says nothing about whether it holds: to replace or lift one, use
  `supersede` or `revoke`. `decisions list` leaves the archive out under every
  `--status`.
- `decisions list <toolId> --archived` lists the archive, the one archived
  last first, each with `shortId`, `title`, `archivedAt` and `archivedBy`
  (null where nobody noted them). It is not paged and takes no other filter
  (exit 1).
- `decisions unarchive <decision>` brings one back, in the status it had.
- Doing either twice is refused: exit 9 `decisionArchived` or
  `decisionNotArchived`. The decision is then where you wanted it, and nothing
  was written: do not undo it. Archiving a decision in the trash by its ID is
  exit 9 `decisionInTrash`; its short identifier is not found (exit 2). A client archives only a decision of their own, brings
  none back and is told of none in the trash: exit 2.
- "cannot archive decisions … yet" (exit 2) means the Minka of the host is
  older than these commands; it says nothing about the decision. There it is
  done on the web.
