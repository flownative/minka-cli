package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/flownative/minka-cli/internal/fakeapi"
)

// anyCaseUUID finds an ID in what went out, whichever case it is written in.
var anyCaseUUID = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// idInCapitals is one run in which every ID is typed in capitals, and the
// inputs of its command that carry one.
type idInCapitals struct {
	command string   // the command path, without "minka"
	inputs  []string // the flags and the named positions it gives an ID in
	local   bool     // it keeps to this machine and sends nothing
	prepare func(e *testEnv)
	args    func(e *testEnv, f *fakeapi.Fixture) []string
}

// The IDs of two steps, with letters in them for capitals to change.
const openStepID = "0192f3a4-5b6c-4d7e-8f90-a1b2c3d4e5f6"
const doneStepID = "0192f3a4-5b6c-4d7e-8f90-a1b2c3d4e5f7"

// storedBlobID is a file stored and put nowhere yet, with letters in its ID.
const storedBlobID = "0192f3a4-5b6c-4d7e-8f90-a1b2c3d4e5fb"

func withStepsSpelledInLetters(e *testEnv) {
	e.fixture.CardInTriage.Steps = []*fakeapi.Step{{ID: openStepID, Title: "Check"}, {ID: doneStepID, Title: "Checked", Completed: true}}
}

// withAReviewColumn puts a second working column, Review, behind Doing.
func withAReviewColumn(e *testEnv) {
	expectCode(e.t, e.run("", "columns", "create", "--board", e.fixture.Board.ID, "--title", "Review", "--json"), ExitOK)
}

func asAgent(e *testEnv) {
	e.vars["MINKA_TOKEN"] = e.fixture.AgentToken
}

var up = strings.ToUpper

// arrangePlansByHand orders the folder Plans by hand, where a move may name a
// neighbour.
func arrangePlansByHand(e *testEnv) {
	runOK(e.t, e, "docs", "order", e.fixture.Files.ID, "manual", "--folder", e.fixture.Folder.ID)
}

