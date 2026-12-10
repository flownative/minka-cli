package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/flownative/minka-cli/internal/fakeapi"
	"github.com/spf13/cobra"
)

// everyWrite is one call per command that writes into an area, against the
// fixture of e. It first puts there what some of them need: a comment, a step,
// a card in the trash and entries of Docs & Files in the trash and the archive.
func everyWrite(e *testEnv) map[string][]string {
	e.t.Helper()
	f := e.fixture
	card, chat := f.CardInDoing.ID, f.Chat.ID
	message := f.Chat.Messages[0].ID

	document, upload := f.Document.ID, f.FilesUpload.ID
	trashedDocument, trashedUpload, trashedFolder, archivedUpload := putDocsAndFilesAway(e)
	dueOn := "2026-09-20"
	f.LooseTodo.DueOn = &dueOn

	expectCode(e.t, e.run("", "comments", "create", card, "A comment", "--json"), ExitOK)
	expectCode(e.t, e.run("", "cards", "steps", "create", card, "A step", "--json"), ExitOK)
	expectCode(e.t, e.run("", "cards", "delete", f.CardInTriage.ID, "--json"), ExitOK)
	expectCode(e.t, e.run("", "docs", "comments", "create", "--document", document, "A comment", "--json"), ExitOK)
	expectCode(e.t, e.run("", "posts", "comments", "create", f.Post.ID, "A comment", "--json"), ExitOK)
	expectCode(e.t, e.run("", "decisions", "comments", "create", f.Decision.ID, "A comment", "--json"), ExitOK)
	expectCode(e.t, e.run("", "decisions", "history", "add", f.Decision.ID, "https://example.org/tents", "--description", "Tents compared", "--json"), ExitOK)
	expectCode(e.t, e.run("", "todos", "comments", "create", f.LooseTodo.ID, "A comment", "--json"), ExitOK)
	expectCode(e.t, e.run("", "todolists", "comments", "create", f.TodoList.ID, "A comment", "--json"), ExitOK)
	expectCode(e.t, e.run("", "columns", "create", "--board", f.Board.ID, "--title", "Review", "--json"), ExitOK)
	expectCode(e.t, e.run("", "cards", "notes", "attachments", "create", card, aFileToUpload(e), "--json"), ExitOK)
	comment := f.CardInDoing.Comments[len(f.CardInDoing.Comments)-1].ID
	postComment := f.Post.Comments[len(f.Post.Comments)-1].ID
	entryComment := f.Document.Comments[len(f.Document.Comments)-1].ID
	todoComment := f.LooseTodo.Comments[len(f.LooseTodo.Comments)-1].ID
	listComment := f.TodoList.Comments[len(f.TodoList.Comments)-1].ID
	eventComment := f.OnceEvent.Comments[len(f.OnceEvent.Comments)-1].ID
	decisionComment := f.Decision.Comments[len(f.Decision.Comments)-1].ID
	decisionEntry := f.Decision.History[0].ID
	version := listOfObjects(e.t, runOK(e.t, e, "docs", "versions", "list", document).Data)[0]["id"].(string)
	f.Document.SetPictureKey(pictureInDocument(e, "stage.png").ID, "stage")
	onAgenda := &fakeapi.Decision{ID: newTestID(), Title: "On the agenda", StatusID: f.Decisions.StatusOfRole("proposed").ID, CreatedAt: f.ProposedDecision.CreatedAt, CreatorID: f.Bruno.ID}
	f.Decisions.Decisions = append(f.Decisions.Decisions, onAgenda)
	f.OnceEvent.MeetingOn("").PutOnAgenda(onAgenda)
	withLabels(e)
	e.server.OpenConsole(f.Board, f.Bruno)

	return map[string][]string{
		"areas edit":            {"areas", "edit", f.Area.ID, "--name", "Renamed"},
		"areas pictures set":    {"areas", "pictures", "set", f.Area.ID, "logo", aFileToUpload(e)},
		"areas pictures remove": {"areas", "pictures", "remove", f.Area.ID, "banner", "--dark"},
		"cards create":          {"cards", "create", "--board", f.Board.ID, "--title", "New"},
		"cards edit":            {"cards", "edit", card, "--title", "Renamed"},
		"cards move":            {"cards", "move", card, "--column", "not_now"},
		"cards done":            {"cards", "done", card},
		"cards archive":         {"cards", "archive", card},
		"cards unarchive":       {"cards", "unarchive", card},
		"cards delete":          {"cards", "delete", card},
		"cards restore":         {"cards", "restore", f.CardInTriage.ID},
		"cards assign":          {"cards", "assign", card, f.Anke.ID},
		"cards unassign":        {"cards", "unassign", card, f.Anke.ID},
		"cards subscribe":       {"cards", "subscribe", card, f.Anke.ID},
		"cards unsubscribe":     {"cards", "unsubscribe", card, f.Anke.ID},
		"cards notes set":       {"cards", "notes", "set", card, "Notes", "--force"},

		"cards notes attachments create": {"cards", "notes", "attachments", "create", card, aFileToUpload(e)},
		"cards notes attachments delete": {"cards", "notes", "attachments", "delete", card, "notes.txt"},

		"columns on-hold":       {"columns", "on-hold", f.Doing.ID},
		"columns create":        {"columns", "create", "--board", f.Board.ID, "--title", "Shipped"},
		"columns edit":          {"columns", "edit", f.Doing.ID, "--title", "Renamed"},
		"columns move":          {"columns", "move", "Doing", "--board", f.Board.ID, "--after", "Review"},
		"columns delete":        {"columns", "delete", "Review", "--board", f.Board.ID},
		"cards steps create":    {"cards", "steps", "create", card, "Another step"},
		"cards steps edit":      {"cards", "steps", "edit", card, "A step", "--due", "2026-11-02"},
		"cards steps move":      {"cards", "steps", "move", card, "A step", "--top"},
		"cards steps complete":  {"cards", "steps", "complete", card, "A step"},
		"cards steps reopen":    {"cards", "steps", "reopen", card, "A step"},
		"cards steps delete":    {"cards", "steps", "delete", card, "A step"},
		"cards steps make-card": {"cards", "steps", "make-card", card, "A step"},
		"comments create":       {"comments", "create", card, "Another comment"},
		"comments edit":         {"comments", "edit", card, comment, "Other words"},
		"comments delete":       {"comments", "delete", card, comment},
		"comments react":        {"comments", "react", card, comment, "👍"},
		"comments unreact":      {"comments", "unreact", card, comment, "👍"},
		"messages create":       {"messages", "create", chat, "A message"},
		"messages edit":         {"messages", "edit", chat, message, "Another word"},
		"messages delete":       {"messages", "delete", chat, message},
		"messages react":        {"messages", "react", chat, message, "👍"},
		"messages unreact":      {"messages", "unreact", chat, message, "👍"},

		"docs create":                  {"docs", "create", "--tool", f.Files.ID, "--title", "A new page", "--audience", "nobody"},
		"docs edit":                    {"docs", "edit", document, "--title", "Renamed", "--force"},
		"docs uploads create":          {"docs", "uploads", "create", aFileToUpload(e), "--tool", f.Files.ID, "--area", f.Area.ID},
		"docs uploads edit":            {"docs", "uploads", "edit", upload, "--title", "Renamed", "--force"},
		"docs uploads versions create": {"docs", "uploads", "versions", "create", upload, aFileToUpload(e)},
		"docs delete":                  {"docs", "delete", f.DocumentInFolder.ID},
		"docs restore":                 {"docs", "restore", trashedDocument},
		"docs archive":                 {"docs", "archive", document},
		"docs unarchive":               {"docs", "unarchive", f.ArchivedDocument.ID},
		"docs move":                    {"docs", "move", document, "--folder", f.Folder.ID},
		"docs lock":                    {"docs", "lock", document},
		"docs unlock":                  {"docs", "unlock", document},
		"docs versions restore":        {"docs", "versions", "restore", document, version},
		"docs pictures key":            {"docs", "pictures", "key", document, "stage.png", "guide/stage"},
		"docs pictures replace":        {"docs", "pictures", "replace", document, "stage", writeOtherPicture(e.t, 1)},
		"docs uploads delete":          {"docs", "uploads", "delete", upload},
		"docs uploads restore":         {"docs", "uploads", "restore", trashedUpload},
		"docs uploads archive":         {"docs", "uploads", "archive", upload},
		"docs uploads unarchive":       {"docs", "uploads", "unarchive", archivedUpload},
		"docs uploads move":            {"docs", "uploads", "move", upload, "--top-level"},
		"docs folders create":          {"docs", "folders", "create", "--tool", f.Files.ID, "--title", "Offers"},
		"docs folders edit":            {"docs", "folders", "edit", f.Folder.ID, "--title", "Renamed"},
		"docs folders delete":          {"docs", "folders", "delete", f.FolderShownToClients.ID},
		"docs folders restore":         {"docs", "folders", "restore", trashedFolder},
		"docs folders archive":         {"docs", "folders", "archive", f.Folder.ID},
		"docs folders unarchive":       {"docs", "folders", "unarchive", f.ArchivedFolder.ID},
		"docs folders move":            {"docs", "folders", "move", f.FolderShownToClients.ID, "--folder", f.Folder.ID},
		"docs order":                   {"docs", "order", f.Files.ID, "manual"},
		"docs comments create":         {"docs", "comments", "create", "--document", document, "Another comment"},
		"docs comments edit":           {"docs", "comments", "edit", "--document", document, entryComment, "Other words"},
		"docs comments delete":         {"docs", "comments", "delete", "--document", document, entryComment},
		"docs comments react":          {"docs", "comments", "react", "--upload", upload, f.FilesUpload.Comments[0].ID, "👍"},
		"docs comments unreact":        {"docs", "comments", "unreact", "--upload", upload, f.FilesUpload.Comments[0].ID, "👍"},

		"todolists create":    {"todolists", "create", "--tool", f.Todos.ID, "--title", "A new list"},
		"todolists start":     {"todolists", "start", "--tool", f.Todos.ID, "--template", f.Template.ID, "--title", "A list from a template"},
		"todolists edit":      {"todolists", "edit", f.TodoList.ID, "--title", "Renamed"},
		"todolists archive":   {"todolists", "archive", f.TodoList.ID},
		"todolists unarchive": {"todolists", "unarchive", f.ArchivedList.ID},
		"todolists delete":    {"todolists", "delete", f.TodoList.ID},

		"todolists comments create":  {"todolists", "comments", "create", f.TodoList.ID, "Another comment"},
		"todolists comments edit":    {"todolists", "comments", "edit", f.TodoList.ID, listComment, "Other words"},
		"todolists comments delete":  {"todolists", "comments", "delete", f.TodoList.ID, listComment},
		"todolists comments react":   {"todolists", "comments", "react", f.TodoList.ID, listComment, "👍"},
		"todolists comments unreact": {"todolists", "comments", "unreact", f.TodoList.ID, listComment, "👍"},

		"todogroups create": {"todogroups", "create", "--list", f.TodoList.ID, "--title", "A new group"},
		"todogroups edit":   {"todogroups", "edit", f.StageGroup.ID, "--title", "Renamed"},
		"todogroups move":   {"todogroups", "move", f.KitchenGroup.ID, "--top"},
		"todogroups delete": {"todogroups", "delete", f.StageGroup.ID},

		"todos create":            {"todos", "create", "--list", f.TodoList.ID, "--title", "A new to-do"},
		"todos edit":              {"todos", "edit", f.LooseTodo.ID, "--title", "Renamed"},
		"todos complete":          {"todos", "complete", f.LooseTodo.ID},
		"todos reopen":            {"todos", "reopen", f.DoneTodo.ID},
		"todos move":              {"todos", "move", f.LooseTodo.ID, "--top"},
		"todos delete":            {"todos", "delete", f.LooseTodo.ID},
		"todos subtasks create":   {"todos", "subtasks", "create", f.GroupedTodo.ID, "A subtask"},
		"todos subtasks edit":     {"todos", "subtasks", "edit", f.GroupedTodo.ID, "1", "--title", "Renamed"},
		"todos subtasks complete": {"todos", "subtasks", "complete", f.GroupedTodo.ID, "1"},
		"todos subtasks reopen":   {"todos", "subtasks", "reopen", f.GroupedTodo.ID, "2"},
		"todos subtasks move":     {"todos", "subtasks", "move", f.GroupedTodo.ID, "2", "--top"},
		"todos subtasks delete":   {"todos", "subtasks", "delete", f.GroupedTodo.ID, "1"},
		"todos repeat":            {"todos", "repeat", f.LooseTodo.ID},
		"todos series edit":       {"todos", "series", "edit", f.Series.ID, "--title", "Renamed", "--force"},
		"todos series stop":       {"todos", "series", "stop", f.Series.ID},
		"todos series resume":     {"todos", "series", "resume", f.Series.ID},
		"todos series show-now":   {"todos", "series", "show-now", f.Series.ID},
		"todos comments create":   {"todos", "comments", "create", f.LooseTodo.ID, "Another comment"},
		"todos comments edit":     {"todos", "comments", "edit", f.LooseTodo.ID, todoComment, "Other words"},
		"todos comments delete":   {"todos", "comments", "delete", f.LooseTodo.ID, todoComment},
		"todos comments react":    {"todos", "comments", "react", f.LooseTodo.ID, todoComment, "👍"},
		"todos comments unreact":  {"todos", "comments", "unreact", f.LooseTodo.ID, todoComment, "👍"},

		"checkins create": {"checkins", "create", "--tool", f.CheckinsTool.ID, "--title", "New", "--rhythm", "daily",
			"--weekday", "mon", "--time", "09:00", "--ask", f.Anke.ID},
		"checkins edit":           {"checkins", "edit", f.DailyQuestion.ID, "--title", "Renamed"},
		"checkins pause":          {"checkins", "pause", f.DailyQuestion.ID},
		"checkins resume":         {"checkins", "resume", f.PausedQuestion.ID},
		"checkins answers create": {"checkins", "answers", "create", f.DailyQuestion.ID, "An answer"},
		"checkins answers edit":   {"checkins", "answers", "edit", f.BrunosAnswer.ID, "Other words"},

		"posts create":           {"posts", "create", "--tool", f.Posts.ID, "--title", "New", "--body", "Words", "--audience", "nobody"},
		"posts edit":             {"posts", "edit", f.Post.ID, "--title", "Renamed"},
		"posts pin":              {"posts", "pin", f.Post.ID},
		"posts unpin":            {"posts", "unpin", f.PinnedPost.ID},
		"posts archive":          {"posts", "archive", f.Post.ID},
		"posts unarchive":        {"posts", "unarchive", f.ArchivedPost.ID},
		"posts delete":           {"posts", "delete", f.Post.ID},
		"posts comments create":  {"posts", "comments", "create", f.Post.ID, "Another comment"},
		"posts comments edit":    {"posts", "comments", "edit", f.Post.ID, postComment, "Other words"},
		"posts comments delete":  {"posts", "comments", "delete", f.Post.ID, postComment},
		"posts comments react":   {"posts", "comments", "react", f.Post.ID, postComment, "👍"},
		"posts comments unreact": {"posts", "comments", "unreact", f.Post.ID, postComment, "👍"},

		"decisions create":           {"decisions", "create", "--tool", f.Decisions.ID, "--title", "New"},
		"decisions edit":             {"decisions", "edit", f.Decision.ID, "--title", "Renamed"},
		"decisions status":           {"decisions", "status", f.ProposedDecision.ID, "holds"},
		"decisions supersede":        {"decisions", "supersede", f.Decision.ID, "--title", "Instead"},
		"decisions revoke":           {"decisions", "revoke", f.Decision.ID, "--title", "No more"},
		"decisions delete":           {"decisions", "delete", f.Decision.ID},
		"decisions label":            {"decisions", "label", f.Decision.ID, "Plain"},
		"decisions unlabel":          {"decisions", "unlabel", f.Decision.ID, "Plain"},
		"decisions history add":      {"decisions", "history", "add", f.Decision.ID, "https://example.org/halls", "--description", "Halls"},
		"decisions consequences add": {"decisions", "consequences", "add", f.Decision.ID, "#MNK-9"},
		"decisions entries move":     {"decisions", "entries", "move", f.Decision.ID, decisionEntry, "--top"},
		"decisions entries delete":   {"decisions", "entries", "delete", f.Decision.ID, decisionEntry},
		"decisions comments create":  {"decisions", "comments", "create", f.Decision.ID, "Another comment"},
		"decisions comments edit":    {"decisions", "comments", "edit", f.Decision.ID, decisionComment, "Other words"},
		"decisions comments delete":  {"decisions", "comments", "delete", f.Decision.ID, decisionComment},
		"decisions comments react":   {"decisions", "comments", "react", f.Decision.ID, decisionComment, "👍"},
		"decisions comments unreact": {"decisions", "comments", "unreact", f.Decision.ID, decisionComment, "👍"},

		"events create": {"events", "create", "--tool", f.Calendar.ID, "--title", "New", "--first-day", "2026-10-20"},
		"events edit":   {"events", "edit", f.OnceEvent.ID, "--title", "Renamed"},
		"events delete": {"events", "delete", f.OnceEvent.ID},

		"events settings": {"events", "settings", f.Calendar.ID, "--content", "eventsOnly"},

		"events meeting agenda add":    {"events", "meeting", "agenda", "add", f.OnceEvent.ID, f.ProposedDecision.ID},
		"events meeting agenda move":   {"events", "meeting", "agenda", "move", f.OnceEvent.ID, "1", "--top"},
		"events meeting agenda remove": {"events", "meeting", "agenda", "remove", f.OnceEvent.ID, "1"},
		"events meeting outcome":       {"events", "meeting", "outcome", f.OnceEvent.ID, "1", "accepted"},
		"events meeting close":         {"events", "meeting", "close", f.OnceEvent.ID, "--audience", "nobody"},

		"events comments create":  {"events", "comments", "create", f.OnceEvent.ID, "Another comment"},
		"events comments edit":    {"events", "comments", "edit", f.OnceEvent.ID, eventComment, "Other words"},
		"events comments delete":  {"events", "comments", "delete", f.OnceEvent.ID, eventComment},
		"events comments react":   {"events", "comments", "react", f.OnceEvent.ID, eventComment, "👍"},
		"events comments unreact": {"events", "comments", "unreact", f.OnceEvent.ID, eventComment, "👍"},

		"boards coordinator claim":   {"boards", "coordinator", "claim", f.Board.ID, "--session", "planning"},
		"boards console write":       {"boards", "console", "write", f.Board.ID, "A word"},
		"coordinators console write": {"coordinators", "console", "write", e.server.ClaimAs(f.Board, f.Agent, "planning").ID, "A word"},
		"boards conventions set":     {"boards", "conventions", "set", f.Board.ID, "How we work"},

		"labels create":        {"labels", "create", "Fresh", "--board", f.Board.ID},
		"labels edit":          {"labels", "edit", "Stage::Ready", "--board", f.Board.ID, "--color", "teal"},
		"labels move":          {"labels", "move", "Stage::Late", "--board", f.Board.ID, "--first"},
		"labels rename-scope":  {"labels", "rename-scope", "Stage", "Phase", "--board", f.Board.ID},
		"labels delete":        {"labels", "delete", "Plain", "--area", f.Area.ID},
		"cards label":          {"cards", "label", card, "Stage::Ready"},
		"cards unlabel":        {"cards", "unlabel", card, "Plain"},
		"docs label":           {"docs", "label", document, "Draft"},
		"docs unlabel":         {"docs", "unlabel", document, "Draft"},
		"docs uploads label":   {"docs", "uploads", "label", upload, "Plain"},
		"docs uploads unlabel": {"docs", "uploads", "unlabel", upload, "Draft"},
		"people add":           {"people", "add", f.Area.ID, f.Theo.ID},
		"people remove":        {"people", "remove", f.Area.ID, f.Anke.ID},
		"tools add":            {"tools", "add", f.Area.ID, "--type", "board", "--title", "Review"},
		"tools rename":         {"tools", "rename", f.Area.ID, f.Board.ID, "--title", "Review"},
		"tools move":           {"tools", "move", f.Area.ID, f.Board.ID, "--after", chat},
		"tools trash":          {"tools", "trash", f.Area.ID, f.Board.ID},
	}
}

