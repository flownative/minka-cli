package fakeapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestARefusalCarriesTheWordsOfMinka(t *testing.T) {
	s, f := newSpeakingArea(t)
	const (
		notAMember = "Only a member of the area who may see it can be named on it."
		voteNote   = "The note on the votes of a decision is one line of at most 100 characters."
		hidden     = "Someone chosen is a client of the area, and this "
		notShown   = " isn’t shown to clients."
		archived   = "This decision is archived. Nothing is written on it until it is back among the decisions."
		controls   = " can’t contain control characters."
		controlsOf = " can’t contain control characters other than line breaks and tabs."
		overrides  = " can’t contain invisible format characters such as direction overrides, isolates or tag characters; the zero-width joiner and non-joiner are fine."
		marks      = " can’t contain invisible format characters such as direction marks, tags or zero-width spaces; the zero-width joiner and non-joiner are fine."
		badText    = "a\u202eb"
	)
	bot := &Person{ID: newID(), Name: "Deploy bot", Kind: "bot"}
	feed := &Person{ID: newID(), Name: "Release feed", Kind: "feed"}
	for _, person := range []*Person{bot, feed} {
		s.People[person.ID] = person
		f.Area.MemberIDs = append(f.Area.MemberIDs, person.ID)
	}
	event := "/events/" + f.WeeklyEvent.ID
	question := "/questions/" + f.DailyQuestion.ID
	decisions := "/decisions-tools/" + f.Decisions.ID + "/decisions"
	x := func(length int) string { return strings.Repeat("x", length) }
	people := func(field string) map[string]any { return map[string]any{field: []string{f.Stranger.ID}} }
	const post, patch, put = http.MethodPost, http.MethodPatch, http.MethodPut
	area, board, card := "/areas/"+f.Area.ID, "/boards/"+f.Board.ID, "/cards/"+f.CardInTriage.ID
	list, todo := "/todo-lists/"+f.TodoList.ID, "/todos/"+f.LooseTodo.ID
	files, document, upload, folder := "/files-tools/"+f.Files.ID, "/documents/"+f.Document.ID, "/files-uploads/"+f.FilesUpload.ID, "/files-folders/"+f.Folder.ID
	coordination := board + "/coordinator/notes"
	s.OpenConsole(f.Board, f.Bruno)
	messages := "/chats/" + f.Chat.ID + "/messages"
	postPath := "/posts/" + f.Post.ID
	decision := "/decisions/" + f.Decision.ID
	folders, onceEvent, archivedDecision := "/files-folders/", "/events/"+f.OnceEvent.ID, "/decisions/"+f.ArchivedDecision.ID
	f.Folder.IsBook, f.FolderShownToClients.IsBook = true, true
	todoStep := &Step{ID: newID(), TodoID: f.LooseTodo.ID}
	f.CardInTriage.Steps = append(f.CardInTriage.Steps, todoStep)
	step, triage, logo := card+"/steps/"+todoStep.ID, "/columns/"+f.Triage.ID, area+"/pictures/logo/light"
	told := func(fields map[string]any) map[string]any {
		fields["title"], fields["audience"], fields["notifyIds"] = "T", "chosen", []string{f.Client.ID}
		return fields
	}
	for name, c := range map[string]struct {
		method, path string
		body         any
		got, message string
	}{
		"a stranger on an event":            {http.MethodPatch, event, map[string]any{"participantIds": []string{f.Stranger.ID}}, "422 personNotAnAreaMember", notAMember},
		"a participant that is no ID":       {http.MethodPatch, event, map[string]any{"participantIds": []string{"nobody"}}, "422 personNotAnAreaMember", notAMember},
		"a vote note too long":              {http.MethodPost, decisions, map[string]any{"title": "T", "votes": strings.Repeat("x", 101)}, "422 decisionVotesTooLong", voteNote},
		"a vote note of two lines":          {http.MethodPost, decisions, map[string]any{"title": "T", "votes": "5\n1"}, "422 decisionVotesHasControlCharacters", voteNote},
		"a stranger asked":                  {http.MethodPatch, question, map[string]any{"askedIds": []string{f.Stranger.ID, f.Client.ID}}, "422 personNotAnAreaMember", notAMember},
		"a client asked":                    {http.MethodPatch, question, map[string]any{"askedIds": []string{f.Client.ID, f.Stranger.ID}}, "422 personCannotSeeIt", hidden + "question" + notShown},
		"a bot asked":                       {http.MethodPatch, question, map[string]any{"askedIds": []string{bot.ID}}, "422 personNotAnAreaMember", notAMember},
		"a feed asked":                      {http.MethodPatch, question, map[string]any{"askedIds": []string{feed.ID}}, "422 personNotAnAreaMember", notAMember},
		"a person asked that is no ID":      {http.MethodPatch, question, map[string]any{"askedIds": []string{"nobody"}}, "422 personNotAnAreaMember", notAMember},
		"no JSON":                           {post, board + "/cards", "{", "400 malformedBody", "The body isn’t valid JSON."},
		"no JSON object":                    {post, board + "/cards", "[]", "400 malformedBody", "The body isn’t a JSON object."},
		"an area name too long":             {patch, area, map[string]any{"name": x(201)}, "422 areaNameTooLong", "The name of an area is too long. Use at most 200 characters."},
		"an area name of two lines":         {patch, area, map[string]any{"name": "a\nb"}, "422 areaNameHasControlCharacters", "The name of an area" + controls},
		"an area description too long":      {patch, area, map[string]any{"description": x(2001)}, "422 areaDescriptionTooLong", "The description of an area is too long. Use at most 2000 characters."},
		"a new area described too long":     {post, "/areas", map[string]any{"name": "A", "description": x(2001)}, "422 areaDescriptionTooLong", "The description of an area is too long. Use at most 2000 characters."},
		"a tool title too long":             {patch, area + "/tools/" + f.Board.ID, map[string]any{"title": x(201)}, "422 toolTitleTooLong", "The title of a tool is too long. Use at most 200 characters."},
		"a tool title of two lines":         {patch, area + "/tools/" + f.Board.ID, map[string]any{"title": "a\nb"}, "422 toolTitleHasControlCharacters", "The title of a tool" + controls},
		"a column title too long":           {post, board + "/columns", map[string]any{"title": x(201)}, "422 columnTitleTooLong", "The title of a column is too long. Use at most 200 characters."},
		"a column title of two lines":       {post, board + "/columns", map[string]any{"title": "a\nb"}, "422 columnTitleHasControlCharacters", "The title of a column" + controls},
		"conventions too long":              {put, board + "/conventions", map[string]any{"text": x(20001)}, "422 conventionsInvalid", "The conventions are too long. Use at most 20000 characters."},
		"conventions with a control":        {put, board + "/conventions", map[string]any{"text": "a\x07"}, "422 conventionsInvalid", "The conventions" + controlsOf},
		"conventions with an override":      {put, board + "/conventions", map[string]any{"text": badText}, "422 conventionsHaveInvisibleCharacters", "The conventions" + marks},
		"a console entry with a control":    {post, board + "/console", map[string]any{"text": "a\x07"}, "422 consoleEntryHasControlCharacters", "An entry of the console" + controlsOf},
		"a console entry with an override":  {post, board + "/console", map[string]any{"text": badText}, "422 consoleEntryHasInvisibleCharacters", "An entry of the console" + marks},
		"coordination with a control":       {put, coordination, map[string]any{"body": "a\x07"}, "422 coordinatorNotesHasControlCharacters", "The coordination notes" + controlsOf},
		"coordination with an override":     {put, coordination, map[string]any{"body": badText}, "422 coordinatorNotesHasInvisibleCharacters", "The coordination notes" + marks},
		"a card title too long":             {patch, card, map[string]any{"title": x(201)}, "422 cardTitleTooLong", "The title of a card is too long. Use at most 200 characters."},
		"a card title of two lines":         {patch, card, map[string]any{"title": "a\nb"}, "422 cardTitleHasControlCharacters", "The title of a card" + controls},
		"a card title with an override":     {patch, card, map[string]any{"title": badText}, "422 cardTitleHasInvisibleCharacters", "The title of a card" + overrides},
		"a card description too long":       {patch, card, map[string]any{"description": x(100001)}, "422 cardDescriptionTooLong", "The description of a card is too long. Use at most 100000 characters."},
		"a card described with an override": {patch, card, map[string]any{"description": badText}, "422 cardDescriptionHasInvisibleCharacters", "The description of a card" + overrides},
		"a card in use brought back":        {post, card + "/unarchive", nil, "422 cardNotArchived", "This card isn’t archived."},
		"a stranger on a card":              {post, board + "/cards", map[string]any{"title": "T", "assigneeIds": []string{f.Stranger.ID}}, "422 personNotAnAreaMember", notAMember},
		"card notes with a control":         {put, card + "/notes", map[string]any{"body": "a\x07"}, "422 cardNotesHasControlCharacters", "The notes of a card" + controlsOf},
		"card notes with an override":       {put, card + "/notes", map[string]any{"body": badText}, "422 cardNotesHasInvisibleCharacters", "The notes of a card" + marks},
		"a step too long":                   {post, card + "/steps", map[string]any{"title": x(501)}, "422 stepTooLong", "The line of a step is too long. Use at most 500 characters."},
		"a step of two lines":               {post, card + "/steps", map[string]any{"title": "a\nb"}, "422 stepHasControlCharacters", "The line of a step" + controls},
		"a comment too long":                {post, card + "/comments", map[string]any{"body": x(100001)}, "422 commentTooLong", "The comment is too long. Use at most 100000 characters."},
		"a comment with a control":          {post, card + "/comments", map[string]any{"body": "a\x07"}, "422 commentHasControlCharacters", "A comment" + controlsOf},
		"a comment with an override":        {post, card + "/comments", map[string]any{"body": badText}, "422 commentHasInvisibleCharacters", "A comment" + overrides},
		"a message too long":                {post, messages, map[string]any{"body": x(100001)}, "422 chatMessageTooLong", "The message is too long. Use at most 100000 characters."},
		"a message with a control":          {post, messages, map[string]any{"body": "a\x07"}, "422 chatMessageHasControlCharacters", "A chat message" + controlsOf},
		"a reaction too long":               {post, messages + "/" + f.Chat.Messages[0].ID + "/reactions", map[string]any{"content": x(21)}, "422 reactionTooLong", "The reaction is too long. Use at most 20 characters."},
		"a reaction of two lines":           {post, messages + "/" + f.Chat.Messages[0].ID + "/reactions", map[string]any{"content": "a\nb"}, "422 reactionHasControlCharacters", "A reaction can’t contain control or direction characters."},
		"a link too long":                   {patch, event, map[string]any{"joinUrl": "https://example.com/" + x(2000)}, "422 eventJoinUrlNotAnAddress", "The link of an event is too long. Use at most 2000 characters."},
		"a link that is none":               {patch, event, map[string]any{"joinUrl": "example.com"}, "422 eventJoinUrlNotAnAddress", "The link of an event has to be a web address starting with https:// or http://."},
		"a decision too long":               {post, decisions, map[string]any{"title": x(201)}, "422 decisionTitleTooLong", "The sentence of a decision is too long. Use at most 200 characters."},
		"a decision of two lines":           {post, decisions, map[string]any{"title": "a\nb"}, "422 decisionTitleHasControlCharacters", "The sentence of a decision" + controls},
		"a decision without a sentence":     {post, decisions, map[string]any{"title": ""}, "422 decisionTitleMissing", "A decision needs the sentence that holds."},
		"a reason too long":                 {post, decisions, map[string]any{"title": "T", "reason": x(501)}, "422 decisionReasonTooLong", "The reason of a decision is too long. Keep it to one sentence of at most 500 characters."},
		"a reason of two lines":             {post, decisions, map[string]any{"title": "T", "reason": "a\nb"}, "422 decisionReasonHasControlCharacters", "The reason of a decision" + controls},
		"a decision text too long":          {post, decisions, map[string]any{"title": "T", "body": x(100001)}, "422 decisionBodyTooLong", "The text of a decision is too long. Use at most 100000 characters."},
		"a decision in use brought back":    {post, decision + "/unarchive", nil, "422 decisionNotArchived", "This decision isn’t archived."},
		"a stranger who decided":            {post, decisions, map[string]any{"title": "T", "decidedBy": []map[string]string{{"personId": f.Stranger.ID}}}, "422 personNotAnAreaMember", notAMember},
		"a stranger told of a decision":     {post, decisions, map[string]any{"title": "T", "audience": "chosen", "notifyIds": []string{f.Stranger.ID}}, "422 personNotAnAreaMember", notAMember},
		"a post in use brought back":        {post, postPath + "/unarchive", nil, "422 postNotArchived", "This post isn’t archived."},
		"a stranger told of a post":         {post, "/posts-tools/" + f.Posts.ID + "/posts", map[string]any{"title": "T", "body": "B", "audience": "chosen", "notifyIds": []string{f.Stranger.ID}}, "422 personNotAnAreaMember", notAMember},
		"a document title too long":         {patch, document, map[string]any{"title": x(201)}, "422 documentTitleTooLong", "The title of a document is too long. Use at most 200 characters."},
		"a document too long":               {post, files + "/documents", map[string]any{"title": "T", "body": x(100001), "audience": "nobody"}, "422 documentBodyTooLong", "The body of a document is too long. Use at most 100000 characters."},
		"a document in use brought back":    {post, document + "/unarchive", nil, "422 documentNotArchived", "This document isn’t archived."},
		"an open document unlocked":         {post, document + "/unlock", nil, "422 documentNotLocked", "This document isn’t locked."},
		"a stranger told of a document":     {post, files + "/documents", map[string]any{"title": "T", "body": "B", "audience": "chosen", "notifyIds": []string{f.Stranger.ID}}, "422 personNotAnAreaMember", notAMember},
		"an upload description too long":    {patch, upload, map[string]any{"description": x(100001)}, "422 uploadDescriptionTooLong", "The description of an upload is too long. Use at most 100000 characters."},
		"a folder into itself":              {post, folder + "/moves", map[string]any{"folderId": f.Folder.ID}, "422 folderIntoItself", "A folder can’t move into itself or a folder below it."},
		"a list described too long":         {patch, list, map[string]any{"description": x(100001)}, "422 todoListDescriptionTooLong", "The description of a list is too long. Use at most 100000 characters."},
		"a list in use brought back":        {post, list + "/unarchive", nil, "422 todoListNotArchived", "This list isn’t archived."},
		"a to-do title of two lines":        {patch, todo, map[string]any{"title": "a\nb"}, "422 todoTitleHasControlCharacters", "The title of a to-do" + controls},
		"to-do notes too long":              {patch, todo, map[string]any{"notes": x(100001)}, "422 todoNotesTooLong", "The notes of a to-do are too long. Use at most 100000 characters."},
		"a to-do that ends first":           {patch, todo, map[string]any{"startsOn": "2026-11-02", "dueOn": "2026-11-01"}, "422 todoDatesOutOfOrder", "A to-do can’t start after it is due."},
		"a stranger on a to-do":             {patch, todo, people("assigneeIds"), "422 personNotAnAreaMember", notAMember},
		"a stranger on a series":            {patch, "/todo-series/" + f.Series.ID, people("assigneeIds"), "422 personNotAnAreaMember", notAMember},
		"a to-do moved nowhere":             {post, todo + "/moves", map[string]any{"listId": "nowhere"}, "422 todoPlaceUnknown", "The list, group or neighbors named aren’t in this To-dos tool; taking something into another tool is done on the web."},
		"a series of no to-do":              {post, list + "/series", map[string]any{"todoId": "nothing"}, "422 todoToRepeatUnknown", `The to-do to repeat, named by "todoId", isn’t an active to-do of this list.`},
		"a subtask too long":                {post, todo + "/subtasks", map[string]any{"title": x(501)}, "422 subtaskTooLong", "The line of a subtask is too long. Use at most 500 characters."},
		"a subtask of two lines":            {post, todo + "/subtasks", map[string]any{"title": "a\nb"}, "422 subtaskHasControlCharacters", "The line of a subtask" + controls},
		"a client on an event":              {patch, onceEvent, map[string]any{"participantIds": []string{f.Client.ID}}, "422 personCannotSeeIt", hidden + "event" + notShown},
		"a client told of a post":           {post, "/posts-tools/" + f.Posts.ID + "/posts", told(map[string]any{"body": "B"}), "422 personCannotSeeIt", hidden + "post" + notShown},
		"a client told of a decision":       {post, decisions, told(map[string]any{}), "422 personCannotSeeIt", hidden + "decision" + notShown},
		"a client told of a document":       {post, files + "/documents", told(map[string]any{"body": "B"}), "422 personCannotSeeIt", hidden + "document" + notShown},
		"a book into a book":                {post, folders + f.FolderShownToClients.ID + "/moves", map[string]any{"folderId": f.Folder.ID}, "422 bookWithinABook", "A book never stands inside another book: a folder inside a book, or one holding a book, can’t become one, and a book can’t move into a book."},
		"a to-do step made a card":          {post, step + "/card", nil, "422 stepIsATodo", "This step is a to-do; it doesn’t become a card."},
		"a to-do step ticked":               {patch, step, map[string]any{"completed": true}, "422 stepIsATodo", "A to-do step has no title, tick, due date or assignees of its own; its to-do carries them."},
		"an upload in use brought back":     {post, upload + "/unarchive", nil, "422 uploadNotArchived", "This upload isn’t archived."},
		"a folder in use brought back":      {post, folder + "/unarchive", nil, "422 folderNotArchived", "This folder isn’t archived."},
		"a line of a batch too long":        {post, decisions + "/batch", map[string]any{"titles": []string{x(201)}}, "422 decisionLinesRefused", "The sentence of a decision is too long. Use at most 200 characters."},
		"a line of a batch of two lines":    {post, decisions + "/batch", map[string]any{"titles": []string{"a\nb"}}, "422 decisionLinesRefused", "The sentence of a decision" + controls},
		"an empty line of a batch":          {post, decisions + "/batch", map[string]any{"titles": []string{" "}}, "422 decisionLinesRefused", "A decision needs the sentence that holds."},
		"an archived decision changed":      {patch, archivedDecision, map[string]any{"title": "T"}, "422 decisionArchived", archived},
		"an archived decision archived":     {post, archivedDecision + "/archive", nil, "422 decisionArchived", archived},
		"an empty reaction":                 {post, messages + "/" + f.Chat.Messages[0].ID + "/reactions", map[string]any{"content": " "}, "422 reactionMissing", "A reaction needs a character or a word."},
		"a logo of nothing":                 {put, logo, "", "422 pictureMissing", "The body of the request has to be the picture."},
		"a logo that is no image":           {put, logo, "words", "422 notAnImage", "The body is no picture Minka reads: JPEG, PNG, GIF, WebP or HEIC."},
		"a role for Inbox":                  {patch, triage, map[string]any{"role": "ready"}, "422 systemColumnHasNoRole", "Inbox and Done carry their role by type, Not now carries none."},
		"Inbox without a color":             {patch, triage, map[string]any{"color": nil}, "422 systemColumnHasNoColor", "Inbox, Not now and Done carry no color of their own."},
		"Inbox moved":                       {post, triage + "/moves", map[string]any{}, "422 systemColumnCannotMove", "Inbox, Not now and Done keep their places."},
		"Inbox removed":                     {http.MethodDelete, triage, nil, "422 systemColumnCannotBeRemoved", "Inbox, Not now and Done belong to every board."},
		"a shelf for Inbox":                 {put, triage + "/on-hold", map[string]any{"onHoldEnabled": true}, "422 systemColumnHasNoOnHoldArea", "Inbox, Not now and Done carry no shelf for the cards on hold."},
		"a step placed nowhere":             {post, step + "/moves", map[string]any{"previousStepId": newID()}, "422 stepPlaceUnknown", "The neighbors named are no other steps of this card."},
		"an unknown cursor":                 {http.MethodGet, "/me/notifications?after=nothing", nil, "422 cursorUnknown", `The cursor isn’t one this list handed out. Start again without "after".`},
	} {
		token := f.Token
		if c.path == coordination { // only an agent writes these
			token = f.AgentToken
		}
		answer := callSeries(t, s, token, c.method, c.path, c.body)
		refusal, _ := answer.body["error"].(map[string]any)
		message := refusal["message"]
		if lines, _ := refusal["lines"].([]any); len(lines) > 0 { // a batch says it per line
			message = lines[0].(map[string]any)["message"]
		}
		if answer.got != c.got || message != c.message {
			t.Errorf("%s: %s %q, want %s %q", name, answer.got, message, c.got, c.message)
		}
	}
}

func TestAFileTooLargeIsToldTheLimitInMegabytes(t *testing.T) {
	for limit, want := range map[int]string{MaxUploadBytes: "100 MB.", AreaPictureMaxBytes: "10 MB.", 5 << 19: "2.5 MB."} {
		answer := httptest.NewRecorder()
		tooLarge(answer, limit)
		if body := answer.Body.String(); answer.Code != http.StatusRequestEntityTooLarge || !strings.Contains(body, "A file can’t be larger than "+want) {
			t.Errorf("%d bytes: %d %s, want %s", limit, answer.Code, body, want)
		}
	}
}