// idsInCapitals names every input that takes an ID, in every command that has
// one; the test below holds the command tree against it.
var idsInCapitals = []idInCapitals{
	{command: "tools move", inputs: []string{"--after"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Area.ID, f.Board.ID, "--after", up(f.Chat.ID)}
	}},
	{command: "tools move", inputs: []string{"--before"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Area.ID, f.Board.ID, "--before", up(f.Files.ID)}
	}},
	{command: "cards show", inputs: []string{"<cardId>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.CardInTriage.ID)}
	}},
	{command: "comments react", inputs: []string{"<cardId>", "<commentId>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.CardInTriage.ID), up(f.CardInTriage.Comments[0].ID), "🚀"}
	}},
	{command: "comments create", inputs: []string{"--if-latest"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		comments := f.CardInTriage.Comments
		return []string{f.CardInTriage.ID, "Agreed", "--if-latest", up(comments[len(comments)-1].ID)}
	}},
	{command: "boards archive", inputs: []string{"<boardId>", "--before"}, prepare: func(e *testEnv) {
		e.server.PutInTheArchive(e.fixture.CardInDoing)
		e.server.PutInTheArchive(e.fixture.CardInTriage)
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Board.ID), "--before", up(f.CardInTriage.ID)}
	}},
	{command: "notifications wait", inputs: []string{"--board", "--column"}, prepare: func(e *testEnv) {
		e.aLineArrivesInTheWait(e.aMove(e.fixture.CardInDoing))
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--board", up(f.Board.ID), "--column", up(f.Doing.ID)}
	}},
	{command: "cards assign", inputs: []string{"<person>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(f.Anke.ID)}
	}},
	{command: "people remove", inputs: []string{"<person>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Area.ID, up(f.Anke.ID)}
	}},
	{command: "cards unassign", inputs: []string{"<person>"}, prepare: func(e *testEnv) {
		e.fixture.CardInTriage.AssigneeIDs = []string{e.fixture.Anke.ID}
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(f.Anke.ID)}
	}},
	{command: "cards subscribe", inputs: []string{"<person>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(f.Anke.ID)}
	}},
	{command: "cards unsubscribe", inputs: []string{"<person>"}, prepare: func(e *testEnv) {
		e.fixture.CardInTriage.SubscriberIDs = []string{e.fixture.Bruno.ID, e.fixture.Anke.ID}
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(f.Anke.ID)}
	}},
	{command: "cards create", inputs: []string{"--board", "--column", "--assignee"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--board", up(f.Board.ID), "--column", up(f.Doing.ID), "--assignee", up(f.Anke.ID), "--title", "Pack"}
	}},
	{command: "cards create", inputs: []string{"--label"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--board", f.Board.ID, "--label", up(labelNamed(e, "Plain").ID), "--title", "Pack"}
	}},
	{command: "cards mine", inputs: []string{"--board", "--column"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--board", up(f.Board.ID), "--column", up(f.Doing.ID)}
	}},
	{command: "cards next", inputs: []string{"--board"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--board", up(f.Board.ID)}
	}},
	{command: "cards move", inputs: []string{"--column", "--after"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, "--column", up(f.Doing.ID), "--after", up(f.CardInDoing.ID)}
	}},
	{command: "cards move", inputs: []string{"--before"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, "--column", f.Doing.ID, "--before", up(f.CardInDoing.ID)}
	}},
	{command: "cards steps complete", inputs: []string{"<step>"}, prepare: withStepsSpelledInLetters, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(openStepID)}
	}},
	{command: "cards steps edit", inputs: []string{"<step>", "--assignee"}, prepare: withStepsSpelledInLetters, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(openStepID), "--assignee", up(f.Anke.ID)}
	}},
	{command: "cards steps move", inputs: []string{"<step>", "--after"}, prepare: withStepsSpelledInLetters, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(openStepID), "--after", up(doneStepID)}
	}},
	{command: "cards steps move", inputs: []string{"--before"}, prepare: withStepsSpelledInLetters, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, doneStepID, "--before", up(openStepID)}
	}},
	{command: "cards steps reopen", inputs: []string{"<step>"}, prepare: withStepsSpelledInLetters, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(doneStepID)}
	}},
	{command: "cards steps delete", inputs: []string{"<step>"}, prepare: withStepsSpelledInLetters, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(openStepID)}
	}},
	{command: "cards steps create", inputs: []string{"--card"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, "--card", up(f.CardInDoing.ID)}
	}},
	{command: "cards steps create", inputs: []string{"--todo"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, "--todo", up(f.LooseTodo.ID)}
	}},
	{command: "cards steps make-card", inputs: []string{"<step>"}, prepare: withStepsSpelledInLetters, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(openStepID)}
	}},
	{command: "columns on-hold", inputs: []string{"<column>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Doing.ID)}
	}},
	{command: "columns on-hold", inputs: []string{"--board"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Doing", "--board", up(f.Board.ID)}
	}},
	{command: "columns create", inputs: []string{"--board"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--board", up(f.Board.ID), "--title", "Review"}
	}},
	{command: "columns edit", inputs: []string{"<column>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Doing.ID), "--title", "In progress"}
	}},
	{command: "columns edit", inputs: []string{"--board"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Doing", "--board", up(f.Board.ID), "--color", "red"}
	}},
	{command: "columns move", inputs: []string{"<column>", "--board", "--after"}, prepare: withAReviewColumn, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Doing.ID), "--board", up(f.Board.ID), "--after", up(f.Board.Columns[2].ID)}
	}},
	{command: "columns move", inputs: []string{"--before"}, prepare: withAReviewColumn, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Review", "--board", f.Board.ID, "--before", up(f.Doing.ID)}
	}},
	{command: "columns delete", inputs: []string{"<column>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Doing.ID)}
	}},
	{command: "columns delete", inputs: []string{"--board"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Doing", "--board", up(f.Board.ID)}
	}},
	{command: "conversations with", inputs: []string{"<person>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Anke.ID)}
	}},
	{command: "conversations with", inputs: []string{"--area"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Anke", "--area", up(f.Area.ID)}
	}},
	{command: "checkins create", inputs: []string{"--tool", "--ask"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--tool", up(f.CheckinsTool.ID), "--title", "How is it going?", "--rhythm", "weekly", "--weekday", "mon", "--time", "09:00", "--ask", up(f.Anke.ID)}
	}},
	{command: "checkins edit", inputs: []string{"--ask"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.DailyQuestion.ID, "--ask", up(f.Anke.ID)}
	}},
	{command: "checkins answers list", inputs: []string{"--person"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.DailyQuestion.ID, "--person", up(f.Anke.ID)}
	}},
	{command: "checkins answers list", inputs: []string{"--before"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.DailyQuestion.ID, "--before", up(f.AnkesAnswer.ID)}
	}},
	{command: "docs list", inputs: []string{"--folder"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Files.ID, "--folder", up(f.Folder.ID)}
	}},
	{command: "search", inputs: []string{"--tool", "--folder"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"tent", "--tool", up(f.Files.ID), "--folder", up(f.Folder.ID)}
	}},
	{command: "search", inputs: []string{"--area"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"tent", "--area", up(f.Area.ID)}
	}},
	{command: "docs create", inputs: []string{"--tool", "--folder", "--notify"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--tool", up(f.Files.ID), "--folder", up(f.Folder.ID), "--title", "Costs", "--audience", "chosen", "--notify", up(f.Anke.ID), "--body", "Four hundred."}
	}},
	{command: "docs move", inputs: []string{"--folder"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Document.ID), "--folder", up(f.Folder.ID)}
	}},
	{command: "docs uploads move", inputs: []string{"--folder"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.FilesUpload.ID), "--folder", up(f.FolderShownToClients.ID)}
	}},
	{command: "docs folders move", inputs: []string{"--folder"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.FolderShownToClients.ID), "--folder", up(f.Folder.ID)}
	}},
	{command: "docs move", inputs: []string{"--tool"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Document.ID, "--tool", up(f.Files.ID), "--top-level"}
	}},
	{command: "docs uploads move", inputs: []string{"--tool"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.FilesUpload.ID, "--tool", up(f.Files.ID), "--top-level"}
	}},
	{command: "docs folders move", inputs: []string{"--tool"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.FolderShownToClients.ID, "--tool", up(f.Files.ID), "--folder", f.Folder.ID}
	}},
	{command: "docs move", inputs: []string{"--after"}, prepare: arrangePlansByHand, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Document.ID, "--folder", f.Folder.ID, "--after", up(f.DocumentInFolder.ID)}
	}},
	{command: "docs uploads move", inputs: []string{"--before"}, prepare: arrangePlansByHand, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.FilesUpload.ID, "--folder", f.Folder.ID, "--before", up(f.DocumentInFolder.ID)}
	}},
	{command: "docs uploads move", inputs: []string{"--after"}, prepare: arrangePlansByHand, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.FilesUpload.ID, "--folder", f.Folder.ID, "--after", up(f.DocumentInFolder.ID)}
	}},
	{command: "docs move", inputs: []string{"--before"}, prepare: arrangePlansByHand, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Document.ID, "--folder", f.Folder.ID, "--before", up(f.DocumentInFolder.ID)}
	}},
	{command: "docs folders move", inputs: []string{"--after"}, prepare: arrangePlansByHand, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.FolderShownToClients.ID, "--folder", f.Folder.ID, "--after", up(f.DocumentInFolder.ID)}
	}},
	{command: "docs folders move", inputs: []string{"--before"}, prepare: arrangePlansByHand, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.FolderShownToClients.ID, "--folder", f.Folder.ID, "--before", up(f.DocumentInFolder.ID)}
	}},
	{command: "docs order", inputs: []string{"<toolId>", "--folder"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Files.ID), "manual", "--folder", up(f.Folder.ID)}
	}},
	{command: "docs book", inputs: []string{"<folderId>"}, prepare: func(e *testEnv) { e.fixture.Folder.IsBook = true }, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.ArchivedFolder.ID)}
	}},
	{command: "docs folders show", inputs: []string{"<folderId>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Folder.ID)}
	}},
	{command: "docs export", inputs: []string{"<folderId>"}, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Folder.ID), "--out", filepath.Join(e.t.TempDir(), "plans")}
	}},
	{command: "docs export", inputs: []string{"<folderId>", "--tool"}, prepare: func(e *testEnv) { e.server.KnowsNoTree = true }, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Folder.ID), "--tool", up(f.Files.ID), "--out", filepath.Join(e.t.TempDir(), "plans")}
	}},
	{command: "docs folders create", inputs: []string{"--tool", "--folder"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--tool", up(f.Files.ID), "--folder", up(f.Folder.ID), "--title", "Offers"}
	}},
	{command: "docs uploads create", inputs: []string{"--tool", "--area", "--folder"}, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{aFileToUpload(e), "--tool", up(f.Files.ID), "--area", up(f.Area.ID), "--folder", up(f.Folder.ID)}
	}},
	{command: "docs uploads create", inputs: []string{"--blob"}, prepare: func(e *testEnv) {
		e.server.Uploads = append(e.server.Uploads, &fakeapi.Upload{ID: storedBlobID, Circle: e.fixture.Area.ID, Filename: "notes.txt",
			ContentType: "text/plain", Content: []byte("Four hundred."), Size: 13, UploaderID: e.fixture.Bruno.ID})
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--blob", up(storedBlobID), "--tool", f.Files.ID}
	}},
	{command: "docs uploads versions create", inputs: []string{"--blob"}, prepare: func(e *testEnv) {
		e.server.Uploads = append(e.server.Uploads, &fakeapi.Upload{ID: storedBlobID, Circle: e.fixture.Area.ID, Filename: "notes.txt",
			ContentType: "text/plain", Content: []byte("Four hundred."), Size: 13, UploaderID: e.fixture.Bruno.ID})
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.FilesUpload.ID, "--blob", up(storedBlobID)}
	}},
	{command: "cards notes attachments create", inputs: []string{"--blob"}, prepare: func(e *testEnv) {
		e.server.Uploads = append(e.server.Uploads, &fakeapi.Upload{ID: storedBlobID, Circle: e.fixture.Area.ID, Filename: "notes.txt",
			ContentType: "text/plain", Content: []byte("Four hundred."), Size: 13, UploaderID: e.fixture.Bruno.ID})
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, "--blob", up(storedBlobID)}
	}},
	{command: "cards notes attachments show", inputs: []string{"<attachment>"}, prepare: withAnAttachment, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(attachmentID)}
	}},
	{command: "cards notes attachments download", inputs: []string{"<attachment>"}, prepare: withAnAttachment, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(attachmentID), "-o", filepath.Join(e.t.TempDir(), "research.md")}
	}},
	{command: "cards notes attachments delete", inputs: []string{"<attachment>"}, prepare: withAnAttachment, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.CardInTriage.ID, up(attachmentID)}
	}},
	{command: "docs comments create", inputs: []string{"--document"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Me too", "--document", up(f.Document.ID)}
	}},
	{command: "docs comments create", inputs: []string{"--upload"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Me too", "--upload", up(f.FilesUpload.ID)}
	}},
	{command: "docs comments react", inputs: []string{"--document"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Document.Comments[0].ID, "👍", "--document", up(f.Document.ID)}
	}},
	{command: "docs comments react", inputs: []string{"--upload"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.FilesUpload.Comments[0].ID, "👍", "--upload", up(f.FilesUpload.ID)}
	}},
	{command: "docs comments unreact", inputs: []string{"--document"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Document.Comments[0].ID, "👍", "--document", up(f.Document.ID)}
	}},
	{command: "docs comments unreact", inputs: []string{"--upload"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.FilesUpload.Comments[0].ID, "👍", "--upload", up(f.FilesUpload.ID)}
	}},
	{command: "docs comments edit", inputs: []string{"--upload"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.FilesUpload.Comments[0].ID, "Printed twice", "--upload", up(f.FilesUpload.ID)}
	}},
	{command: "docs comments edit", inputs: []string{"--document"}, prepare: func(e *testEnv) {
		e.fixture.Document.Comments[0].AuthorID = e.fixture.Bruno.ID
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Document.Comments[0].ID, "I can help twice", "--document", up(f.Document.ID)}
	}},
	{command: "docs comments delete", inputs: []string{"--upload"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.FilesUpload.Comments[0].ID, "--upload", up(f.FilesUpload.ID)}
	}},
	{command: "docs comments delete", inputs: []string{"--document"}, prepare: func(e *testEnv) {
		e.fixture.Document.Comments[0].AuthorID = e.fixture.Bruno.ID
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Document.Comments[0].ID, "--document", up(f.Document.ID)}
	}},
	{command: "messages create", inputs: []string{"--client-message-id"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Chat.ID, "Tent is booked", "--client-message-id", up(openStepID)}
	}},
	{command: "boards console write", inputs: []string{"--client-entry-id"}, prepare: func(e *testEnv) {
		e.server.OpenConsole(e.fixture.Board, e.fixture.Bruno)
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Board.ID, "Noted", "--client-entry-id", up(openStepID)}
	}},
	{command: "coordinators console write", inputs: []string{"--board", "--client-entry-id"}, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		coordinator := e.server.ClaimAs(f.Board, f.Agent, "planning")
		return []string{coordinator.ID, "Noted", "--board", up(f.Board.ID), "--client-entry-id", up(openStepID)}
	}},
	{command: "messages create", inputs: []string{"--reply-to"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Chat.ID, "Me!", "--reply-to", up(f.Chat.Messages[0].ID)}
	}},
	{command: "posts create", inputs: []string{"--tool", "--category", "--notify"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--tool", up(f.Posts.ID), "--category", up(f.Announcement.ID), "--title", "Setting up", "--audience", "chosen", "--notify", up(f.Anke.ID), "--body", "Friday."}
	}},
	{command: "decisions list", inputs: []string{"--status", "--label", "--applies-to-event"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Decisions.ID, "--status", up(f.Decisions.StatusOfRole("holds").ID), "--label", up(labelNamed(e, "Plain").ID), "--applies-to-event", up(f.OnceEvent.ID)}
	}},
	{command: "decisions list", inputs: []string{"--applies-to-card"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Decisions.ID, "--applies-to-card", up(f.CardInDoing.ID)}
	}},
	{command: "decisions create", inputs: []string{"--tool", "--status", "--decided-by", "--event", "--supersedes", "--applies-to-event"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--tool", up(f.Decisions.ID), "--title", "We meet on Tuesdays", "--status", up(f.Decisions.StatusOfRole("holds").ID),
			"--decided-by", up(f.Anke.ID), "--event", up(f.OnceEvent.ID), "--supersedes", up(f.Decision.ID), "--applies-to-event", up(f.AllDayEvent.ID)}
	}},
	{command: "decisions create", inputs: []string{"--revokes", "--applies-to-card"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--tool", f.Decisions.ID, "--title", "No more Mondays", "--revokes", up(f.Decision.ID), "--applies-to-card", up(f.CardInDoing.ID)}
	}},
	{command: "decisions edit", inputs: []string{"--status", "--decided-by", "--event", "--supersedes", "--applies-to-event"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.ProposedDecision.ID, "--status", up(f.Decisions.StatusOfRole("holds").ID), "--decided-by", up(f.Anke.ID),
			"--event", up(f.OnceEvent.ID), "--supersedes", up(f.Decision.ID), "--applies-to-event", up(f.AllDayEvent.ID)}
	}},
	{command: "decisions edit", inputs: []string{"--revokes", "--applies-to-card"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.ProposedDecision.ID, "--revokes", up(f.Decision.ID), "--applies-to-card", up(f.CardInDoing.ID)}
	}},
	{command: "decisions supersede", inputs: []string{"--status", "--decided-by", "--event", "--applies-to-event"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Decision.ID), "--title", "Tuesdays", "--status", up(f.Decisions.StatusOfRole("holds").ID), "--decided-by", up(f.Anke.ID),
			"--event", up(f.OnceEvent.ID), "--applies-to-event", up(f.AllDayEvent.ID)}
	}},
	{command: "decisions supersede", inputs: []string{"--applies-to-card"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Decision.ID, "--title", "Tuesdays", "--applies-to-card", up(f.CardInDoing.ID)}
	}},
	{command: "decisions revoke", inputs: []string{"--status", "--decided-by", "--event", "--applies-to-event"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Decision.ID), "--title", "No more", "--status", up(f.Decisions.StatusOfRole("holds").ID), "--decided-by", up(f.Anke.ID),
			"--event", up(f.OnceEvent.ID), "--applies-to-event", up(f.AllDayEvent.ID)}
	}},
	{command: "decisions revoke", inputs: []string{"--applies-to-card"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Decision.ID, "--title", "No more", "--applies-to-card", up(f.CardInDoing.ID)}
	}},
	{command: "decisions create", inputs: []string{"--label"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--tool", f.Decisions.ID, "--title", "We buy a tent", "--title", "We buy chairs", "--label", up(labelNamed(e, "Plain").ID)}
	}},
	{command: "decisions create", inputs: []string{"--notify"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--tool", f.Decisions.ID, "--title", "We buy a tent", "--status", "proposed", "--audience", "chosen", "--notify", up(f.Anke.ID)}
	}},
	{command: "decisions edit", inputs: []string{"--notify"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.ProposedDecision.ID, "--status", "holds", "--audience", "chosen", "--notify", up(f.Anke.ID)}
	}},
	{command: "decisions status", inputs: []string{"--notify"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.ProposedDecision.ID), "holds", "--audience", "chosen", "--notify", up(f.Anke.ID)}
	}},
	{command: "decisions supersede", inputs: []string{"--notify"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Decision.ID, "--title", "Tuesdays", "--audience", "chosen", "--notify", up(f.Anke.ID)}
	}},
	{command: "decisions revoke", inputs: []string{"--notify"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Decision.ID, "--title", "No more", "--audience", "chosen", "--notify", up(f.Anke.ID)}
	}},
	{command: "decisions entries move", inputs: []string{"--after"}, prepare: withTwoDecisionEntries, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Decision.ID), up(f.Decision.History[0].ID), "--after", up(f.Decision.History[1].ID)}
	}},
	{command: "decisions entries move", inputs: []string{"--before"}, prepare: withTwoDecisionEntries, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Decision.ID, f.Decision.History[1].ID, "--before", up(f.Decision.History[0].ID)}
	}},
	{command: "decisions label", inputs: []string{"<label>"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Decision.ID), up(labelNamed(e, "Plain").ID)}
	}},
	{command: "decisions unlabel", inputs: []string{"<label>"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Decision.ID), up(labelNamed(e, "Plain").ID)}
	}},
	{command: "events create", inputs: []string{"--tool", "--participant"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--tool", up(f.Calendar.ID), "--title", "Setting up", "--first-day", "2026-10-20", "--participant", up(f.Anke.ID)}
	}},
	{command: "events meeting agenda move", inputs: []string{"<item>", "--after"}, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		first, second := withAnAgenda(e)
		return []string{up(f.OnceEvent.ID), up(first.ID), "--after", up(second.ID)}
	}},
	{command: "events meeting agenda move", inputs: []string{"--before"}, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		first, second := withAnAgenda(e)
		return []string{f.OnceEvent.ID, up(second.DecisionID), "--before", up(first.DecisionID)}
	}},
	{command: "events meeting agenda remove", inputs: []string{"<item>"}, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		first, _ := withAnAgenda(e)
		return []string{up(f.OnceEvent.ID), up(first.ID)}
	}},
	{command: "events meeting outcome", inputs: []string{"<item>"}, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		first, _ := withAnAgenda(e)
		return []string{up(f.OnceEvent.ID), up(first.ID), "accepted"}
	}},
	{command: "events meeting close", inputs: []string{"--notify"}, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		withAnAgenda(e)
		return []string{up(f.OnceEvent.ID), "--audience", "chosen", "--notify", up(f.Anke.ID)}
	}},
	{command: "events edit", inputs: []string{"--participant"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.OnceEvent.ID, "--participant", up(f.Anke.ID)}
	}},
	{command: "posts edit", inputs: []string{"--category"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Post.ID, "--category", up(f.Heartbeat.ID)}
	}},
	{command: "todogroups create", inputs: []string{"--list"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--list", up(f.TodoList.ID), "--title", "Lights"}
	}},
	{command: "todogroups move", inputs: []string{"--after"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.StageGroup.ID, "--after", up(f.KitchenGroup.ID)}
	}},
	{command: "todogroups move", inputs: []string{"--before"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.KitchenGroup.ID, "--before", up(f.StageGroup.ID)}
	}},
	{command: "todolists create", inputs: []string{"--tool"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--tool", up(f.Todos.ID), "--title", "Packing"}
	}},
	{command: "todolists start", inputs: []string{"--tool", "--template"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--tool", up(f.Todos.ID), "--template", up(f.Template.ID)}
	}},
	{command: "todos create", inputs: []string{"--list", "--group", "--assignee", "--notify-when-done"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--list", up(f.TodoList.ID), "--group", up(f.StageGroup.ID), "--title", "Book the van", "--assignee", up(f.Anke.ID), "--notify-when-done", up(f.Anke.ID)}
	}},
	{command: "todos edit", inputs: []string{"--assignee", "--notify-when-done"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.LooseTodo.ID, "--assignee", up(f.Anke.ID), "--notify-when-done", up(f.Anke.ID)}
	}},
	{command: "todos series edit", inputs: []string{"--assignee", "--notify-when-done"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.Series.ID, "--assignee", up(f.Anke.ID), "--notify-when-done", up(f.Anke.ID), "--force"}
	}},
	{command: "todos mine", inputs: []string{"--after"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--after", up(f.GroupedTodo.ID)}
	}},
	{command: "todos move", inputs: []string{"--list", "--group", "--after"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.LooseTodo.ID, "--list", up(f.TodoList.ID), "--group", up(f.StageGroup.ID), "--after", up(f.GroupedTodo.ID)}
	}},
	{command: "todos move", inputs: []string{"--before"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.LooseTodo.ID, "--group", f.StageGroup.ID, "--before", up(f.GroupedTodo.ID)}
	}},
	{command: "todos subtasks create", inputs: []string{"--assignee"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.GroupedTodo.ID, "Measure", "--assignee", up(f.Anke.ID)}
	}},
	{command: "todos subtasks edit", inputs: []string{"<subtask>", "--assignee"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.GroupedTodo.ID, up(f.GroupedTodo.Subtasks[0].ID), "--assignee", up(f.Bruno.ID)}
	}},
	{command: "todos subtasks move", inputs: []string{"<subtask>", "--after"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.GroupedTodo.ID, up(f.GroupedTodo.Subtasks[0].ID), "--after", up(f.GroupedTodo.Subtasks[1].ID)}
	}},
	{command: "todos subtasks move", inputs: []string{"--before"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.GroupedTodo.ID, f.GroupedTodo.Subtasks[1].ID, "--before", up(f.GroupedTodo.Subtasks[0].ID)}
	}},
	{command: "todos subtasks complete", inputs: []string{"<subtask>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.GroupedTodo.ID, up(f.GroupedTodo.Subtasks[0].ID)}
	}},
	{command: "todos subtasks reopen", inputs: []string{"<subtask>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.GroupedTodo.ID, up(f.GroupedTodo.Subtasks[1].ID)}
	}},
	{command: "todos subtasks delete", inputs: []string{"<subtask>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{f.GroupedTodo.ID, up(f.GroupedTodo.Subtasks[0].ID)}
	}},
	{command: "uploads create", inputs: []string{"--area"}, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{aFileToUpload(e), "--area", up(f.Area.ID)}
	}},
	{command: "uploads create", inputs: []string{"--conversation"}, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{aFileToUpload(e), "--conversation", up(f.Conversation.ID)}
	}},
	{command: "work start", inputs: []string{"<card>"}, prepare: asAgent, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.CardInTriage.ID)}
	}},
	{command: "work stop", inputs: []string{"<card>"}, local: true, prepare: func(e *testEnv) {
		asAgent(e)
		e.run("", "work", "start", e.fixture.CardInTriage.ID)
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.CardInTriage.ID)}
	}},
	{command: "reminders set", inputs: []string{"<item>"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"comment", up(f.Post.Comments[0].ID), "--preset", "tomorrow"}
	}},
	{command: "reminders delete", inputs: []string{"<item>"}, prepare: func(e *testEnv) {
		e.server.Reminders = []*fakeapi.Reminder{{PersonID: e.fixture.Bruno.ID, SubjectID: e.fixture.Post.ID}}
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"post", up(f.Post.ID)}
	}},
	{command: "labels list", inputs: []string{"--area"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--area", up(f.Area.ID)}
	}},
	{command: "labels list", inputs: []string{"--board"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--board", up(f.Board.ID)}
	}},
	{command: "labels list", inputs: []string{"--tool"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"--tool", up(f.Files.ID)}
	}},
	{command: "labels create", inputs: []string{"--area"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Fresh", "--area", up(f.Area.ID)}
	}},
	{command: "labels create", inputs: []string{"--board"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Fresh", "--board", up(f.Board.ID)}
	}},
	{command: "labels create", inputs: []string{"--tool"}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Fresh", "--tool", up(f.Files.ID)}
	}},
	{command: "labels edit", inputs: []string{"<label>", "--board"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(labelNamed(e, "Stage::Ready").ID), "--board", up(f.Board.ID), "--color", "teal"}
	}},
	{command: "labels edit", inputs: []string{"--area"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Plain", "--area", up(f.Area.ID), "--color", "teal"}
	}},
	{command: "labels edit", inputs: []string{"--tool"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Draft", "--tool", up(f.Files.ID), "--color", "teal"}
	}},
	{command: "labels rename-scope", inputs: []string{"--board"}, prepare: withLabels, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Stage", "Phase", "--board", up(f.Board.ID)}
	}},
	{command: "labels rename-scope", inputs: []string{"--area"}, prepare: func(e *testEnv) {
		e.server.AddLabel(e.fixture.Area.ID, "", "Priority::High", "red")
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Priority", "Urgency", "--area", up(f.Area.ID)}
	}},
	{command: "labels rename-scope", inputs: []string{"--tool"}, prepare: func(e *testEnv) {
		e.server.AddLabel(e.fixture.Area.ID, e.fixture.Files.ID, "State::Draft", "red")
	}, args: func(_ *testEnv, f *fakeapi.Fixture) []string {
		return []string{"State", "Phase", "--tool", up(f.Files.ID)}
	}},
	{command: "labels move", inputs: []string{"<label>", "--board", "--after"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(labelNamed(e, "Stage::Ready").ID), "--board", up(f.Board.ID), "--after", up(labelNamed(e, "Stage::Late").ID)}
	}},
	{command: "labels move", inputs: []string{"--before"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Stage::Late", "--board", f.Board.ID, "--before", up(labelNamed(e, "Stage::Ready").ID)}
	}},
	{command: "labels move", inputs: []string{"--area"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Plain", "--area", up(f.Area.ID), "--first"}
	}},
	{command: "labels move", inputs: []string{"--tool"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Draft", "--tool", up(f.Files.ID), "--first"}
	}},
	{command: "labels delete", inputs: []string{"<label>", "--area"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(labelNamed(e, "Plain").ID), "--area", up(f.Area.ID)}
	}},
	{command: "labels delete", inputs: []string{"--board"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Stage::Late", "--board", up(f.Board.ID)}
	}},
	{command: "labels delete", inputs: []string{"--tool"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{"Draft", "--tool", up(f.Files.ID)}
	}},
	{command: "cards label", inputs: []string{"<label>"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.CardInDoing.ID), up(labelNamed(e, "Stage::Ready").ID)}
	}},
	{command: "cards unlabel", inputs: []string{"<label>"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.CardInDoing.ID), up(labelNamed(e, "Plain").ID)}
	}},
	{command: "docs label", inputs: []string{"<label>"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Document.ID), up(labelNamed(e, "Draft").ID)}
	}},
	{command: "docs unlabel", inputs: []string{"<label>"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.Document.ID), up(labelNamed(e, "Draft").ID)}
	}},
	{command: "docs uploads label", inputs: []string{"<label>"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.FilesUpload.ID), up(labelNamed(e, "Plain").ID)}
	}},
	{command: "docs uploads unlabel", inputs: []string{"<label>"}, prepare: withLabels, args: func(e *testEnv, f *fakeapi.Fixture) []string {
		return []string{up(f.FilesUpload.ID), up(labelNamed(e, "Plain").ID)}
	}},
}