// notAWriteIntoAnArea are the commands that read, that write nowhere on the
// host, or that write where no area is: the read mark of a chat is taken in
// an archived area as well, and so is a reminder, which is one's own; a
// conversation hangs on none. The own coordinator entry of a board is removed
// in an archived area as well. A line of the bell is one's own, and one about an
// archived area is not found at all. The mark of a console is taken in an
// archived area as well. An upload is tested by itself, because it needs a
// file, and so is the mirror of a closing message, which needs the input of a
// hook and fails for nothing, and so is a write of the coordination notes,
// through a board or at a coordinator, which only an agent holding a board
// makes.
var notAWriteIntoAnArea = []string{
	"auth login", "auth logout", "auth status", "profiles list", "profiles rename", "profiles remove", "profiles default", "setup", "doctor", "me", "version", "commands",
	"skill show", "skill install", "skill status",
	"areas list", "areas create", "areas pictures show", "areas pictures download", "tools list", "labels list", "boards list", "boards show", "boards archive", "people list", "trash list",
	"config get", "config set",
	"cards mine", "cards show", "cards notes show", "cards notes attachments list", "cards notes attachments show", "cards notes attachments download", "comments list", "comments unread", "cards steps list", "chats list", "chats show", "messages list",
	"docs tools", "docs tool", "docs list", "docs show", "docs uploads show", "docs book", "docs export", "docs folders show",
	"docs versions list", "docs versions show", "docs uploads versions list", "docs pictures list", "search",
	"todolists tools", "todolists tool", "todolists list", "todolists show", "todolists templates", "todolists comments list",
	"todos mine", "todos show", "todos completed", "todos subtasks list", "todos series list", "todos series show",
	"todos comments list",
	"checkins tools", "checkins tool", "checkins list", "checkins show", "checkins reminders",
	"checkins answers list", "checkins answers show",
	"posts tools", "posts tool", "posts categories", "posts list", "posts show", "posts comments list",
	"decisions tools", "decisions tool", "decisions statuses", "decisions list", "decisions show", "decisions search",
	"decisions versions list", "decisions versions show", "decisions comments list",
	"events tools", "events tool", "events list", "events mine", "events show", "events comments list", "events meeting show",
	"reminders list", "reminders set", "reminders delete",
	"chats mark-read", "conversations list", "conversations with", "conversations people",
	"uploads create", "uploads download", "import basecamp",
	"work start", "work stop", "work list", "heartbeat", "hooks install", "hooks status",
	"notifications wait", "notifications count", "notifications show", "notifications mark-read",
	"boards coordinator release", "boards coordinator show", "boards conventions show", "cards next",
	"boards console show", "boards console mark-read", "boards console mirror",
	"boards coordinator notes show", "boards coordinator notes set", "boards coordinator notes history",
	"boards coordinator notes section set", "boards coordinator notes section append",
	"coordinators list", "coordinators console show", "coordinators console mark-read",
	"coordinators notes show", "coordinators notes set", "coordinators notes history",
	"coordinators notes section set", "coordinators notes section append",
}

