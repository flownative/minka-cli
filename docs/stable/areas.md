# Areas

An area carries a **name**, a **description** and a **category**, and is in
use or archived. `areas list` reads them; `areas create` starts an
area, `areas edit` renames it and changes its description
([C-093](../decisions.md#c-093)). `people add` and `people remove` keep its
members, `tools …` its tools of every type, `areas pictures …` its logo and
banner. Archiving an area, putting it back in use, letting clients in,
bringing a tool back from the trash and choosing the color, emoji or icon of
an area are done on the web.

Everything here was read in Minka's code — `ProjectsApiController`,
`ProjectListItemResource`, `ProjectName`, `ProjectDescription`,
`RenameProjectHandler`, `DbalProjectRepository::rename`,
`ProjectQueryService::isArchivedFor` and `RenameProjectTest`.

## What a read hands over

`GET areas` lists the areas in use the person is a member of, each as
`id`, `name`, `description`, `status` (`active` or `archived`), `appUrl`,
`category` and `pictures`; `?status=archived` lists the archived ones instead. The text view
of `areas list` shows the identifier, the name and the status, and a column
CATEGORY where at least one area is filed under a category. The
description is in `--json`, and the text of `areas edit` prints it after a
change.

## What an edit sends

`PATCH areas/{areaId}` takes `name`, `description` or both. The CLI sends
only the flags given: a field left out — and one sent as `null` — stays as it
stands, and Minka writes only what is named, so a rename does not undo a
description somebody else wrote meanwhile. There is therefore no `--expect`:
the one write that could overwrite another's is the very field one names.

The **description is plain text**, a sentence or two on what the area is
about. Minka stores it as sent, trimmed, and shows it as text: no Markdown is
converted, no HTML is kept as markup, nothing becomes a mention or a
reference, and no guard over files applies. `-` reads it from stdin, and
`--description ""` empties it.

The **name** is one line: trimmed, at most 200 characters, no control
character. An empty name is refused, never read as "leave it".

An edit with neither flag is a usage error (exit 1) before any request: Minka
would answer `nothingToChange`.

The answer is the area as `GET areas` lists it.

## Who may, and the order of the refusals

Only the **team** of an area renames it. A **client** of the area is
refused with the same 404 as somebody who is not in the area, byte for
byte; the hint of the 404 names both.

Minka checks, in this order:

1. The area: an address that is no identifier, an area the person is not
   a member of and an area the person is a **client** of are 404.
2. The body: 415 `unsupportedMediaType`, 400 `malformedBody` (not JSON, not an
   object, a field that is no string).
3. 422 `nothingToChange`, when neither field is named.
4. The name: `areaNameTooLong`, `areaNameHasControlCharacters`,
   `areaNameMissing`.
5. The description: `areaDescriptionTooLong`.
6. An archived area is 422 `areaArchived`.

So somebody outside an area, and a client of it, learn nothing but the 404,
whatever the body says. The CLI reaches none of the 400 and 415 cases, and
none of an address that is no identifier: it checks every ID before a request.

A Minka older than this address answers with a 404 page of its web, which is
no JSON, instead of the 404 of its API. `areas edit` tells the two apart by
the body: for such a page it says that the host cannot rename or describe an
area, since the hint of the API's 404 would tell a member they are none.

## Starting an area

`areas create` sends `POST areas` with `name`, and `description` and
`category` where their flags are given; `--name` is required, or exit 1
before any request. The name and the description follow the rules of an edit.
The **category** is a name of the organization's list, compared without case
and answered as the list writes it; a name the list does not hold is 422
`areaCategoryUnknown`, and no area is started. The list itself is kept
on the web and has no address in the API; the hint says so, and that
`areas list` shows the categories your areas are filed under. A new
area has no tools and does not work with clients.

The creator is the first member. An **agent** starts the area together
with the person it acts for, who joins it as well. A client of the
organization, and an agent acting for one, are refused with 403
`organizationTeamOnly` (exit 4). Minka checks the name, the description and
the category before it asks who starts the area.

The answer is 201 with the area as `GET areas` lists it, with its
`category`: the name it is filed under, or null. A client of an area is
always told null. The text view of `areas list` shows a column of the
category where at least one area is filed under one.

## Members

`people add <areaId> <personId>` sends `POST areas/{areaId}/people`
with `personId`. The answer is the member as `people list` lists them: 201
where they are new, 200 where they were in already. The summary says which,
naming the person.
Minka checks, in this order:

1. The area: one the person is not in, and one they are a client of, are
   404.
2. The body; no `personId` is 422 `personIdMissing`.
3. A `personId` that is no UUID is 422 `personNotAnOrganizationMember`.
4. Somebody in already is 200, also in an archived area.
5. An ID of nobody, or of somebody outside the organization, is 422
   `personNotAnOrganizationMember`.
6. An archived area is 422 `areaArchived`.
7. `agentRetired` for an agent that left service, `areaWithoutClientAccess`
   for a client of the organization and an area that does not work with
   clients, `principalNotAnAreaMember` for an agent whose human is not in
   the area.

`people remove <areaId> <person>` sends `DELETE
areas/{areaId}/people/{personId}`. The person is given as for `cards
assign`: by ID, as `me`, by e-mail address or by name, looked up among the
people of the area; an ID no member has goes to Minka as it is. `me` is how
one leaves an area. The agents acting for the person go with
them. Anybody may leave, an archived area and one they are a client of
included. Minka answers 204, or in this order: 404 for an area the person is
not in and for somebody not in the area; 422 `areaArchived` for taking
out somebody else from an archived area; 404 for a client who names
somebody else; 422 `lastAreaMember` where no other human of the team would
stay. The summary names the person taken out, by name where the people of the
area give one; the area is in `--json` as `areaId`.

## Tools

The tools of an area, of every type, are one resource:
`areas/{areaId}/tools`. A tool carries `id`, `areaId`, `type`,
`title`, `position` and `appUrl`. The **type** is one of `board`, `chat`,
`posts`, `todos`, `checkins`, `files`, `forwards`, `calendar` and
`decisions`. The **position** counts from 1 the tools the reader sees: a tool
out of use or in the trash is not listed, nor is a type only a newer Minka
knows, and a client sees only the tools shown to clients. An archived area
still lists its tools.

Every command on one tool takes `<areaId> <toolId>`, the two IDs of the
address ([C-189](../decisions.md#c-189)); a tool is found among those the
area lists, so one out of use is 404.

- `tools list <areaId>` lists them in the order of the area page: the
  position, the type, the ID and the title.
- `tools add <areaId> --type <type> --title <title>` puts a new tool at the
  end, filled as the web fills it: a board with its system columns, Posts
  with the default categories. Both flags are required, or exit 1. The type goes
  as typed ([C-187](../decisions.md#c-187)): Minka refuses another, one in
  capitals and `forwards`, which only an import brings, with
  `toolTypeUnknown`, and its message names the types it takes; the CLI keeps
  no list of them. The answer is 201 with the tool as listed.
- `tools rename <areaId> <toolId> --title <title>` renames a tool of any
  type, `forwards` included; without `--title` it is exit 1, where Minka
  would answer `nothingToChange`.
- `tools move <areaId> <toolId> [--after <toolId> | --before <toolId>]`
  sends `previousToolId` or `nextToolId`, and with neither flag `{}`, which
  puts the tool in front ([C-188](../decisions.md#c-188)). Both flags, or the
  tool itself as its neighbour, are exit 1 before any request. A neighbour
  that is no other tool the area lists is 422 `toolPlaceUnknown`. The
  answer is the tool with its new position.
- `tools trash <areaId> <toolId>` puts the tool and everything it holds in
  the trash of the area: 204, a second time 404. `trash list` shows it as
  kind `tool` with its `toolType`, not restorable: only the web brings it
  back. The summary names the tool by its ID, as `todolists trash` does: Minka
  answers the trash with no body, and a read of the tools only for the summary
  is not worth a request.

A title is one line of at most 200 characters: `toolTitleMissing`,
`toolTitleTooLong` and `toolTitleHasControlCharacters`. For every write Minka
checks the area (404 for an outsider and for a client, before anything
else), the tool, the body, the type, the title and the neighbour, and then
whether the area is archived (422 `areaArchived`).

## Logo and banner

An area shows a logo and a banner, each with a variant for dark mode: four
**places**, named `logo`, `darkLogo`, `banner` and `darkBanner` in an answer.
A command names one place as `<kind>` (`logo` or `banner`) and `--dark`
([C-232](../decisions.md#c-232)); another kind is exit 1 before any request,
where Minka would answer a 404 that reads like a missing area.

- `areas pictures show <areaId>` sends `GET areas/{areaId}/pictures` and
  prints each place with the ID of its picture and the names of its
  renderings, or `none`. `--json` hands the answer on as sent: per place
  `null` or `{id, url, variants}`, the variants as `uploads download` reads
  them. The ID changes with every picture put in. A client of the area reads
  them too.
- `areas pictures set <areaId> <kind> <file> [--dark]` sends the file as the
  whole body of `PUT areas/{areaId}/pictures/{kind}/{light|dark}`; Minka reads
  the type from the bytes. The answer is the four places as `show` gives
  them.
- `areas pictures remove <areaId> <kind> [--dark]` sends `DELETE` to the
  same address: 204, an empty place too.
- `areas pictures download <areaId> <kind> [--dark]` reads the places, picks
  the rendering of `--variant` (`original` by default) among those the picture
  has, and fetches `GET areas/{areaId}/pictures/{pictureId}/{variant}`, an
  address built by the CLI as for `uploads download`. Without `-o` the file is
  `<kind>[-dark][-<variant>]` with the extension of its type, in the current
  directory; `-o`, `-o -` and `--force` behave as for `uploads download`. An
  empty place is exit 2, a rendering the picture lacks exit 1 naming the ones
  it has. `data.picture` is the place as the API sent it.

Only the team changes the pictures: a client and somebody outside the area
get the same 404 (exit 2). Minka checks the area, then whether it is
archived (422 `areaArchived`, which Minka still answers as
`projectArchived`), then the kind and theme, then the body: 413 `tooLarge`
past the limit of the installation (10 MB by default), 422 `pictureMissing`
for an empty body, 422 `notAnImage` for anything but JPEG, PNG, GIF, WebP and
HEIC, 503 `imageProcessingNotSetUp` and `temporarilyUnavailable`. The list of
areas carries `pictures` per area: the address of each place's original, or
null.

Read in `ProjectPicturesApiController`, `ProjectPicturesResource`,
`ProjectPictureResource` and `ApiProjectPicturesTest`.

## Refusals

Every refusal named here is exit 9 with `meta.apiCode`, but for
`organizationTeamOnly` (exit 4) and the 404s (exit 2). The hint of a 404 says,
per command, what may not be there: the area, the person, the tool, or
the right of a client ([C-190](../decisions.md#c-190)). A Minka older than
these addresses answers with a 404 page of its web, not with Minka's JSON;
then `tools list` says that the host cannot list the tools of an area yet,
and every other of these commands that it cannot set up areas yet.
Where the code alone does not say what to do, the hint does: who may start an
area, where the categories are kept, that an agent's human has to be added
first, that an area keeps one human on its team. A command such a hint
suggests is written out with the area's ID: `people add <areaId>` after
`lastAreaMember`, `tools list <areaId>` after `toolPlaceUnknown`. The
hints of a 404 keep the `<areaId>` placeholder, because the area may
not exist.

What this section and the three above say was read in
`ProjectsApiController`, `ProjectToolsApiController`, `ProjectToolResource`,
`CreateProjectHandler`, `ProjectJoining`, `RemoveProjectMemberHandler`,
`ToolTypeRegistry` and `ApiProjectSetupTest`.

## A Minka that says project

An older Minka calls an area a project, in every word of its API. The CLI
speaks "area" and works against three kinds of Minka: one that knows
"project" alone, one that answers both spellings, and one that knows "area"
alone. Each of the five rules below is there for the first two kinds and goes
with a later release, once no Minka answers the former spelling.

- **Addresses** ([C-223](../decisions.md#c-223)). A request goes to
  `/areas…`. A 404 that is no JSON says the host has no such address:
  Minka's own `notFound` is JSON, the page of its web is not. The same
  request is then sent once to `/projects…`. Once Minka has answered at one
  of the two, every later request of the process goes there at once, and is
  not asked a second time. Minka's own `notFound` is never asked again. A
  write is asked again as well: an address the host does not have ran
  nothing, so the write reaches a handler once. A host that has neither
  address settles nothing, and the hint of an older Minka holds as before.
  Only an answer of Minka settles where the areas are: a refusal that names
  its `error.code`, or a success that is JSON or empty. What something in
  front of Minka answers, a page with a 200 or JSON of its own, settles
  nothing.

  **A file goes out exactly once.** Its bytes are read while they are sent,
  and the transport may still be reading them when an early answer has
  arrived, so they are never sent a second time. Where the spelling is not
  settled by then, `GET /areas` settles it before the first byte leaves.
  Once the spelling is settled, or the host has shown to have neither
  address, that read is never sent again; a file that goes into a
  conversation never has one. Minka's refusal of that read settles the spelling like any
  answer, and the file then meets the same refusal itself. A host with
  neither address gets the file at `/areas…`. A failure of the network, and
  an answer of something in front of Minka, end the command as the failure
  of a read they are: nothing was sent, so it is safe to retry.
- **The query** ([C-224](../decisions.md#c-224)). `search --area` sends the
  area as `areaId` and as `projectId`, with the same value. A Minka that
  knows one name passes over the other, and one that knows both lets
  `areaId` win. No request body names an area, so nothing else is doubled.
- **Fields** ([C-225](../decisions.md#c-225)). Where an object of an answer
  names the area as `projectId` or `project` and not as `areaId` or `area`,
  the CLI puts the new name in front of the former one, with the same value,
  at any depth, also in the body of a refusal. So `areaId` and `area` are in
  `--json` and `--quiet` on every Minka. `projectId` and `project` are there
  as far as the server sent them; the CLI adds neither. An answer that needs
  nothing is handed on byte for byte.
- **Codes** ([C-226](../decisions.md#c-226)). `meta.apiCode` names a
  refusal in the "area" spelling whichever the server answered:
  `areaArchived`, `areaCategoryUnknown`, `areaDescriptionTooLong`,
  `areaNameHasControlCharacters`, `areaNameMissing`, `areaNameTooLong`,
  `areaQuotaReached`, `areaWithoutClientAccess`, `lastAreaMember`,
  `personNotAnAreaMember`, `principalNotAnAreaMember` and
  `unknownAreaStatus` stand for `projectArchived`,
  `projectCategoryUnknown`, `projectDescriptionTooLong`,
  `projectNameHasControlCharacters`, `projectNameMissing`,
  `projectNameTooLong`, `projectQuotaReached`, `projectWithoutClientAccess`,
  `lastProjectMember`, `personNotAProjectMember`,
  `principalNotAProjectMember` and `unknownProjectStatus`. A Minka that
  answers both spellings sends the former code at every address, since one
  field holds one code. The message is Minka's own and says what its Minka
  says. The body of a refusal keeps the code as sent; no output prints that
  code, only parts of the body such as the notes a 409 carries.
- **Commands and flags** ([C-227](../decisions.md#c-227)). `minka projects
  …` is an alias of `minka areas …`, and every command that takes `--area`
  takes `--project` as well, which the help and `minka commands` leave out.
  Both flags with different values are exit 1 before any request.

A value keeps its spelling on every Minka: a reference of the kind
`project`, the tool group `projects` of an agent. The address of a page on
the web is `/areas/…` on a Minka that says area and `/projects/…` on an
older one; `docs export` finds an entry by either
([Docs & Files](docs-and-files.md)). `import basecamp` is untouched by all of
this: a Basecamp project is a project, and a bundle names it by the keys
Minka's applier reads ([Importing from Basecamp](import.md)).

Read in `FormerProjectApiMiddleware`, `Routes.Api.yaml` and
`SearchApiController`.