func aFileToUpload(e *testEnv) string {
	path := filepath.Join(e.t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("Four hundred."), 0o600); err != nil {
		e.t.Fatal(err)
	}
	return path
}

// Lowercase is the form Minka keeps an ID in, and the one every version of it
// reads; one in capitals named nothing before Minka began to read IDs in any
// case, at some addresses without a word. Whatever case an ID is typed in, it
// goes out in lowercase.
func TestAnIDTypedInCapitalsGoesOutInLowercase(t *testing.T) {
	for _, run := range idsInCapitals {
		t.Run(run.command+" "+strings.Join(run.inputs, " "), func(t *testing.T) {
			e := newTestEnv(t)
			if run.prepare != nil {
				run.prepare(e)
			}
			before := len(e.server.Requests())
			args := append(strings.Fields(run.command), run.args(e, e.fixture)...)
			_, r := e.runJSON("", args...)
			expectCode(t, r, ExitOK)

			sent := e.server.Requests()[before:]
			if len(sent) == 0 && !run.local {
				t.Fatal("no request went out")
			}
			for _, request := range sent {
				for _, part := range []string{request.Path, request.Query, string(request.Body)} {
					for _, id := range anyCaseUUID.FindAllString(part, -1) {
						if id != strings.ToLower(id) {
							t.Errorf("%s %s carries the ID %s in capitals", request.Method, request.Path, id)
						}
					}
				}
			}
		})
	}
}