// A command that is new has to be put into one of the two lists, so that a way
// of writing cannot go untested.
func TestEveryCommandIsKnownToWriteIntoAnAreaOrNot(t *testing.T) {
	e := newTestEnv(t)
	known := map[string]bool{}
	for name := range everyWrite(e) {
		known[name] = true
	}
	for _, name := range notAWriteIntoAnArea {
		if known[name] {
			t.Errorf("%q is in both lists", name)
		}
		known[name] = true
	}

	root := newApp(t.Context(), strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}, func(string) string { return "" }).newRootCmd()
	for _, name := range commandPaths(root) {
		if !known[name] {
			t.Errorf("%q is in neither list: does it write into an area?", name)
		}
		delete(known, name)
	}
	for name := range known {
		t.Errorf("%q is listed but no command", name)
	}
}

func TestEveryWriteIntoAnArchivedAreaSaysThatItIsArchived(t *testing.T) {
	for name := range everyWrite(newTestEnv(t)) {
		t.Run(name, func(t *testing.T) {
			e := newTestEnv(t)
			args := everyWrite(e)[name]
			writesBefore := len(e.server.WritingRequests())
			e.fixture.Area.Archived = true

			env, r := e.runJSON("", args...)
			expectCode(t, r, ExitValidation)
			if env.Code != CodeValidation || env.Meta["apiCode"] != "areaArchived" {
				t.Fatalf("code %q, apiCode %v", env.Code, env.Meta["apiCode"])
			}
			if env.Retryable {
				t.Fatal("retrying cannot help while the area is archived")
			}
			if !strings.Contains(env.Hint, "minka areas list --archived") || !strings.Contains(env.Hint, "still be read") {
				t.Fatalf("hint %q does not say what an archived area is", env.Hint)
			}
			if len(e.server.WritingRequests()) != writesBefore+1 {
				t.Fatal("the command did not try to write")
			}
		})
	}
}

