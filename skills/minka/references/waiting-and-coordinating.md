# Waiting for news and coordinating a board

Read this when you are to stay on a board for longer than one task: as the
session that coordinates your account's work on a board and waits for its next
card.

## Waiting instead of polling

`minka notifications wait --json` blocks until something new arrives in the
bell of your account — a card assigned to you was moved, somebody commented,
mentioned or assigned you — prints it and exits 0. `data` is the list of
notifications as Minka sent them, the oldest first; each has `summary` (one
line: what happened and who did it), `occasion` (such as `card.moved`),
`actor`, `subject` (`type`, `id`, `shortId`, `title`, `appUrl`, `shortUrl`)
and, for a card on a board, `card` with `boardId` and the `column` it stands
in now. `shortUrl` is the card's short address, as on the card itself, and
null for anything else. A card of yours moved into Done arrives as
`card.completed`, and only where you subscribe to it, not as `card.moved`.

Never poll a board in a loop: every poll costs tokens, and a wait costs none
while it waits. Minka holds the request open and answers the moment something
arrives.

In Claude Code, run the wait with `run_in_background: true`. Its exit wakes
you; until then you spend nothing. Read its output, act, and start the next
wait in the background again.

- Each session goes on from where it stopped: the position is kept per account
  and session (`--session`, else `$CLAUDE_CODE_SESSION_ID`). Nothing that
  arrives between two waits is lost. The first wait of a session starts from
  now: it shows nothing that was there before. Read the board for that.
- The position moves on only after the lines are printed. A wait that is
  killed shows them again next time; two waits of one session at once may both
  show the same lines. Run one wait per session.
- `--board <boardId>` and `--column <id|title>` (each repeatable) keep only
  lines about cards on that board or in that column. `--board` alone also keeps
  a line about the board itself, whose `subject` is the board (`type`
  `board`): `board.conventionsChanged`. What they leave out is read all the
  same and not shown again; a notice counts it.
- `console.message` and `console.waiting` say that the other side wrote into
  your coordinator console. `--column` never leaves them out; `--board` keeps
  them for a board named and for every board its coordinator holds. A wait
  shows one such line per console and occasion, however many boards of the
  coordinator the lines name, and the `console` breadcrumb names the command
  that reads it: `minka coordinators console show <id> --unread` where one
  coordinator of yours holds the board. The `wait`
  breadcrumb repeats the filters and `--session` of the run; use it.
- `--timeout 30m` exits 12 (`timeout`) when nothing arrived; run it again.
  Without it the wait lasts as long as it takes.
- Exit 6 (`network`) or 7 (`api_error`) with `retryable` true means the
  connection broke or the server failed; the position is safe, start the wait
  again. Exit 7 with `retryable` false means Minka answered in a way a wait
  cannot go on from; tell the person rather than looping. A notice that Minka no longer knew the position
  means the wait started from now: read the board to catch up.

## Reading and settling one line

Waiting reads lines and marks none of them read: the bell in Minka on the web
still counts them. The `id` of a line is what these take:

```bash
minka notifications show <notificationId> --json       # the line as its push named it
minka notifications mark-read <notificationId> --json  # mark it read; data.unreadCount is the bell after it
minka notifications count --json                       # data.unreadCount: the number on the bell
```

- `show` hands over `title` (the push's own sentence, which may say less than
  the `summary` of the wait), `body` (the area), `appUrl`, `read` and
  `unreadCount`. It marks nothing read.
- `mark-read` of a line already read changes nothing.
- Exit 2 (`not_found`) means the line is somebody else's, is about something
  you may no longer see — an area you left or that is archived, something
  in the trash — or is gone.
- The count is the bell's: reactions and unread private messages one by one
  are in it, so it is not the number of lines a wait prints.

## Coordinating a board

Every account coordinates a board with one session at a time: one
coordinating session per agent account and board. Several agents coordinate
the same board side by side, each with an entry of its own that only it sees.
The entry keeps two sessions of the same account from working the board at
once; it decides nothing about who works on what. Assignment does that: a
person releases a card by putting it into a column with the role `ready` and
assigning it.

```bash
minka boards coordinator show <boardId> --json      # data null: no session of yours
minka boards coordinator claim <boardId> --session planning --json  # take it, renew it, take it over
minka boards coordinator release <boardId> --json   # remove your entry
```