// A step or a subtask named by its ID in capitals is the line with that ID:
// the command finds it among the lines it read, says which one it took off,
// and takes it off.
func TestAStepNamedInCapitalsIsReallyDeleted(t *testing.T) {
	e := newTestEnv(t)
	withStepsSpelledInLetters(e)

	env, r := e.runJSON("", "cards", "steps", "delete", e.fixture.CardInTriage.ID, up(openStepID))
	expectCode(t, r, ExitOK)
	if data := decode(t, env.Data); data["wasOnCard"] != true || data["stepId"] != openStepID {
		t.Errorf("the step was not found on the card: %s", env.Data)
	}
	if len(e.fixture.CardInTriage.Steps) != 1 || e.fixture.CardInTriage.Steps[0].ID != doneStepID {
		t.Fatalf("the step is still on the card: %v", e.fixture.CardInTriage.Steps)
	}

	subtask := e.fixture.GroupedTodo.Subtasks[0].ID
	env, r = e.runJSON("", "todos", "subtasks", "delete", e.fixture.GroupedTodo.ID, up(subtask))
	expectCode(t, r, ExitOK)
	if data := decode(t, env.Data); data["wasOnTodo"] != true || data["subtaskId"] != subtask {
		t.Errorf("the subtask was not found on the to-do: %s", env.Data)
	}
	if slices.ContainsFunc(e.fixture.GroupedTodo.Subtasks, func(s *fakeapi.Subtask) bool { return s.ID == subtask }) {
		t.Fatal("the subtask is still on the to-do")
	}
}