func TestAnUploadIntoAnArchivedAreaSaysThatItIsArchived(t *testing.T) {
	e := newTestEnv(t)
	e.fixture.Area.Archived = true
	file := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(file, []byte("a few words"), 0o600); err != nil {
		t.Fatal(err)
	}

	env, r := e.runJSON("", "uploads", "create", file, "--area", e.fixture.Area.ID)
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "areaArchived" || !strings.Contains(env.Hint, "--archived") {
		t.Fatalf("apiCode %v, hint %q", env.Meta["apiCode"], env.Hint)
	}
}

func TestAnArchivedAreaCanStillBeRead(t *testing.T) {
	e := newTestEnv(t)
	e.fixture.Area.Archived = true

	for _, args := range [][]string{
		{"boards", "list", e.fixture.Area.ID},
		{"boards", "show", e.fixture.Board.ID},
		{"cards", "show", e.fixture.CardInDoing.ID},
		{"cards", "steps", "list", e.fixture.CardInDoing.ID},
		{"people", "list", e.fixture.Area.ID},
		{"trash", "list", e.fixture.Area.ID},
		{"chats", "list", e.fixture.Area.ID},
		{"messages", "list", e.fixture.Chat.ID},
		{"chats", "mark-read", e.fixture.Chat.ID},
		{"posts", "tools", e.fixture.Area.ID},
		{"posts", "categories", e.fixture.Area.ID},
		{"posts", "list", e.fixture.Posts.ID},
		{"posts", "list", e.fixture.Posts.ID, "--archived"},
		{"posts", "show", e.fixture.Post.ID},
		{"posts", "comments", "list", e.fixture.Post.ID},
	} {
		if _, r := e.runJSON("", args...); r.code != ExitOK {
			t.Errorf("%v exits %d: %s", args, r.code, r.stdout)
		}
	}
}