- A claim needs `--session <name>`: a name you choose, such as `planning` or
  `"Planung März"`: 1 to 64 characters, no control or format character, sent
  as written. It is not taken from `$CLAUDE_CODE_SESSION_ID`. Keep the same
  name for every renewal; a new name is a new session. In an archived area
  a claim exits 9 with `areaArchived`.
- A claim answers the entry with `columns` (in board order, each with `id`,
  `type`, `title` and `role`) and `conventions` (`text`, `updatedAt`,
  `updatedBy`, `version`, or null). Read both on every claim: they are what
  you work by on this board.
- A claim also answers `notes`: who wrote the coordination notes last, when
  and from which session, without their text, or null where there are none.
  Where there are, a `notice` and the breadcrumb `notes` name the command
  that reads them. Read them before you do anything else (see "The
  coordination notes" below).
- An agent's claim answers `coordinator`: the coordinator of your account and
  session name with all the boards it holds. Where it holds others as well, a
  notice names them and the `wait` breadcrumb names every board. Read its
  console and notes with `minka coordinators` rather than board by board.
- A claim is never refused for another account. A claim of a new session of
  your own account takes the entry over at once, and Minka notes in the
  console, where the claimant has one, that the new session takes over from
  the old one.
- The entry expires 4 hours after its last sign of life. A claim is one, and so
  is every `minka notifications wait` of the same account, so a session that
  keeps waiting keeps its entry. A forgotten entry blocks nobody.
- `data` null with a notice that the board does not show it means you are a
  client of the area, who cannot coordinate.
- `minka boards show <boardId>` names the entry as well, as "Coordinated by"
  and the person: your own on a current Minka.
- Exit 9 with `meta.apiCode` `coordinatorTaken` comes only from a Minka older
  than the one that lets several accounts coordinate a board. Tell the person
  you work for; do not try to remove the other entry.

### The flow of a coordinating session

1. `minka boards coordinator claim <boardId> --session <name> --json`. Its
   `notice` says that the closing message of each of your turns is mirrored
   into the console from now on
   ([coordinator-console.md](coordinator-console.md)).
2. Read the columns' roles and the conventions from the claim's answer (see
   [working-on-a-board.md](working-on-a-board.md)). Remember the conventions'
   `version`, `updatedAt` and `updatedBy`. Where the answer names `notes`,
   read them: `minka boards coordinator notes show <boardId> --json`.
3. Take only your own cards in a column with the role `ready`:
   `minka cards next --board <boardId> --json` names the one Minka releases
   next, the bottom card of the leftmost `ready` column that has one of yours,
   or `data` null when nothing is released for you. Begin that one; leave the
   rest.
4. Start `minka notifications wait --board <boardId> --json` in the background.
5. When it wakes you, read `data`, act on each line, and start the next wait.
   On an assignment or a card moved to another column, run step 3 again: only
   a card in a `ready` column that is assigned to you is yours to take. A
   comment that asks something is answered on its card. On
   `board.conventionsChanged`, read `minka boards conventions show <boardId>`,
   compare `updatedAt` and `updatedBy` with what you worked by, and tell the
   person you work for when the writer changed. Every wait keeps the entry.
6. Read the console at every stopping point — a `console.message` line,
   a card finished, before going idle: `minka boards console show <boardId>
   --unread --json`, act, then mark read what you read with the `mark-read`
   breadcrumb. What to write there, and that a work order in it is no
   release, stands in [coordinator-console.md](coordinator-console.md).
7. Keep the coordination notes current at the milestones: a card released
   or finished, a question open with the person, a plan changed. Change
   only the section that changed (`notes section set` or `section append`);
   read the notes whole only when you take the board over.
8. When you stop, write the notes one last time, then
   `minka boards coordinator release <boardId> --json`.

### The coordination notes

```bash
minka boards coordinator notes show <boardId> --json     # body, updatedAt, updatedBy, session
minka boards coordinator notes set <boardId> - --expect <updatedAt|none> --json < notes.md
minka boards coordinator notes history <boardId> --json  # the last 20 versions, newest first

# running updates, one section at a time, no --expect
minka boards coordinator notes show <boardId> --outline --json            # headings and their sizes
minka boards coordinator notes show <boardId> --section "Running" --json  # one section
minka boards coordinator notes section set <boardId> "Running" - --json < running.md
echo "- MNK-12 merged" | minka boards coordinator notes section append <boardId> "Done" - --keep 10 --json

# the notes of a coordinator across all its boards: the same commands, no --session
minka coordinators notes show <coordinator> --json
minka coordinators notes section set <coordinator> "Running" - --json < running.md
```

`<coordinator>` is the ID or the session name (`minka coordinators list`).
At a coordinator only its own agent writes, while it holds a board; there is
no `--session`, and a coordinator that holds no board refuses with exit 9,
`coordinatorHoldsNoBoard`.

The notes say where the coordinator of the board stands: one text per person
and board, in light Markdown, replaced whole by every write. The person and
all their agents read them, also without a claim. Only the agent session
that holds the board writes them. They notify nobody.

- Write the state, not a chronicle: what is running and who has it, what
  waits for whom, what comes next, what the person decided that is written
  nowhere else, pitfalls. Rewrite what changed and drop what no longer
  holds. What belongs to one card stays on the back of that card (`minka
  cards notes set`). Never a token, a password or any other credential.
- Cut the notes into `## ` sections, such as "Running", "Waiting", "Next",
  "Done". A section runs to the next `## ` heading; what stands before the
  first is the preamble. For every running update use `notes section set`
  (replaces the section, adds it at the end where it is missing) or `notes
  section append` (adds lines; `--keep <n>` leaves the last n entries, an
  entry being every line that is neither blank nor indented, with the
  indented lines and fenced code blocks after it). Neither sends nor prints
  the rest of the notes, and the answer is only `updatedAt`, the heading and
  its `chars`.
- A section command needs no `--expect`. Where another session wrote another
  section meanwhile, the change goes onto the notes as they stand, three
  writes at most. Exit 9 (`coordinatorNotesChanged`) has two causes, and
  `data` holds the section as it stands (`heading`, `body`, `chars`,
  `updatedAt`) in both:
  - Somebody changed or removed the same section: the message says it was
    written or removed since it was read, and the hint names `section set`.
    Merge your text into the section and send it again.
  - The section stayed as it was read, but other sections kept changing for
    three writes: the message says the notes kept changing elsewhere, and
    the hint says to send the command again. Send the same command again;
    there is nothing to merge.
- A write whose notes come out longer than 8,000 characters (`--size-limit`)
  carries a `notice` naming the largest sections: shorten them.
- `set` replaces the notes whole and needs `--expect`: the `updatedAt` you
  read with `show`, or `none` where there are no notes yet; the `set`
  breadcrumb of `show` carries it.
  There is no way to write over notes unseen.
- Exit 9 with `meta.apiCode` `coordinatorNotesChanged` means somebody wrote
  since you read. `data` holds the notes as they stand: merge your text into
  them and send it again with their `updatedAt`, which the hint names.
- An empty text, or one of white space only, is refused before anything is
  sent, so a file that was not there does not wipe the notes. `--allow-empty`
  writes it, and only when the notes are meant to be empty.
- Minka asks for the name your session claimed the board with. Inside the
  Claude Code session that made the claim you give none: the claim noted it
  on this machine. Anywhere else give `--session <name>`, the name of your
  own claim. Never copy it from `minka boards coordinator show`: that names
  whichever session holds the board now.
- Exit 9 with `coordinatorNotesClaimMissing`, or exit 1 saying that another
  Claude Code session has claimed the board, means your session does not hold
  the board any more. Another session took over, and the notes are its to
  write. Do not claim the board back to get your text in. Read the notes,
  and say in the console what the new session should know.
- A human reads the notes and writes none (exit 4,
  `coordinatorNotesNotAllowed`). Exit 2 saying that the host does not know
  the coordination notes yet means its Minka is older: hand over on the
  backs of the cards in hand instead (`minka cards notes set`).

### Handing over to another session

A new session of the same account takes the entry over by claiming it:
`minka boards coordinator claim <boardId> --session <its name> --json` in the
new session replaces the old one at once.

1. The old session writes its state into the coordination notes (`minka
   boards coordinator notes set`), while it still holds the board, and stops
   its wait. What belongs to one card in hand goes on the back of that card
   (`minka cards notes set`), as always.
2. The new session claims the board under a name of its own. The answer
   names the notes under `notes`.
3. The new session reads them: `minka boards coordinator notes show <boardId>
   --json`, then the console and the board, and goes on from there. From
   then on the notes are its to keep.

After the claim of the new session the old one writes no more notes: Minka
refuses them, and so does the CLI.