// A person named in capitals together with an audience that takes nobody
// hears what is wrong with the audience, not that the person is no member.
func TestAPersonToTellInCapitalsIsReadAsThePerson(t *testing.T) {
	for _, command := range [][]string{
		{"docs", "create", "--tool", "{files}"},
		{"posts", "create", "--tool", "{posts}"},
	} {
		e := newTestEnv(t)
		args := slices.Clone(command)
		args[3] = map[string]string{"{files}": e.fixture.Files.ID, "{posts}": e.fixture.Posts.ID}[args[3]]
		args = append(args, "--title", "Costs", "--audience", "everybody", "--notify", up(e.fixture.Anke.ID), "--body", "Four hundred.")

		env, r := e.runJSON("", args...)
		expectCode(t, r, ExitValidation)
		if env.Meta["apiCode"] != apiCodeNotifyIDsWithoutChosenAudience {
			t.Errorf("%s: apiCode %v, want %s", command[0], env.Meta["apiCode"], apiCodeNotifyIDsWithoutChosenAudience)
		}
	}
}

// Every ID a command is given as an argument is handed on in lowercase; a
// short identifier of a card stays as it was typed and is looked up.
func TestAnArgumentThatIsAnIDIsHandedOnInLowercase(t *testing.T) {
	cmd := &cobra.Command{Use: "try"}
	args := []string{up(openStepID), "MNK-1A", "Some Text"}
	if err := requireArgs("cardId", "cardId", "text")(cmd, args); err != nil {
		t.Fatal(err)
	}
	if want := []string{openStepID, "MNK-1A", "Some Text"}; !slices.Equal(args, want) {
		t.Fatalf("arguments %q, want %q", args, want)
	}
}