func TestSomebodyOutsideAnArchivedAreaLearnsNothingAboutIt(t *testing.T) {
	e := newTestEnv(t)
	e.fixture.Area.Archived = true
	e.vars["MINKA_TOKEN"] = e.fixture.StrangerToken

	env, r := e.runJSON("", "comments", "create", e.fixture.CardInDoing.ID, "A comment")
	expectCode(t, r, ExitNotFound)
	if env.Meta["apiCode"] == "areaArchived" {
		t.Fatal("somebody outside the area is told that it is archived")
	}
	if !strings.Contains(env.Hint, "trash") {
		t.Fatalf("hint %q does not name the trash", env.Hint)
	}
}

func TestAreasListKeepsTheArchivedOnesBehindAFlag(t *testing.T) {
	e := newTestEnv(t)
	e.fixture.Area.Archived = true

	names := func(args ...string) (string, []string) {
		env, r := e.runJSON("", args...)
		expectCode(t, r, ExitOK)
		var areas []struct{ Name, Status string }
		if err := json.Unmarshal(env.Data, &areas); err != nil {
			t.Fatal(err)
		}
		var list []string
		for _, p := range areas {
			list = append(list, p.Name+":"+p.Status)
		}
		return env.Summary, list
	}

	if _, inUse := names("areas", "list"); len(inUse) != 0 {
		t.Fatalf("areas in use: %v", inUse)
	}
	summary, archived := names("areas", "list", "--archived")
	if len(archived) != 1 || archived[0] != e.fixture.Area.Name+":archived" {
		t.Fatalf("archived areas: %v", archived)
	}
	if !strings.Contains(summary, "archived") {
		t.Fatalf("summary %q does not say which areas these are", summary)
	}
	if got := e.server.Requests()[len(e.server.Requests())-1].Query; got != "status=archived" {
		t.Fatalf("query %q", got)
	}
}

