package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flownative/minka-cli/internal/fakeapi"
	"github.com/flownative/minka-cli/internal/markdown"
)

// writePicture puts a picture into a directory of this machine; extra bytes
// after its end make another file of the same picture.
func writePicture(t *testing.T, path string, extra int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	content := append(onePixelPNG(), make([]byte, extra)...)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAPageWithLocalPicturesArisesFromOneCreate(t *testing.T) {
	e := newTestEnv(t)
	dir := t.TempDir()
	writePicture(t, filepath.Join(dir, "pictures", "stage.png"), 0)
	writePicture(t, filepath.Join(dir, "second.png"), 1)
	before := len(e.server.Uploads)

	body := "Intro\n\n![The stage](pictures/stage.png)\n\n![second.png](second.png)\n\nAgain: ![The stage](pictures/stage.png)\n\n![Elsewhere](https://example.com/p.png)"
	env := runOK(t, e, "docs", "create", "--tool", e.fixture.Files.ID, "--title", "With pictures", "--audience", "nobody",
		"--body", body, "--pictures-dir", dir)

	uploads := e.server.Uploads[before:]
	if len(uploads) != 2 || uploads[0].Filename != "stage.png" || uploads[1].Filename != "second.png" {
		t.Fatalf("uploads %+v: each file is to be stored once", uploads)
	}
	stage, second := uploads[0], uploads[1]
	got, _ := decode(t, env.Data)["body"].(string)
	placedStage := `<action-text-attachment sgid="` + stage.Handle() + `" presentation="gallery" caption="The stage"></action-text-attachment>`
	if strings.Count(got, placedStage) != 2 {
		t.Fatalf("body %q: the stage stands twice, captioned", got)
	}
	if !strings.Contains(got, `<action-text-attachment sgid="`+second.Handle()+`" presentation="gallery"></action-text-attachment>`) {
		t.Fatalf("body %q: words that are only the file name are no caption", got)
	}
	if !strings.Contains(got, `<a href="https://example.com/p.png">Elsewhere</a>`) {
		t.Fatalf("body %q: a picture elsewhere stays a link", got)
	}
	if !strings.Contains(env.Notice, markdown.WarningImages) {
		t.Fatalf("notice %q: the link says so", env.Notice)
	}
}

func TestAPictureThatNamesNoFileSendsNothing(t *testing.T) {
	e := newTestEnv(t)
	dir := t.TempDir()
	writePicture(t, filepath.Join(dir, "stage.png"), 0)
	uploads, documents := len(e.server.Uploads), len(e.fixture.Files.Documents)

	r := e.run("", "docs", "create", "--tool", e.fixture.Files.ID, "--title", "With pictures", "--audience", "nobody",
		"--body", "![The stage](stage.png)\n\n![Gone](gone.png)", "--pictures-dir", dir)
	expectCode(t, r, ExitUsage)
	if !strings.Contains(r.stdout, "the image gone.png names no file") {
		t.Fatalf("stdout %q stderr %q", r.stdout, r.stderr)
	}
	if len(e.server.Uploads) != uploads || len(e.fixture.Files.Documents) != documents {
		t.Fatal("a picture that names nothing sent something")
	}
}

// expectNothingSent runs a create whose pictures are refused, and checks
// that neither a file nor the document reached Minka.
func expectNothingSent(t *testing.T, e *testEnv, dir, body, want string) {
	t.Helper()
	uploads, documents := len(e.server.Uploads), len(e.fixture.Files.Documents)
	r := e.run("", "docs", "create", "--tool", e.fixture.Files.ID, "--title", "With pictures", "--audience", "nobody",
		"--body", body, "--pictures-dir", dir)
	expectCode(t, r, ExitUsage)
	if !strings.Contains(r.stdout, want) {
		t.Fatalf("stdout %q stderr %q, want %q", r.stdout, r.stderr, want)
	}
	if len(e.server.Uploads) != uploads || len(e.fixture.Files.Documents) != documents {
		t.Fatal("a refused picture sent something")
	}
}

func TestOnlyPicturesComeAlongFromMarkdown(t *testing.T) {
	e := newTestEnv(t)
	dir := t.TempDir()
	writePicture(t, filepath.Join(dir, "stage.png"), 0)
	if err := os.WriteFile(filepath.Join(dir, "notes.png"), []byte("only words"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plan.pdf"), []byte("%PDF-1.7\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	expectNothingSent(t, e, dir, "![The stage](stage.png) ![Notes](notes.png)", "which is no picture Minka shows (text/plain)")
	expectNothingSent(t, e, dir, "![The stage](stage.png) ![Plan](plan.pdf)", "which is no picture Minka shows (application/pdf)")
}

func TestAPicturePathStaysBelowItsDirectory(t *testing.T) {
	e := newTestEnv(t)
	outside := t.TempDir()
	writePicture(t, filepath.Join(outside, "secret.png"), 0)
	dir := filepath.Join(outside, "text")
	writePicture(t, filepath.Join(dir, "stage.png"), 0)

	for _, destination := range []string{"../secret.png", "pictures/../../secret.png", "%2E%2E/secret.png", filepath.ToSlash(filepath.Join(outside, "secret.png"))} {
		t.Run(destination, func(t *testing.T) {
			expectNothingSent(t, e, dir, "![The stage](stage.png) ![Secret]("+destination+")", "names a file outside "+dir)
		})
	}
}

func TestTheSamePictureUnderTwoPathsIsStoredOnce(t *testing.T) {
	e := newTestEnv(t)
	dir := t.TempDir()
	writePicture(t, filepath.Join(dir, "stage.png"), 0)
	writePicture(t, filepath.Join(dir, "copy", "stage.png"), 0)
	before := len(e.server.Uploads)

	env := runOK(t, e, "docs", "create", "--tool", e.fixture.Files.ID, "--title", "With pictures", "--audience", "nobody",
		"--body", "![One](stage.png)\n\n![Two](copy/stage.png)", "--pictures-dir", dir)

	if len(e.server.Uploads) != before+1 {
		t.Fatalf("%d uploads, want 1", len(e.server.Uploads)-before)
	}
	got, _ := decode(t, env.Data)["body"].(string)
	if strings.Count(got, `sgid="`+e.server.Uploads[before].Handle()+`"`) != 2 {
		t.Fatalf("body %q: both images stand for the one file", got)
	}
}

func TestAWriteMinkaRefusesAnywaySendsNoPicture(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	dir := t.TempDir()
	writePicture(t, filepath.Join(dir, "stage.png"), 0)
	before := len(e.server.Uploads)

	r := e.run("", "docs", "create", "--tool", f.Files.ID, "--title", "With pictures", "--audience", "chosen",
		"--notify", "nobody-of-this-area@example.com", "--body", "![The stage](stage.png)", "--pictures-dir", dir)
	if r.code == ExitOK {
		t.Fatal("an unknown person to tell was taken")
	}

	e.server.LockDocument(f.Document.ID)
	env, r := e.runJSON("", "docs", "edit", f.Document.ID, "--force", "--body", "![The stage](stage.png)", "--pictures-dir", dir)
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != apiCodeDocumentLocked {
		t.Fatalf("apiCode %v", env.Meta["apiCode"])
	}
	if len(e.server.Uploads) != before {
		t.Fatal("a picture was stored for a write Minka refuses")
	}
}

// picturesPage is a page of the export book with two pictures, one of them
// captioned, exported as files beside it.
type picturesPage struct {
	b              *exportBook
	page           *fakeapi.Document
	stage          *fakeapi.Upload
	out, pageBody  string
	uploadsBefore  int
	exportedAssets string
}

func exportPicturesPage(t *testing.T) picturesPage {
	t.Helper()
	b := newExportBook(t)
	e, f := b.e, b.e.fixture
	stage := &fakeapi.Upload{ID: "0192f3a4-5b6c-4d7e-8f90-0000000e0101", Circle: f.Area.ID, Filename: "Stage.png", ContentType: "image/png",
		Content: append(onePixelPNG(), 7), Size: len(onePixelPNG()) + 1, UploaderID: f.Bruno.ID, StandsInAText: true}
	e.server.Uploads = append(e.server.Uploads, stage)
	page := &fakeapi.Document{ID: "0192f3a4-5b6c-4d7e-8f90-0000000e0102", Title: "Pictures", FolderID: setupChapterID,
		Body: `<p>The plan:</p><action-text-attachment sgid="` + b.picture.Handle() + `" caption="The plan" presentation="gallery"></action-text-attachment>` +
			`<p>And <action-text-attachment sgid="` + stage.Handle() + `" presentation="gallery"></action-text-attachment> as it stands.</p>`,
		CreatedAt: b.costs.UpdatedAt, UpdatedAt: b.costs.UpdatedAt, CreatorID: f.Bruno.ID}
	f.Files.Documents = append(f.Files.Documents, page)
	f.Files.Arranged[setupChapterID] = append(f.Files.Arranged[setupChapterID], page.ID)

	out := filepath.Join(t.TempDir(), "setup")
	runOK(t, e, "docs", "export", setupChapterID, "--out", out)
	exported := readFile(t, filepath.Join(out, "pictures.md"))
	_, body, found := strings.Cut(exported, "\n# Pictures\n\n")
	if !found {
		t.Fatalf("export %q", exported)
	}
	return picturesPage{b: b, page: page, stage: stage, out: out, pageBody: body, uploadsBefore: len(e.server.Uploads), exportedAssets: filepath.Join(out, "pictures.assets")}
}

func TestAnExportWrittenBackUnchangedKeepsItsPictures(t *testing.T) {
	p := exportPicturesPage(t)
	e := p.b.e
	if !strings.Contains(p.pageBody, "![The plan](pictures.assets/plan.png)") || !strings.Contains(p.pageBody, "![Stage.png](pictures.assets/stage.png)") {
		t.Fatalf("exported body %q", p.pageBody)
	}

	runOK(t, e, "docs", "edit", p.page.ID, "--body", p.pageBody, "--pictures-dir", p.out, "--force")

	if len(e.server.Uploads) != p.uploadsBefore {
		t.Fatalf("%d uploads, want %d: a picture held already was sent again", len(e.server.Uploads), p.uploadsBefore)
	}
	plan := `<action-text-attachment sgid="` + p.b.picture.Handle() + `" presentation="gallery" caption="The plan"></action-text-attachment>`
	stage := `<action-text-attachment sgid="` + p.stage.Handle() + `" presentation="gallery"></action-text-attachment>`
	if !strings.Contains(p.page.Body, plan) || !strings.Contains(p.page.Body, stage) {
		t.Fatalf("body %q: the pictures changed", p.page.Body)
	}
}

func TestAPictureChangedLocallyIsSentAnew(t *testing.T) {
	p := exportPicturesPage(t)
	e := p.b.e
	writePicture(t, filepath.Join(p.exportedAssets, "stage.png"), 9)

	runOK(t, e, "docs", "edit", p.page.ID, "--body", p.pageBody, "--pictures-dir", p.out, "--force")

	if len(e.server.Uploads) != p.uploadsBefore+1 {
		t.Fatalf("%d uploads, want %d", len(e.server.Uploads), p.uploadsBefore+1)
	}
	sent := e.server.Uploads[len(e.server.Uploads)-1]
	if sent.Filename != "stage.png" || !strings.Contains(p.page.Body, `sgid="`+sent.Handle()+`"`) || strings.Contains(p.page.Body, p.stage.Handle()) {
		t.Fatalf("body %q: the changed picture stands in place of the old one", p.page.Body)
	}
	if !strings.Contains(p.page.Body, `sgid="`+p.b.picture.Handle()+`"`) {
		t.Fatalf("body %q: the unchanged picture stays", p.page.Body)
	}
}