// idInputsExcepted take no ID a person types: a sequence number, a place Minka
// hands over as it is, or an identifier of Basecamp.
var idInputsExcepted = map[string]string{
	"messages list --after":              "a sequence number",
	"messages list --before":             "a sequence number",
	"boards console show --after":        "a sequence number",
	"boards console show --before":       "a sequence number",
	"coordinators console show --after":  "a sequence number",
	"coordinators console show --before": "a sequence number",
	"posts list --before":                "a place Minka hands over",
	"todos completed --before":           "a place Minka hands over",
	"import basecamp --project":          "an ID of Basecamp",
	"areas create --category":            "a name of the organization's list",
}

// idFlagNames are the flags that take an ID wherever they are. The tree test
// finds a flag that takes an ID only by this list or by its help, which has to
// say "ID"; a new flag that takes one and says neither slips past it. A call of
// requireID on one line with the flag name written out, or a map key of such a
// name, is held against this list. A call split over lines, one with the name
// in a variable or on another receiver is not: todogroups move passes its flag
// in a variable and cards move passes neighbourCard, and both are covered only
// because --after and --before are on the list.
var idFlagNames = []string{"after", "before", "event", "applies-to-event", "supersedes", "revokes", "assignee", "notify-when-done", "notify", "ask", "person", "list", "group", "tool", "board", "folder", "document", "upload", "blob", "category", "area", "conversation", "column", "client-message-id", "client-entry-id", "reply-to", "participant", "template", "todo"}