func TestCardsMineLeavesOutArchivedAreas(t *testing.T) {
	e := newTestEnv(t)
	expectCode(t, e.run("", "cards", "assign", e.fixture.CardInDoing.ID, "me", "--json"), ExitOK)
	before, _ := e.runJSON("", "cards", "mine")
	if !strings.Contains(string(before.Data), e.fixture.CardInDoing.ID) {
		t.Fatal("the card is not among one's own to begin with")
	}

	e.fixture.Area.Archived = true
	after, _ := e.runJSON("", "cards", "mine")
	if strings.Contains(string(after.Data), e.fixture.CardInDoing.ID) {
		t.Fatal("the card of an archived area is still among one's own")
	}
}

func TestAMessageSentBeforeTheArchiveIsRefusedLikeAnyOther(t *testing.T) {
	e := newTestEnv(t)
	id := "0192f3a4-5b6c-4d7e-8f90-a1b2c3d4e5f6"
	_, first := e.runJSON("", "messages", "create", e.fixture.Chat.ID, "A word", "--client-message-id", id)
	expectCode(t, first, ExitOK)
	e.fixture.Area.Archived = true

	env, again := e.runJSON("", "messages", "create", e.fixture.Chat.ID, "A word", "--client-message-id", id)
	expectCode(t, again, ExitValidation)
	if env.Meta["apiCode"] != "areaArchived" {
		t.Fatalf("apiCode %v", env.Meta["apiCode"])
	}
	if env.Retryable {
		t.Fatal("a repeated send reads as retryable, although trying again cannot help")
	}
}

