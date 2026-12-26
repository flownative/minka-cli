# Docs & Files

A Docs & Files tool holds folders, documents and uploads. A **document** is a
page with a title and a body, an **upload** a file standing on its own with a
description. Both take comments, and the comments take reactions.

`docs tools`, `docs list`, `docs show` and `docs uploads show` read; `docs
create` and `docs edit` write a document, `docs lock` and `docs unlock` set
and take away its lock; `docs uploads create` puts a file into
a tool and `docs uploads edit` changes an upload; `docs versions list` and
`show` read the versions of a document, `docs uploads versions list` the files
of an upload, and `docs uploads versions create` gives an upload another file;
`docs comments …` write under either kind of entry. `docs tool <toolId>` reads
one tool by its ID alone, with the area it stands in, as `todolists tool`
reads a To-dos tool ([C-120](../decisions.md#c-120)); `docs folders show
<folderId>` reads one folder by its ID alone (`GET files-folders/{id}`) in the
shape of `docs list --folder`, with `areaId`, `area`, `parent` and
`updatedAt` besides. A Minka without the address answers with a page of its
web: exit 2, and the message says the host cannot, not that the folder is
missing.

A tool is kept in order with `delete`, `restore`, `archive`, `unarchive` and
`move` in the group of each kind — `docs …`, `docs uploads …`, `docs folders
…` — beside `docs folders create` and `edit`, `docs versions restore` and
`docs list --archived` ([C-130](../decisions.md#c-130)), see below. `move
--tool` moves an entry into another Docs & Files tool, also of another area
([C-162](../decisions.md#c-162), [C-163](../decisions.md#c-163),
[C-164](../decisions.md#c-164), E-381), see below.

`search --tool` and `--folder` find documents and uploads within a tool or a
folder, see [Search](search.md).

`docs book` reads a book as one tree, `docs folders edit --book` and
`--no-book` mark one, `docs edit --in-navigation` and `--not-in-navigation`
place a page in its navigation, `docs order` orders a place automatically or
by hand, and `move --after` and `--before` place an entry in an order set by
hand ([C-133](../decisions.md#c-133), E-302, E-307), see below.

`docs export` writes a book, a chapter or a folder into a directory as files
and brings it up to date on the next run, reading only what changed
([C-135](../decisions.md#c-135), [C-136](../decisions.md#c-136)), see below.

## What is not there, and why nothing pretends otherwise

The API offers no reading of a draft — a draft is 404 for everybody, its
author included, at every address of an entry, and the trash lists a trashed
one to its author only, with `restorable: false`. Reactions reach the comments
alone, although the web offers them on an entry as well. A change never
replaces the file of an upload: Minka ignores a `blobId` sent with it, so `docs
uploads edit` has no flag for it ([C-085](../decisions.md#c-085)); another file
goes in as a new version. Giving an upload an earlier file back by its
version, the marked differences between two versions and removing anything for
good have no address either.

## The body, and the refusal that never comes

`RichText::fromUntrustedValue` asks whether a value carries a tag of an element
the server serves **before** it cleans anything. A body without one — raw
Markdown, plain text — is escaped, its line breaks turned into `<br>`, and kept
inside one `<div>`. The answer is the same 201 or 200 as any other, and
`# Heading` then stands in the document as the characters `# Heading`. The same
fallback catches HTML whose cleaning would drop text, and the same rule holds
for the description of an upload.

So the CLI converts Markdown itself, as it does for a card's description and a
comment, and **nothing will ever tell it that it forgot**. Where a caller sends
HTML with `--body-format html` or `--format html`, a text that carries no
element the server serves draws a `notice` naming what becomes of it
([C-068](../decisions.md#c-068)). It is not refused: the server accepts it, and
a CLI that refused what the server takes would be wrong about it.

A body holds the shapes of a document beside what any rich text holds:
callouts, Mermaid diagrams, link tiles, blocks of variables and their
placeholders. How each is written and shown in Markdown is in
[The shapes of a document](rich-text.md#the-shapes-of-a-document).

A body also holds decisions blocks, a stored query on the decisions of a
Decisions tool (E-422, E-473). `docs show` prints each as its marker in the
body and its rows in a section after it, read out and never sent back;
`docs show --body` prints the body alone, as `docs edit --body` takes it;
`--json` carries the rows in `decisionBlocks`; `docs edit` and `docs create`
write the marker. How, and
which views print rows, is in [Decisions blocks](rich-text.md#decisions-blocks).

A body brings its pictures along ([C-233](../decisions.md#c-233)): in the
Markdown of `docs create` and `docs edit`, an image whose destination has no
scheme names a file of this machine, relative to `--pictures-dir` or else the
working directory. Every such file is opened before anything is sent, so a
path that names nothing exits 1 with nothing stored, and so does an absolute
path, a path that leads out of that directory, and a file whose bytes are no
JPEG, PNG, GIF, WebP or AVIF picture. Files of the same bytes are stored once.
A caption longer than 1000 characters, which Minka drops, is warned about.
`docs create` resolves `--notify` first, and `docs edit` of an archived or
locked document sends no picture, so a write Minka refuses stores nothing. A file of the area's
document whose `original` has the same bytes, as `docs export` writes it into
`<page>.assets/`, is placed again with the handle the `bodySource` carries; any
other is stored with `POST /areas/{areaId}/uploads` and placed with the handle
of its `attachmentSource`. The element written is the one the server keeps,
`sgid`, `presentation="gallery"` for a picture and `caption` from the image's
words; words equal to the file's name keep the caption the file has, none for
a new one, since that is how an export writes a file without a caption. An
image at an address stays a link.
A locked document (`locked`, E-413) takes no new title, no new body and no
restored version (`docs versions restore`), and its blocks show the copies of
the lock; `docs show` says `Locked: yes`. `docs lock` and `docs unlock` set
and take away the lock, see below.

Changes written together on the document's page and not published yet
(`sharedDraft`, E-671) refuse the same writes and a picture's
replacement with 409 `sharedDraftWaiting`; the CLI passes Minka's message on as
it is and retries nothing. `docs show` names them in one line, `Unpublished
changes:` with when and by whom; Minka tells them only to whoever may edit the
document now, so a `null` never says that none wait. Where a guest without an
account saved them last, `savedBy` is `null` and `savedByGuest` holds the name
the guest chose. The line then says `by the guest <name>`, and what would make
a terminal act or hide in the name is shown as `<U+XXXX>`.

## Locking a document

`docs lock <documentId>` locks a document at its newest version (`POST
documents/{id}/lock`), `docs unlock <documentId>` unlocks it (`…/unlock`),
E-413. Each answers with the document as `docs show --json` gives it; the text
is a line of what was done, the document's ID, `Locked: yes` with the version,
who locked it and when, or `Locked: no`, and its address. Nobody is told, and
the lock leaves `updatedAt` as it is. The breadcrumbs of a locked document
name `docs unlock`, those of an unlocked one `docs edit` and `docs lock`.

While it is locked, the title, the body and restoring a version answer
`documentLocked`, and its decisions blocks show the rows copied at the lock;
unlocking makes them live again. Comments, labels, the navigation, moves, the
archive and the trash stay open.

Only the team locks and unlocks. Minka asks in this order, and the CLI holds
none of it itself:

1. The document: unknown, foreign, in the trash, a draft, or on lock one
   that has no newest version — and a client of the area, who is asked
   before anything else is: 404, exit 2. The hint names
   the client beside what else it can mean.
2. An archived area: `areaArchived`.
3. The document or a folder above it in the archive: `documentArchived`, also
   for one that is locked already or not locked.
4. Locking a locked document: `documentLocked`, the hint naming `docs unlock`;
   unlocking one that is not locked: `documentNotLocked`, the hint saying there
   is nothing to unlock.

A 404 that is no JSON of Minka is a Minka without the address: the message
says the host cannot lock or unlock a document, as for `areas edit`, and
not that the document is missing.

## A file goes into a tool in two requests

Minka takes a file into a tool in two steps: `POST areas/{id}/uploads`
stores the bytes in the area, as `uploads create` does, and `POST
files-tools/{id}/uploads` with the `blobId` of that answer puts the stored file
into the tool or a folder, first among the uploads where the order is
automatic, last where it is set by hand. `docs uploads create <file> --tool <toolId>`
takes both in one run ([C-085](../decisions.md#c-085)):

1. It reads the tool, `GET files-tools/{id}`, for the area it stands in,
   and stops with exit 2, before the file travels, where the tool is at no
   address for the person of the token. A file stored in another area than
   the tool's is refused only after it travelled.
2. It stores the file in the area of the tool. A refusal ends the run and
   nothing is put anywhere.
3. It puts the stored file into the tool. Where Minka refuses that, the file
   stays stored and nothing carries it: the error's `data` is the stored file
   and the hint names `--blob <blobId>`, which takes this step alone.

`--blob <blobId>` in place of the file is the second step alone, for such a
file or one `uploads create --area` stored; `--area`, `--name` and
`--content-type` are refused beside it. A file stands in one place: in a text
or in an upload, never in two.

`--area` is hidden and still taken ([C-092](../decisions.md#c-092)): the
area it names has to be the tool's, or the run stops with exit 2 before the
file travels, and a run it does not stop says in a `notice` that it is not
needed, also where the second step is refused.

A file nothing carries is kept for **at least** seven days. Minka's sweeper runs
daily and when the service starts, so seven days are a floor and not a
deadline, and everything that speaks of them says so.

### The title and the description of a new upload

A title left out, or `null`, names the upload after the file; `""` is 422
`uploadTitleMissing`. Minka reads the title only after the file travelled, so
the CLI refuses an empty or blank `--title` itself, before anything goes out,
and sends no title where none was given. A description left out, `null` and
`""` all mean an empty one; it is Markdown converted here, as a body is.

Nobody is told about a new upload but the people mentioned in its description,
and there is no audience and no `notifyIds`. The writer is subscribed to it.

### The file Minka does not know

`fileUnknown` covers a file swept after standing in nothing, one never stored,
one of another area, one hidden from a client and one somebody else stored.
Nothing tells these apart. With `--blob` the hint names the one remedy worth
trying: store the file again by giving it in place of `--blob`. Where the same
run stored the file a moment before, it cannot have been swept, and the hint
says that storing it again is not the remedy. `fileInUse` is a file of one's
own that stands in an upload or a text already; of somebody else's Minka says
`fileUnknown`.

## Versions

`docs versions list <documentId>` and `docs uploads versions list <uploadId>`
read what Minka keeps of every write: the versions of a document, and the
files an upload showed. Both come oldest first, unpaged, the newest marked
`current` — for an upload the file it shows now. `docs versions show
<documentId> <versionId>` reads one version of a document: its title, its body
as `docs show` renders a body, and the files that body names. A version is
reached only through its document, so the command takes both IDs. Minka
hands out a version's body only as it stores it, where a file carries no name
and no address, so a file in it reads as `[attachment]` and shows only in the
list of files. `author` is who saved a version, `null` for a version written
before Minka kept who wrote it; `authors` names everybody who typed text or
changed the title since the version before, the saver alone where nobody else
is known. Text output shows them as the writers and falls back to the saver
where `authors` is empty.

**The versions are the team's alone.** A client of the area meets 404 at
every one of these addresses, also where the document or upload itself is shown
to it, and at an earlier file of an upload it did not store itself. The hint of a 404 says so. A
document or upload in the archive, below an archived folder or in an archived
area is read with its versions; one in the trash is not found.

### Another file for an upload

`docs uploads versions create <uploadId> (<file> | --blob <blobId>)` gives an
upload another file, as the web's "Replace with a new version" does
([C-099](../decisions.md#c-099)). The title and the description stay, and the
file it showed stays as an earlier version. It takes the two requests of a new
upload, with the same hand-over:

1. Given a file, it reads the upload for its area and then its versions,
   and stops with exit 2 before the file travels where either is at no
   address: the second read is what tells a client, who may read the upload
   and give it nothing. An upload the first read says is `archived` — itself
   or through a folder above it — stops the run with exit 9 before the file
   travels, where Minka would refuse it with `uploadArchived` only after the
   transfer and leave the stored file standing in nothing.
2. It stores the file in the area of the upload. A refusal ends the run.
3. It sends the stored file to `POST files-uploads/{id}/versions`. Where Minka
   refuses that, the error's `data` is the stored file and the hint names
   `--blob <blobId>`, which takes this step alone.

`--blob` naming the file the upload shows already is answered 200 and writes
nothing; the command says so in its summary and a `notice`, and adds no
version. An earlier file of the same upload stands in it, so it is
`fileInUse`: an upload gets an earlier file back only by downloading it and
giving it as a file, which stores its bytes anew.

`--expect <updatedAt>` is optional, and `--force` does not exist here. Without
an expectation Minka expects the upload as the request found it, so a title or
description changed in the meantime is never written over, and a file given in
the meantime stays as a version: nothing is lost. With one, a change since the
read is refused as by `docs uploads edit`, with the upload under `data` and a
hint that names both the `--expect` to send next and, where this run stored the
file, `--blob`. The shape of `--expect` is held as for every entry, and
`--expect none` is refused.

Minka refuses in this order: a body it cannot read; the upload (404, a client
included); `expectedUpdatedAt` and `blobId` that are no moment or no
identifier (400); a file the area does not know (`areaArchived` in an
archived area, else `fileUnknown`); then what the write meets —
`areaArchived`, `uploadArchived` for the upload or a folder above it, the
file it shows already (200, whatever the expectation), `uploadChanged`, and
last whether the file may be taken: somebody else's is `fileUnknown`, one's
own that stands anywhere `fileInUse`.

## Pictures by key

`docs pictures list|key|replace` follow Minka's pictures of a document by key
(Minka's E-625): a script gives a picture of the text a key once and later
replaces its file by it, the text around it untouched. `key` takes a blob ID
where the argument has the shape of an ID and a file name otherwise, the two
fields the API offers.

`replace` refuses a key outside Minka's pattern locally with
`pictureKeyMalformed`, exit 9, then reads the list. A key no picture carries is refused there with
`pictureKeyUnknown`, exit 2, before the file travels; and where every picture
carrying the key lists the local file's checksum (MD5 in Base64, as Minka
keeps it), nothing is sent and the answer is `{changed: false, picture,
version: null}` with the picture as listed. Otherwise the bytes go in one
request as for an upload into an area, with `?filename=` and, given
`--density`, `?density=`; the answer is Minka's `{changed, picture, version}`.
`--density` other than 1 or 2 is a usage error before anything is sent.

`beingEdited` (409, unsaved co-editing on the page) and `notAPicture` (422)
exit 9 with a hint that says nothing was written and what to do; neither is
`retryable`, as no write is.

## The title of a document, which is not a value one clears

`"title": null` and an absent title keep what stands. `"title": ""` is 422
`documentTitleMissing`. That is the opposite of `--due ""` and
`--description ""`, which clear a value, so `docs edit --title ""` reaches the
server and comes back as exit 9, and the help says that a title can only be
replaced. `--body ""` empties the body, as `"body": null` does.

An upload is the same: `docs uploads edit --title ""` reaches Minka and comes
back as exit 9 `uploadTitleMissing`, `"title": null` keeps the title, and
`--description ""` empties the description, as `"description": null` does.
A change that names nothing new answers 200 and writes nothing.

## The guard, and the second it cannot see

A document and an upload keep their `updatedAt` in `TIMESTAMP(0)` — whole
seconds — and `expectedUpdatedAt: null` means **no expectation, last write
wins**. The working notes of a card keep theirs in `TIMESTAMP(6)`, and there
`null` means **no notes have been written yet**. One flag over both would
invert the meaning on one of them, so there are three mappings and no shared
helper ([C-067](../decisions.md#c-067)):

- `docs edit --expect <updatedAt>` and `docs uploads edit --expect` send the
  string **verbatim as it was read**.
  It always ends `.000000Z`. The shape is held here first, so a value with no
  zone exits 1 as a usage error rather than travelling to be answered with 400
  `malformedBody`.
- `--force` leaves the field **out of the body**, and never sends `null`.
- `--expect none` is refused as a usage error: it is the word of `cards notes
  set`, and it would mean the opposite here.

One of the two flags is required, as for the notes, and the CLI does not read
the document to fill `--expect` in: a guard protects only what the writer read
before it began to write ([C-042](../decisions.md#c-042)). Where `--body` is
given the document **is** read, for the one thing the new body has to be held
against — whether the old one carries files or mentions that Markdown cannot
hold — and that read still fills no guard. That guard stands aside for a
document of the archive, one below an archived folder and one in an archived
area, where Minka refuses any body ([C-082](../decisions.md#c-082)).
`docs uploads edit --description` reads the upload for the same reason and
stands aside in the same places.

`docs comments edit` reads the entry first, for the files and mentions a
comment of one's own may carry. A comment of somebody else, one under an entry
of the archive and one in an archived area Minka refuses whatever is sent,
so there the request goes out. Under an entry that lies in the archive only
through a folder above it, a Minka that asks the folders refuses every write on
a comment as well — a change, a removal, a reaction and taking one back — with
`documentArchived` or `uploadArchived`; **a Minka whose statement asks the entry
alone changes and removes one's own comment there**, v0.41.0 among them. So
there the guard stands: the entry says `archived` for both cases, and the
command reads the folder to tell them apart; where both the entry and its
folder are archived the guard stays as well. Against a Minka that refuses, this
costs more than a request: such an edit reads the entry, the person of the
token, the folder and the archived areas — the last two only for the guard —
and exits 1, and only a second run with `--drop-attachments` reaches Minka's
422. The price is paid for the files a Minka that writes there would lose.

The round trip is safe: the `updatedAt` a read hands over is the column the
write is held against. What it cannot do is notice a change made **in the same
second as the read**: that change carries the moment that was read and passes
for it. Minka decided against microseconds for now, so every guarded write says
so in a `notice`, the help says it, and the skill says it where agents read
— after a write that matters, read the document back.

A refused write is 409 `documentChanged` with the document under `"document"`,
which becomes the `data` of the error, is printed for a person, and the `hint`
names the `--expect` to send next. An upload refuses the same way with
`uploadChanged` and the upload under `"upload"`.

## A title while the document is written together

A document can be written together on its page in Minka. A `PATCH` with a
`body` that differs from the stored one ends that co-editing, and what the
others typed and Minka has not saved into the text yet is lost. A `body` equal,
once cleaned, to the stored one counts as not named. A `PATCH` with a new title
and no different `body` never writes the text, and so Minka refuses it while
the document is written together — the co-editing holds something unsaved, or
took a step in the last 15 minutes: 409 `documentChanged` with the document
under `"document"`, guarded or not, and an `inNavigation` sent with it stays
unwritten too. Where the last step on the page was never saved, waiting does
not end it: the title is refused until somebody opens the page and saves,
resets the co-editing there, or a different text is written. The title and the
text that already stand are 200, as ever, and write the navigation. The
navigation alone, and a text alone, are never held back. The API does not say
whether a document is written together.

Minka sends the same code and the same message as for a stale guard, and the
`updatedAt` may not have moved, so `docs edit` tells the two apart by what it
sent ([C-203](../decisions.md#c-203)). It does not compare the body: a
different one is never held back.

- **A `--title`, and `--force` or an `--expect` the document still stands
  at:** nothing but the co-editing can have refused it, with or without
  `--body`. The error says the document is being written together on its page
  and that nothing was written — the title, the body where it was given, and
  the place in the navigation where it was given —, is `retryable`, and the
  hint says to run the same command again later. Refused still, the last step
  on the page may never have been saved: the hint names the document's page,
  where somebody saves or resets the co-editing. It advises neither another
  text, nor merging, nor an `--expect`: another text would end the co-editing,
  and the same `--expect` meets the same refusal.
- **A `--title` without `--body`, and an `--expect` the document has moved
  past:** either refusal is possible. The error names both, is not retryable,
  and the hint says to send the title again with the new `--expect`, without
  `--body`; refused again at that `updatedAt`, the document is being written
  together.
- **A `--title` with `--body`, and an `--expect` the document has moved
  past:** either refusal is possible. The error names both and is not
  retryable. The hint names the condition: if the body is the writer's own
  change, merge it and send it again with the new `--expect`, which ends the
  co-editing on the page and loses the others' unsaved typing. If only the
  title is the writer's change, send it with the text as it stands and the new
  `--expect`; refused again there, the document is being written together, and
  no different text is sent to get the title through.
- **A `--body` without `--title`:** Minka does not hold it back, so a 409 is a
  document written over since, with the advice to merge.

`docs edit` is the only command that sends a `PATCH` to a document. The help
of `docs edit` warns that a different `--body`, with `--expect` or `--force`,
ends the co-editing on the page and loses what others typed but did not save.

## Whom a new document reaches

`--audience` is required, and the CLI holds that word alone: `everybody`,
`chosen` or `nobody`, and anything else is a usage error before a request goes
out. Which people go with which audience is Minka's rule and stays there —
`notifyIds` under any audience but `chosen` is `notifyIdsWithoutChosenAudience`,
and `chosen` with nobody named is `notifyIdsMissing`. Both come back as exit 9
with a hint naming the flag to change. One rule in one place: a second copy here
would be a second thing to keep in step with a server that already answers it
([C-070](../decisions.md#c-070)).

`--notify` takes the ID of a person, `me`, an e-mail address or a name. A name
or an address is looked up among the members of the area the tool stands in:
the tool is read for its area, and the members of the area once, and
only where one is given. An ID and `me` go out without either read, and Minka
says what it thinks of them ([C-070](../decisions.md#c-070)).

A **client** of the area is a member, and being a member is not enough to be
told. An agent whose principal is a client counts as a client. `--notify`
naming either is refused with `personCannotSeeIt` wherever the document is not
shown to clients (E-199): it is shown only where the tool is shown to clients
**and** the topmost folder above the document is. A folder further down has no
say, and a new document at the top of the tool is shown to no client. Nothing
is written then, and nothing about the request can be mended — the person is
real, belongs to the area and may simply not hear of it, so the answer is to
name somebody else. The CLI does not try to tell a client apart: which tools
and folders an area shows its clients is decided in Minka on the web.

## Two kinds of entry, one flag

A document and an upload have addresses of their own, and the identifier of one
is 404 at the address of the other. The comment commands therefore take
`--document <documentId>` or `--upload <uploadId>`, exactly one of the two, the
way `uploads create` names its circle ([C-010](../decisions.md#c-010)).
Nothing is guessed and nothing is probed.

## The archive of a folder

An archived folder is in no list, and the entries below it go quiet with it:
readable, and closed to every write. Its inside **can** be listed by naming it
as `--folder`, and then the answer and every line of it says `archived: true`.
A write to an entry inside it answers `documentArchived` or `uploadArchived` —
`folderArchived` is the answer to writing something **new** into it, and to
taking an entry out of it on its own. `docs list --archived` names the folder;
what stands in it without being archived itself is not listed there.

## The refusals

`docs create` says what is wrong with the request before it meets the area:
the title, the body, the folder, the audience and the people named under it are
read first, so an archived area with an unknown folder answers
`folderUnknown`. Everywhere else `areaArchived` comes first, because there
the statement refuses before anything else can.

The people `--notify` names are met one at a time, in the order they were
given, and each is asked two things in turn: whether they belong to the area
at all, and whether the document is shown to them. So of one person
`personNotAnAreaMember` comes before `personCannotSeeIt`, and of a list the
first name that is refused decides which of the two the answer is.

Minka puts each person on the document's list as it meets them and passes over
whoever is on it already, the writer from the start. So **a person named twice
is told once**, and the CLI sends `--notify` as given without merging
repetitions. Somebody outside the area is `personNotAnAreaMember` however
often they are named.

| Answer | Command | Exit |
|---|---|---|
| 404 | every read and write, for what is unknown, foreign, hidden from a client, in the trash, or a draft | 2 |
| 404 | `docs uploads create <file>` reading the tool, before the file travels; `docs create --notify` and `posts create --notify` reading it for a name | 2 |
| — | `docs uploads create <file> --area` naming another area than the tool's, before the file travels | 2 |
| 415 `unsupportedMediaType` | unreachable: every write of this CLI sends JSON | — |
| 400 `malformedBody` | unreachable: a moment `--expect` lets through is one the server reads, and a `--blob` that is no ID exits 1 | — |
| 409 `documentChanged` | `docs edit --expect` against a document written over since; `docs edit --title`, without `--body` or with the text that stands, while the document is written together on its page, guarded or not; a title and a text that both equal the stored ones are 200 instead; retryable with `--force` or an `--expect` the document still stands at, not with an older `--expect` | 9 |
| 409 `sharedDraftWaiting` | `docs edit` with a title or a body, `docs versions restore` and `docs pictures replace` while changes on the document's page wait to be published; not retryable from the CLI | 9 |
| 409 `uploadChanged` | `docs uploads edit --expect` against an upload written over since | 9 |
| 422 `uploadTitleMissing`, `uploadTitleTooLong`, `uploadTitleHasControlCharacters` | `docs uploads edit`; of `docs uploads create`, all but an empty title, which exits 1 before anything goes out | 9 |
| 422 `uploadDescriptionTooLong`, `uploadDescriptionNotReadable` | `docs uploads create`, `docs uploads edit` | 9 |
| 422 `fileUnknown` | `docs uploads create`, for a file swept, never stored, of another area or somebody else's — one answer for all | 9 |
| 422 `fileInUse` | `docs uploads create --blob` naming a file of one's own that stands in an upload or a text; `docs uploads versions create --blob` naming one that stands in an upload, a text or an earlier version, of the same upload included | 9 |
| 404 | `docs versions list`, `docs versions show`, `docs uploads versions list` and `docs uploads versions create`, also for a client of the area shown the entry; a version of another document | 2 |
| 409 `uploadChanged` | `docs uploads versions create --expect` against an upload written over since | 9 |
| 422 `fileUnknown` | `docs uploads versions create`, as for `docs uploads create` | 9 |
| 422 `uploadArchived` | `docs uploads versions create --blob` for an upload of the archive or below an archived folder; with a file the command exits 9 itself before the file travels | 9 |
| 422 `contentTypeMismatch`, 413 `tooLarge` | `docs uploads create <file>`, storing it, as `uploads create` | 9 |
| 422 `documentTitleMissing`, `documentTitleTooLong`, `documentTitleHasControlCharacters` | `docs create`, `docs edit` | 9 |
| 422 `documentBodyTooLong`, `documentBodyNotReadable` | `docs create`, `docs edit` | 9 |
| 422 `decisionBlockInvalid` | `docs create`, `docs edit` with a block naming what the area has not got, or more than 20 blocks; after the length of the body, before everything after it; never on a locked document. Minka's message names the attribute, the hint where the IDs come from | 9 |
| 422 `documentLocked` | `docs edit` writing the title or the body of a locked document, from the edit after the length of the body and the archive (its blocks go unchecked), before `--expect`; `docs versions restore` of a locked document, after the archive; `docs lock` of a locked document, after the archive; the hint names `docs unlock` | 9 |
| 422 `documentNotLocked` | `docs unlock` of a document that is not locked, after the archive | 9 |
| 404 | `docs lock`, `docs unlock` for a client of the area, before every other refusal; `docs lock` of a document that has no newest version | 2 |
| 422 `documentAudienceMissing` | unreachable: the audience is held here | — |
| 422 `notifyIdsMissing`, `notifyIdsWithoutChosenAudience` | `docs create --audience` and `--notify` that do not go together | 9 |
| 422 `personNotAnAreaMember` | `docs create --notify` naming somebody outside the area | 9 |
| 422 `personCannotSeeIt` | `docs create --notify` naming a client of the area or an agent of one, for a document the clients of it are not shown | 9 |
| 422 `folderUnknown`, `folderArchived` | `docs create --folder`, `docs uploads create --folder`, `docs folders create --folder`, every `move --folder` | 9 |
| 404 | `restore` of an entry not in the trash by itself, below a folder out of use, or a draft; `restore`, `unarchive` and `docs versions restore` for a client; `delete` and `archive` of somebody else's for a client | 2 |
| 422 `folderArchived` | `delete` below an archived folder; `unarchive` of an entry archived with a folder above; a folder's `archive`, `edit` and `move` where it or a folder above is archived | 9 |
| 422 `documentNotArchived`, `uploadNotArchived`, `folderNotArchived` | `unarchive` of an entry not in the archive | 9 |
| 422 `folderIntoItself` | `docs folders move` into the folder itself or one below it | 9 |
| 422 `folderIdMissing` | unreachable: every `move` names its place | — |
| 422 `toolUnknown` | `move --tool` naming a tool of an area you are not on the team of, of the template library, of another organization or not in use | 9 |
| 422 `folderUnknown` | `move --tool --folder` naming a folder the tool `--tool` names has not got | 9 |
| 422 `entrySharesFiles` | `move --tool` into another area of an entry with a file also held by something that stays | 9 |
| 422 `neighborsAcrossTools` (before E-606 `neighboursAcrossTools`) | unreachable: `--after` and `--before` do not go with `--tool` | — |
| 404 | `move --tool` into another tool for a client of the entry's area | 2 |
| 200 outside the tool `--tool` names | `move --tool` against a Minka that reads no `toolId` and moved the entry within its own tool | 7 |
| 422 `folderTitleMissing`, `folderTitleTooLong`, `folderTitleHasControlCharacters` | `docs folders create`, `docs folders edit` | 9 |
| 400 `malformedBody` | unreachable for `docs folders create`: `visibleToClients` goes out as a boolean | — |
| 422 `documentArchived`, `uploadArchived` | every write on an archived entry, or under one, comments and their reactions included, `archive`, `move` and `docs versions restore`, and a folder above the entry counts — but v0.41.0 changes and removes one's own comment below an archived folder; `delete` takes an archived entry, `unarchive` brings it back | 9 |
| 422 `areaArchived` | every write; on `docs edit`, `docs uploads edit` and the comments before the codes above but after the title, the description and the moment of `--expect`; on `docs create` after the title, the body, an unknown folder (but before an archived one), the audience and `notifyIdsMissing` / `notifyIdsWithoutChosenAudience`, and before `personNotAnAreaMember` and `personCannotSeeIt`; on `docs uploads create` with a file when storing it, after the whole transfer, and with `--blob` before `fileUnknown` and again before `fileInUse` | 9 |
| 404 `variantNotAvailable` | `uploads download --variant` of the file of an upload, as for any file | 2 |
| 422 the comment codes | `docs comments …`, as under a card | 9 |

## Keeping a tool in order

Minka runs the web's handler for each of these writes, so its statement
decides who may: the team may do everything; a client of the area puts into
the trash and the archive only what they made, may make, rename and move, and
brings nothing back — no restore, no unarchive, no version (E-298). Each
refusal of a client is the 404 of something that is not there, and the hint of
every such 404 says so beside what else it can mean.

The three kinds take the same five writes, each in the group of its kind
([C-130](../decisions.md#c-130)): an ID of one kind is 404 at the address of
another, as for the comments, and a group per kind is what keeps a command from
reading it as the wrong one.

- `delete` takes the entry into the trash of its area, from the tool or from
  its archive, a folder with everything in it; `data` is `{id, deleted: true}`,
  as for a card. Below an archived folder it is 422 `folderArchived`: what
  stands there is not taken out on its own.
- `restore` brings back only what went into the trash by itself, below folders
  in use. What went in with its folder keeps its own state and comes back with
  the folder; one whose folder lies in the trash or the archive is 404, and the
  trash names that under `blockedBy`. `trash list` says `restorable` for each
  line; its breadcrumbs name the restore of each kind it holds one of.
- `archive` and `unarchive` answer with the entry, whose `archived` says where
  it stands. One archived together with a folder above it comes back only with
  that folder: 422 `folderArchived`, and the archive of the tool marks it
  `archivedWithAFolderAbove`.
- `move` takes `--folder <folderId>` or `--top-level`, exactly one, and the
  CLI refuses neither and both before a request goes out. The top level travels
  as `"folderId": null`; a body without the field is `folderIdMissing`, which
  this CLI never sends. The entry lands first among its kind in a place
  ordered automatically and last in one arranged by hand. A move to where the
  entry stands, without a neighbour, writes nothing and answers 200, so the
  answer cannot tell a move from none. `--after` and `--before` are below.
- `move --tool <toolId>` sends `toolId` beside `folderId`, which then names a
  folder of that tool or, as null, its top ([C-162](../decisions.md#c-162)).
  The entry keeps its ID, takes everything below a folder along (the trash and
  the archive included) with versions and comments, and lands first among its
  kind there, last in a place arranged by hand. Everything that moves is
  hidden from clients; whoever is not a member of the target area loses
  subscription and notifications; a label stays only if it belongs to the
  target area, area-wide or of the target tool, so across areas every
  label comes off and within one the old tool's do. The answer is the entry as
  its own address reads it, in its new place. `--tool` naming the entry's own
  tool is a move within it, as Minka reads it. `--after` and `--before` do not
  go with `--tool`: exit 1 before a request ([C-163](../decisions.md#c-163)).
  A move with `--tool` draws a `notice` with what a move into another tool
  does, and an answer that does not stand in the tool `--tool` names is exit 7
  ([C-164](../decisions.md#c-164)). Against a Minka that does not move
  entries between tools yet, `--tool … --top-level` moves the entry within its
  own tool, which the CLI reports as exit 7 afterwards; every folder of another
  tool is `folderUnknown` there.
- `docs folders create` answers 201 with the folder in the shape of `docs
  list --folder`, its ID under `folder.id`. `visibleToClients` counts only at
  the top of the tool, in an area open to clients, from the team, and a
  client's own folder at the top is shown to clients anyway. No answer says
  whether it counted, so `--visible-to-clients` beside `--folder` draws a
  `notice` that it does not, and goes out as given. `docs folders edit` needs
  `--title`, `--book` or `--no-book`: a call without any writes nothing on
  Minka's side, so the CLI refuses it as a call that changes nothing. It sends
  only what is given.
- `docs versions restore <documentId> <versionId>` writes what the version
  said, title and body, as the newest version, and tells nobody. A version that
  says what the document says already answers 200 and adds none; the CLI cannot
  tell that answer from a write.
- `docs list <toolId> --archived` reads `GET files-tools/{id}/archive`: what
  went into the archive itself, at any depth, the one archived last first,
  unpaged; what lies below a folder in the trash is not in it. It does not go
  with `--folder`.

The hints name the write that helps, and one code can mean another folder to
another write: `folderArchived` is the folder above the entry to `delete` and
`unarchive`, the entry or a folder above it to a folder's `archive`, `edit` and
`move`, and the target to a document's or upload's `move` and to `create`.

Minka refuses in this order. Every write first finds the entry at its address
(404, a draft and an outsider included; for `restore` an entry in the trash by
itself, for the team), and reads the body where it takes one. Then:

- `delete`, `archive` and `unarchive` learn why the statement wrote nothing
  only afterwards: `areaArchived`; then, for `unarchive`, a client (404),
  the entry not archived (`…NotArchived`) and a folder above archived
  (`folderArchived`); for `archive` the entry archived itself or through a
  folder above (`documentArchived`, `uploadArchived`, `folderArchived`); for
  `delete` a folder above archived (`folderArchived`); then 404, which for
  `delete` and `archive` is a client and somebody else's. `restore` asks
  `areaArchived`, then a folder above out of use (404).
- `move`: an archived entry (`areaArchived`, then its own code), the field
  (`folderIdMissing`, a body Minka cannot read), a target it does not know
  (`folderUnknown`), then `areaArchived`, and only then an archived target
  (`folderArchived`), `folderIntoItself` and the place it stands already (200),
  so an archived area refuses a move to where the entry stands as well.
  A `toolId` that is no string is 400 here too.
- `move` with `toolId` of another tool: an archived entry as above, before the
  body; the body (415, 400, a `toolId` that is no string); a client of the
  entry's area (404); a `toolId` that is no ID, a tool the person does not
  reach as one of the team, of the template library, of another organization
  or not in use (`toolUnknown`); `previousEntryId` or `nextEntryId`, even null
  (`neighborsAcrossTools`); then the field (`folderIdMissing`, 400), a folder
  the target tool has not got (`folderUnknown`), an archived target folder
  (the target's `areaArchived`, else `folderArchived`); then
  `areaArchived` of the entry's area and of the target's; and last what
  the move meets: `bookWithinABook`, `entrySharesFiles` (across areas, a
  file of what moves also held by something that stays), 404 for the rest.
- `docs folders create`: the tool (404), the title, the folder above
  (`folderUnknown`; an archived one is `areaArchived` in an archived
  area and `folderArchived` otherwise), `visibleToClients` that is no
  boolean (400), then `areaArchived`. An archived folder given to `docs
  create` and `docs uploads create` is answered the same way. `docs folders edit`: the folder (404), the
  title, then `areaArchived` and `folderArchived`.
- `docs versions restore`: the document (404), a client (404), a version ID
  that is none or one the document has not got (404), then `areaArchived`
  and `documentArchived`.

## Books and the order of a place

Each place — the top of a tool and every folder — orders itself, and a folder
does not take the order of the one above it (E-302). `automatic` shows
folders, then documents, then uploads, each newest first; `manual` mixes the
three in an order set by hand. Every answer in the shape of `docs list`
carries `order`, `entries` (`[{kind, id}]` in the order shown), `isBook` and
`book`, the book the place belongs to, itself or one above; `folders[]` carry
`isBook` and `documents[]` `inNavigation`. Arranged by hand, the text view
lists one mixed list in the order of `entries`, each line naming its kind,
because three lists by kind would lose the order; ordered automatically it
keeps the three lists. A Minka that sends no `order` is read as automatic, one
that sends no `inNavigation` as listing the document, and the text says
nothing about either.

- `docs order <toolId> automatic|manual [--folder <folderId>]` is `PUT
  files-tools/{id}/order`. Manual keeps the order shown a moment before;
  automatic drops the order set by hand and the automatic one comes back
  unchanged. A place that orders so already answers 200 the same. Any other
  word is exit 1 before a request, so `orderUnknown` is unreachable. A new
  entry in a place arranged by hand goes to its end, and so does one moved in
  without a neighbour.
- `move --after <entryId>` and `--before <entryId>` send `previousEntryId`
  and `nextEntryId`; they exclude each other, and each is checked as an ID
  before a request, so `entryPlaceUnknown` is unreachable. Minka places the
  entry right behind the previous neighbour, or where that does not stand in
  the place, right before the next one, and where neither does, first. The
  answer of a document or an upload does not say where it landed, so the
  summary says what was asked. A place ordered automatically refuses a
  neighbour with `folderOrderAutomatic`.
- `docs folders edit --book` and `--no-book` send `isBook`; the two exclude
  each other. Marking arranges the book and every folder in it by hand, in the
  order they showed, and a folder made in a book or moved into one is arranged
  by hand as well; unmarking leaves every order as it is. A folder below a
  book, or one holding a book at any depth, the trash included, cannot become
  one, and a book or a folder holding one does not move into a book:
  `bookWithinABook`. Setting the mark a folder has already answers 200.
- `docs book <folderId>` is `GET files-folders/{id}/book`, for any folder of
  the book, and passes Minka's tree through as `data`: chapters
  `{id, title, order, entries, appUrl, kind}`, pages
  `{id, title, inNavigation, updatedAt, version, appUrl, kind}` (`version`
  the number of the newest version, `null` for a client; a Minka before
  either sends neither), folders in use and published documents in use, no
  uploads, not paged. The text does not show `updatedAt` or `version`. An entry of any other kind, which
  a later Minka may send, is left out of the text and the counts, and out of
  `docs export`; `--json` carries it as sent. A book in the archive is read; a
  folder in no book, and a book a client is not shown, is 404. The text view
  indents the tree, each line shaped as one of `docs list`, a chapter ending
  in a slash, and marks a chapter ordered
  automatically and a page out of the navigation.
- `docs edit --in-navigation` and `--not-in-navigation` send `inNavigation`;
  the two exclude each other. A document in no book takes it too, and a
  `notice` says it counts once the document is in one. A PATCH that carries
  only the navigation, or only the mark, writes only the flag: no title or
  body, no version, `updatedAt` as it was, and never 409 (from the Minka
  release that carries #494). So the guard of `docs edit` stands over the
  title and the body alone: the navigation alone asks for neither `--expect`
  nor `--force`, and sends `--expect` where it is given. A 409 over the title
  or body leaves the navigation as it was, also one over a title while the
  document is written together.
- A Minka that does not know books takes `isBook` and `inNavigation` with
  200 and writes neither, so the commands hold the answer against the
  request: a folder whose `isBook` is not what was asked, or a document
  without `inNavigation`, is exit 7 (`api_error`) with the answer as `data`,
  and the message says whether the rest of the change went through.
- `--book`, `--no-book`, `--in-navigation` and `--not-in-navigation` take no
  value: given as `=false`, which would read as not given at all, they are
  exit 1. A neighbour that is the entry itself is exit 1 as well: Minka takes
  the entry out of the order before it looks for the neighbour and would put
  it first without a word.
- The mark, the navigation and the order are the team's: a client gets 404,
  for `docs edit` with `inNavigation` also where the call changes the title or
  the body. The hints of these 404s say so.

Minka refuses the mark of a folder in this order: the folder (404), `title`
that is no string (400), `isBook` that is no boolean (400 `malformedBody`;
an explicit null 422 `isBookNotABoolean`), a client (404), `areaArchived`,
`folderArchived`, `bookWithinABook`, and only then the title. The navigation
of a document: the document (404), the title, the body, `expectedUpdatedAt`,
`inNavigation` that is no boolean (400 `malformedBody`; null 422
`inNavigationNotABoolean`), a client (404), and for an archived document
`areaArchived` and `documentArchived`. `PUT …/order`: the
body (400), the tool (404), `orderUnknown`, the folder (`folderUnknown`; an
archived one `areaArchived`, then `folderArchived`), `areaArchived`, a
client (404). A move with neighbours, after the target: `entryPlaceUnknown`,
`areaArchived`, `folderOrderAutomatic`, then `folderIntoItself` and, for a
folder that changes its place, `bookWithinABook`.

| Answer | Command | Exit |
|---|---|---|
| 404 | `docs book` for a folder in no book; `docs order`, `docs folders edit --book`/`--no-book` and `docs edit --in-navigation`/`--not-in-navigation` for a client | 2 |
| 422 `bookWithinABook` | `docs folders edit --book`, `docs folders move` | 9 |
| 422 `folderOrderAutomatic` | every `move --after`/`--before` into a place ordered automatically | 9 |
| 422 `folderUnknown`, `folderArchived` | `docs order --folder` | 9 |
| 422 `orderUnknown`, `entryPlaceUnknown`, `isBookNotABoolean`, `inNavigationNotABoolean`; 400 `malformedBody` | unreachable: the CLI checks the word and the IDs and sends booleans | — |
| 200 without the mark or the navigation | `docs folders edit --book`/`--no-book`, `docs edit --in-navigation`/`--not-in-navigation` against a Minka without books | 7 |

## Exporting a book or a folder

`docs export <folderId> --out <dir> [--format markdown|html] [--read-all] [--tool <toolId>]
[--force]` writes what stands in a folder into a directory, for an agent or a
reader who wants the files at hand ([C-135](../decisions.md#c-135),
[C-136](../decisions.md#c-136)).

**Reading.** The folder is read with `GET files-folders/{id}`, which says
whether it is a book or stands in one, and its whole tree with `GET
files-folders/{id}/tree`: two requests for any folder, however deep. The tree
of a book's folder is read the same way, not with `…/book`, because only
`…/tree` starts at the folder named and carries the uploads. A chapter is
exported with what lies below it; a reference to a page of the book outside
the chapter then keeps its address in Minka. A folder in the archive is
exported with what is in use in it. Then every page not taken from the
manifest (below) is read with `GET documents/{id}`, four at a time, and the
files are downloaded the same way with `GET uploads/{blobId}/original` — the
address the tree names as an upload's `downloadUrl`, built here from the
file's ID, so the token goes only where the CLI sends every request. Nothing
else goes out. A page gone between the tree and its body (404) is left out,
named in `gone` and in a notice.

**An older Minka.** A Minka without the tree of a folder answers `GET
files-folders/{id}` with a page of its web (a 404 that is no JSON), and only
then does the export fall back: it asks for the folder as a book (`GET
files-folders/{id}/book`), and a folder in no book (404) is walked through its
tool with `--tool`, one `GET files-tools/{toolId}/entries?folderId=` per
folder; without `--tool` that is exit 2 with a hint that names it. A book of
such a Minka carries no uploads and no versions, so it is exported without
uploads and every page is read on every run. Against a Minka with the tree,
`--tool` is checked as an ID and not used. Where neither the book nor a tool
reaches the folder, the message says that the host answers as a Minka
without the tree and finds no book for it.

The manifest names how the folder was read, `readFrom` (`tree`, `book` or
`walk`). An export read from a tree is not brought up to date from a host
that answers as a Minka without it: one such answer may come from something
in front of Minka, and taking it would drop the uploads of a book. The run
is refused (exit 1) before it writes anything, and `--force` exports the way
such a Minka allows.

**What it holds.** Folders in use, published pages in use and uploads in use,
in each folder's order; drafts and what lies in the archive are left out. A
book is exported with the uploads in its chapters, though its readers' web
pages do not show them: a page that refers to one then links to the file.

**The tree.** A folder is a directory, a page a file, an upload its file, and
every directory holds an index, `README.md` (`index.html` in HTML): the
name GitHub, GitLab and every file browser open first, and the one an agent
looks for. The index lists what stands in the directory and below it, in
Minka's order, as relative links; a page out of the navigation of its book is
marked `(not in navigation)`, an upload `(file)`. Its frontmatter names
`title`, `id`, `appUrl`, `kind` (`book`, `chapter` or `folder`), `order` and,
in a book, `book` and `bookId`.

**Names.** A name is the title as the slug of a heading's anchor without the
`h-` — lower case, umlauts spelled out, accents dropped, every run of other
characters one dash, cut at 80 bytes — so it holds only letters, digits and
dashes: no name is a path, starts with a dot, or differs from another in case
alone, and a reader can guess it from the title. A title without a letter or
digit is `untitled`. Within one directory the pages, folders and uploads share
the names, each taken once as a case-insensitive file system compares them;
`readme`, `index` and the device names of Windows are taken from the start.
The first entry in Minka's order gets the title, the next `-2`, `-3`. A name
an earlier run gave stays with its entry while its title still gives it and
nobody took it first, so a new page of the same title put in front takes the
next free name instead of moving the others. An upload keeps the extension of
its file, in lower case.

**A page.** In Markdown (the default) a page is a frontmatter (`title`, `id`,
`appUrl`, `inNavigation`, `updatedAt`), the title as `#`, and the body as
`docs show` writes it, with the shapes of a document as
[Rich text](rich-text.md#the-shapes-of-a-document) writes them. In HTML it
is the stored HTML in a minimal page: the same fields as `meta` elements and
`link rel="canonical"`, the title as `h1`, no script and no style.

- **Decisions blocks** carry their marker and right below it their rows, the
  quote `docs show` prints after the body, in HTML the marker as a comment
  and the rows as a quote ([C-200](../decisions.md#c-200)): an export is read
  as files, where the marker alone shows nothing. A page with its rows sent
  back with `docs edit` is refused; the marker alone goes back.

- **Headings** carry the anchors Minka's page gives them (E-304), counted over
  every heading of the body in document order, as `search` names them. In
  Markdown the anchor is `<a id="h-…"></a>` on the line above the heading:
  GitHub (which prefixes and resolves it), VS Code, pandoc and the
  static site generators honour an `id` in raw HTML, while `{#h-…}` is read by
  a few of them only and the heading's own slug differs from Minka's. It is
  the form this repository's documentation uses for its own anchors. In HTML
  the anchor is the `id` of the heading.
- **Files hanging in a page** are downloaded beside it, into
  `<page>.assets/`, named after the file and counted on where two meet; a
  picture becomes an image, any other file a link, both with the caption or
  the file's name as words. The handle of a file is its ID, two dashes and a
  signature, and the ID is looked up in the page's `attachments`; a file the
  page no longer lists stays as `docs show` shows it. One directory per page
  keeps a page and its files together, and no name of an entry holds a dot, so
  no entry is ever called so.
- **References and links.** A reference to a page or an upload of the export,
  and a link to the page of a page, an upload or a folder of the export or to
  its `/go/item/…` on the host signed in to, becomes a relative link to its
  file — at the section a reference names in `anchor`, or a link in its
  `#h-…`; a reference's words are the title of its target in the tree. A
  page is found under `/areas/…` and under `/projects/…`, the address an
  older Minka gives it.
  Anything else keeps its address in Minka: as `docs show` writes it in
  Markdown, as a link with the title in HTML, and a target the reader cannot
  open as Minka's words for it.

**Again into the same directory.** The directory keeps `.minka-export.json`:
the host, the folder, the format, every file the export wrote with the
SHA-256 of its bytes, the ID it stands for and, for a downloaded file, the
file of Minka; the directories it made; and under `pages` the body of every
page as read, with its `updatedAt`, its `attachments` and the `version` and
`updatedAt` the tree named when it was read. A run holds a lock while it
works, so a second run into the same directory is refused at once. The lock
lies beside the config file, in `export-locks/`, named after the directory
itself, its device and inode, so that every name of one directory — through
a link, in another case or another Unicode form on a file system that takes
them as one — meets the same lock; it stays there, as every lock file of
minka does, because taking it away would let two runs hold a lock each.
Nothing of a run that wrote nothing is left in the directory.

**What a run reads again** ([C-136](../decisions.md#c-136)). A run reads the
folder and the tree again, and takes a page from the manifest instead of
reading it where the tree names the same `version` and `updatedAt` as when it
was read and every reference in its body leads to a page or an upload of the
export. Every change of a page's title or body makes a new version (E-223),
and the body kept is at least as new as the version named, since the tree is
read before the pages. A reference that leads elsewhere — a card, a post, a
page outside the export — carries the title and address Minka gives it when
the page is read, which change without the page, so such a page is read on
every run, and so is one that refers to a page gone when it was read. A page
with a decisions block is read on every run as well: its rows change without
it. Every
page's file is rendered anew from its body, on every run and against this
run's tree: title, address and navigation come from the tree, and a
reference into the export takes the title of its target from the tree too.
So a page follows a page it refers to that was renamed or moved without
being read itself, and a file that went missing or was changed by hand is
written from the body kept, as the rules below allow. A client of the
area is told no versions: every page is read on every run, and the
manifest keeps none. `data.documentsRead` counts the pages read.

The limit: every edit makes a version, a maintenance rewrite of the stored
texts on the host (`./flow richtext:tidy`, E-297, or a later migration of the
markup) does not, and a page kept from before stays as it was read.
`--read-all` reads every page again, whatever the manifest keeps, and keeps
what it read for the next run; everything else of the run, the manifest's
rules on what is the export's included, is as ever. The pages carry a format
number of their own, `pagesFormat`: pages in another format, or without one,
are read as none, and the manifest is held as ever.

A file is written only where its bytes differ. A downloaded file whose file
of Minka is the same and whose bytes are those written is not fetched again:
a file of Minka never changes, and an upload given another file names
another one, so the upload's `updatedAt` adds nothing. What the manifest names
and this run no longer writes is removed, and a directory of the export left
empty with it; one still holding something stays and is tried again next
time. A directory of the export in the place of a file of the plan — a
chapter whose name an upload without an extension takes — goes first, where
it holds nothing but files of the export that go. A run in the other format
replaces the files of the first.

A new file gets the mode any program gives one, `0666` less the umask, and a
new directory `0777` less the umask; a file written over keeps the mode it
has.

**What is never touched.** Everything is read and every path checked before
the first file is written, and a refusal writes nothing (exit 1):

- a path the run would write, or a directory it would make, where something
  stands that the manifest does not name — a file of somebody else is never
  written over, `--force` or not; the paths are in `data.paths`;
- a file of the manifest whose bytes are no longer those written, to be
  written over or removed — somebody changed it; `--force` writes over it or
  removes it;
- a directory that holds anything and no manifest — `--force` exports beside
  what is there, which stays untouched;
- a manifest of another folder or another host — each export has a directory
  of its own, since a run removes what its folder no longer holds;
- a manifest read from a tree, against a host that answers as a Minka
  without one — `--force` exports the way such a Minka allows;
- a manifest that names a path that is not a clean relative path inside the
  directory, or that this minka cannot read — nothing it names is touched.

A link is never followed: a file or directory of the manifest behind a link,
or no longer a file, is left alone and given up, and a file is written by
renaming a temporary file into its place, which replaces a link rather than
writing through it.

Once the checks are through, the manifest names every file of the plan
before the first is written: a file it knew keeps the hash it was written
with, a new one has none yet. A run that fails halfway — a download, the
disk — or is killed, leaves nothing the manifest does not name, and the next
run carries on, without `--force` where no such file landed. A file
without a hash is the export's while it is not there, or, a page or an
index, while its bytes are those the plan writes. Anything else there may be
the broken run's or a person's: the run is refused as for a file changed
since, and `--force` writes over it or removes it. Such a file stays in the
manifest while it lies there, and a directory in a file's way that holds one
stays. A file whose bytes are those the plan writes is no change, whatever
hash the manifest names. Where a manifest was there before, the next run
also removes the temporary files a broken run left in the directories of the
export. A run that fails removes nothing. A download that
breaks off is the network's failure (exit 6); one that cannot be written is
`config`.

**Output.** `data` names `out`, `folderId`, `title`, `isBook`, `book`,
`format`, the counts of `folders`, `documents`, `documentsRead`, `uploads`
and `assets`, the paths `written` and `removed`, the count `unchanged`, `gone`
and `manifest`; the summary says what was exported where and the three
counts, the text adds the pages read, every path written (`+`) or removed
(`-`) and the index to start at.
Breadcrumbs: the same export again, `docs book`, `docs show`. A file that
cannot be written is `config`, exit 1; a refusal, the lock held included,
`usage`, exit 1.

## What a list promises

Nothing here is paged and nothing is silently cut, so a short list is the whole
list. `entries` reaches one folder deep: going down means calling again with a
folder. The order is the web's own, neither alphabetical nor by date, set by
hand or automatic, and the CLI passes it through. `lead` is the first 240 characters of the body
without markup, cut where the count runs out and not at a word.