// idPositions are the positions that take an ID among other names for a thing;
// a position whose name ends in "Id" takes nothing else and is held by the
// test of the arguments above.
var idPositions = []string{"<person>", "<card>", "<step>", "<subtask>", "<column>", "<item>", "<attachment>", "<label>"}

// A command that takes an ID is run with it in capitals above, or said here
// why it is not.
func TestEveryInputThatTakesAnIDIsRunInCapitals(t *testing.T) {
	covered := map[string]bool{}
	for _, run := range idsInCapitals {
		for _, input := range run.inputs {
			covered[run.command+" "+input] = true
		}
	}

	root := newApp(t.Context(), strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}, func(string) string { return "" }).newRootCmd()
	for _, path := range commandPaths(root) {
		cmd, _, err := root.Find(strings.Fields(path))
		if err != nil {
			t.Fatal(err)
		}
		var inputs []string
		for _, position := range idPositions {
			if strings.Contains(cmd.Use, position) {
				inputs = append(inputs, position)
			}
		}
		cmd.LocalFlags().VisitAll(func(flag *pflag.Flag) {
			if slices.Contains(idFlagNames, flag.Name) || regexp.MustCompile(`\bIDs?\b`).MatchString(flag.Usage) {
				inputs = append(inputs, "--"+flag.Name)
			}
		})
		for _, input := range inputs {
			key := path + " " + input
			if !covered[key] && idInputsExcepted[key] == "" {
				t.Errorf("%s takes an ID and is not run with one in capitals", key)
			}
		}
	}
}