func TestAConversationIsWrittenToWhateverIsArchived(t *testing.T) {
	e := newTestEnv(t)
	for _, area := range e.server.Areas {
		area.Archived = true
	}
	file := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(file, []byte("a few words"), 0o600); err != nil {
		t.Fatal(err)
	}

	conversation := e.fixture.Conversation.ID
	expectCode(t, e.run("", "messages", "create", conversation, "A word", "--json"), ExitOK)
	expectCode(t, e.run("", "uploads", "create", file, "--conversation", conversation, "--json"), ExitOK)
}

func TestAreasInUseAreNeverPassedOffAsArchived(t *testing.T) {
	e := newTestEnv(t)
	e.server.IgnoresAreaStatus = true

	env, r := e.runJSON("", "areas", "list", "--archived")
	expectCode(t, r, ExitAPI)
	if strings.Contains(r.stdout, e.fixture.Area.Name) {
		t.Fatalf("an area in use is listed as archived: %s", r.stdout)
	}
	if env.Hint == "" {
		t.Fatal("no hint")
	}
}

// commandPaths names every command that runs something, below the groups that
// only hold others, the way it is called without "minka".
func commandPaths(root *cobra.Command) []string {
	var paths []string
	var walk func(parent *cobra.Command, prefix string)
	walk = func(parent *cobra.Command, prefix string) {
		for _, cmd := range parent.Commands() {
			if cmd.Hidden || cmd.Name() == "help" {
				continue
			}
			if cmd.HasSubCommands() {
				walk(cmd, prefix+cmd.Name()+" ")
				continue
			}
			paths = append(paths, prefix+cmd.Name())
		}
	}
	walk(root, "")
	return paths
}