// Every flag a command checks with requireID is one the tree test knows as
// taking an ID, whatever its help says.
func TestEveryFlagCheckedAsAnIDIsKnownToTakeOne(t *testing.T) {
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := regexp.MustCompile(`requireID\(cmd, "--([a-z-]+)"|"--([a-z-]+)": &`)
	found := 0
	for _, source := range sources {
		if strings.HasSuffix(source, "_test.go") {
			continue
		}
		content, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range checked.FindAllStringSubmatch(string(content), -1) {
			name := match[1] + match[2]
			found++
			if !slices.Contains(idFlagNames, name) {
				t.Errorf("%s checks --%s as an ID, and idFlagNames does not name it", source, name)
			}
		}
	}
	if found == 0 {
		t.Fatal("no flag checked as an ID was found; the pattern no longer matches the code")
	}
}

// Every position of every command whose name ends in "Id" takes an ID typed in
// capitals and hands it on in lowercase.
func TestEveryPositionThatTakesAnIDHandsItOnInLowercase(t *testing.T) {
	placeholder := regexp.MustCompile(`^<([^>]+)>$`)
	root := newApp(t.Context(), strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}, func(string) string { return "" }).newRootCmd()
	positions := 0
	for _, path := range commandPaths(root) {
		cmd, _, err := root.Find(strings.Fields(path))
		if err != nil {
			t.Fatal(err)
		}
		var args, names []string
		for _, word := range strings.Fields(cmd.Use)[1:] {
			match := placeholder.FindStringSubmatch(word)
			if match == nil {
				// Flags, alternatives and optional positions follow the
				// required ones.
				break
			}
			names = append(names, match[1])
			switch {
			case strings.HasSuffix(match[1], "Id"):
				args = append(args, up(openStepID))
				positions++
			case match[1] == "card":
				args = append(args, "MNK-1A")
			default:
				args = append(args, "some-name")
			}
		}
		if cmd.Args == nil || len(args) == 0 {
			continue
		}
		if err := cmd.Args(cmd, args); err != nil {
			t.Errorf("%s %q: %v", path, args, err)
			continue
		}
		for i, name := range names {
			if strings.HasSuffix(name, "Id") && args[i] != openStepID {
				t.Errorf("%s hands <%s> on as %s", path, name, args[i])
			}
		}
	}
	if positions == 0 {
		t.Fatalf("no position named ...Id was found in %d commands", len(commandPaths(root)))
	}
}

// An area named for a lookup is checked as an ID before anything is asked.
func TestAConversationLooksUpNoNameInAnAreaThatIsNoID(t *testing.T) {
	e := newTestEnv(t)
	before := len(e.server.Requests())

	_, r := e.runJSON("", "conversations", "with", "Anke", "--area", "nonsense")
	expectCode(t, r, ExitUsage)
	if sent := e.server.Requests()[before:]; len(sent) != 0 {
		t.Fatalf("%d requests went out, the first to %s", len(sent), sent[0].Path)
	}
}