// putDocsAndFilesAway puts a document, an upload and a folder of the fixture's
// tool into the trash and an upload into the archive, for the writes that
// bring them back.
func putDocsAndFilesAway(e *testEnv) (document, upload, folder, archivedUpload string) {
	f := e.fixture
	trashed := fakeapi.EntryState{Trashed: true, TrashedAt: time.Now(), TrashedBy: f.Bruno.ID}
	document, upload, folder, archivedUpload = "0192f3a4-5b6c-4d7e-8f90-a1b2c3d4e601", "0192f3a4-5b6c-4d7e-8f90-a1b2c3d4e602",
		"0192f3a4-5b6c-4d7e-8f90-a1b2c3d4e603", "0192f3a4-5b6c-4d7e-8f90-a1b2c3d4e604"
	f.Files.Documents = append(f.Files.Documents, &fakeapi.Document{ID: document, Title: "Gone", CreatorID: f.Bruno.ID, EntryState: trashed})
	f.Files.Uploads = append(f.Files.Uploads,
		&fakeapi.FilesUpload{ID: upload, Title: "gone.pdf", BlobID: f.FilesUpload.BlobID, CreatorID: f.Bruno.ID, EntryState: trashed},
		&fakeapi.FilesUpload{ID: archivedUpload, Title: "away.pdf", BlobID: f.FilesUpload.BlobID, CreatorID: f.Bruno.ID, Archived: true})
	f.Files.Folders = append(f.Files.Folders, &fakeapi.Folder{ID: folder, Title: "Gone", CreatorID: f.Bruno.ID, EntryState: trashed})
	return document, upload, folder, archivedUpload
}
