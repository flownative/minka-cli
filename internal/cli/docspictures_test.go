package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flownative/minka-cli/internal/fakeapi"
)

// pictureInDocument stores a picture in the area of the document and has its
// text show it twice more, captioned once.
func pictureInDocument(e *testEnv, filename string) *fakeapi.Upload {
	f := e.fixture
	content := onePixelPNG()
	file := &fakeapi.Upload{ID: newTestID(), Circle: f.Files.AreaID, Filename: filename, ContentType: "image/png", Size: len(content), Content: content, StandsInAText: true}
	e.server.Uploads = append(e.server.Uploads, file)
	place := `<action-text-attachment sgid="` + file.Handle() + `" presentation="gallery"%s></action-text-attachment>`
	f.Document.Body += "<p>Intro</p>" + strings.Replace(place, "%s", ` caption="The stage"`, 1) + "<p>Again</p>" + strings.Replace(place, "%s", "", 1)
	return file
}

// writeOtherPicture writes a picture other than the one the text shows.
func writeOtherPicture(t *testing.T, extra int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stage@2x.png")
	writePicture(t, path, extra)
	return path
}

type listedPicture struct {
	Key          *string
	BlobID       string
	Filename     string
	Caption      string
	PixelDensity int
	Checksum     string
	Places       int
}

func TestAPictureOfADocumentIsKeyedAndGetsANewFileByItsKey(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	file := pictureInDocument(e, "stage.png")

	var listed []listedPicture
	if err := json.Unmarshal(runOK(t, e, "docs", "pictures", "list", f.Document.ID).Data, &listed); err != nil || len(listed) != 1 {
		t.Fatalf("listed %+v: %v", listed, err)
	}
	if got := listed[0]; got.Key != nil || got.BlobID != file.ID || got.Caption != "The stage" || got.Places != 2 || got.Checksum != fakeapi.PictureChecksum(file.Content) {
		t.Fatalf("listed %+v", got)
	}

	keyed := runOK(t, e, "docs", "pictures", "key", f.Document.ID, "stage.png", "guide/stage")
	if requests := e.server.WritingRequests(); len(requests) != 1 || requests[0].Path != "/api/v1/documents/"+f.Document.ID+"/pictures/guide%2Fstage" || string(requests[0].Body) != `{"filename":"stage.png"}` {
		t.Fatalf("requests %+v", requests)
	}
	if crumbFor(t, keyed.Breadcrumbs, "replace") != "minka docs pictures replace "+f.Document.ID+" guide/stage <file>" {
		t.Errorf("breadcrumbs %v", keyed.Breadcrumbs)
	}

	versions := len(f.Document.Versions)
	env := runOK(t, e, "docs", "pictures", "replace", f.Document.ID, "guide/stage", writeOtherPicture(t, 1), "--density", "2")
	var replaced struct {
		Changed bool
		Picture listedPicture
		Version int
	}
	if err := json.Unmarshal(env.Data, &replaced); err != nil || !replaced.Changed || replaced.Picture.Key == nil || *replaced.Picture.Key != "guide/stage" || replaced.Picture.PixelDensity != 2 || replaced.Picture.Filename != "stage@2x.png" {
		t.Fatalf("data %s: %v", env.Data, err)
	}
	newFile := e.server.Uploads[len(e.server.Uploads)-1]
	if strings.Count(f.Document.Body, newFile.Handle()) != 2 || strings.Contains(f.Document.Body, file.Handle()) || !strings.Contains(f.Document.Body, `caption="The stage"`) {
		t.Fatalf("body %q: both places show the new file, the caption kept", f.Document.Body)
	}
	if replaced.Version != len(f.Document.Versions) || len(f.Document.Versions) <= versions {
		t.Fatalf("version %d of %d: the replacement keeps one", replaced.Version, len(f.Document.Versions))
	}
	requests := e.server.WritingRequests()
	if last := requests[len(requests)-1]; last.Path != "/api/v1/documents/"+f.Document.ID+"/pictures/guide%2Fstage/replacement" || last.Query != "density=2&filename=stage%402x.png" || last.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("request %+v", last)
	}
}

// The file the picture shows already is not sent at all.
func TestTheFileAPictureShowsAlreadyIsNotSent(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	file := pictureInDocument(e, "stage.png")
	f.Document.SetPictureKey(file.ID, "stage")
	path := writeOtherPicture(t, 0)

	env := runOK(t, e, "docs", "pictures", "replace", f.Document.ID, "stage", path)
	var data struct {
		Changed bool
		Picture listedPicture
		Version *int
	}
	if err := json.Unmarshal(env.Data, &data); err != nil || data.Changed || data.Picture.BlobID != file.ID || data.Version != nil {
		t.Fatalf("data %s: %v", env.Data, err)
	}
	if requests := e.server.WritingRequests(); len(requests) != 0 {
		t.Fatalf("requests %+v: the same file went out", requests)
	}
}

// A key no picture carries is found out before the file travels.
func TestAKeyNoPictureCarriesSendsNoFile(t *testing.T) {
	e := newTestEnv(t)
	pictureInDocument(e, "stage.png")

	refused, r := e.runJSON("", "docs", "pictures", "replace", e.fixture.Document.ID, "stage", writeOtherPicture(t, 1))
	expectCode(t, r, ExitNotFound)
	if refused.Meta["apiCode"] != apiCodePictureKeyUnknown || !strings.Contains(refused.Hint, "minka docs pictures key "+e.fixture.Document.ID) {
		t.Fatalf("envelope %+v", refused)
	}
	if requests := e.server.WritingRequests(); len(requests) != 0 {
		t.Fatalf("requests %+v", requests)
	}
}

// A malformed key is refused as Minka would, before the list is read.
func TestAMalformedKeyIsRefusedBeforeAnyRequest(t *testing.T) {
	e := newTestEnv(t)
	pictureInDocument(e, "stage.png")

	refused, r := e.runJSON("", "docs", "pictures", "replace", e.fixture.Document.ID, "stage page", writeOtherPicture(t, 1))
	expectCode(t, r, ExitValidation)
	if refused.Meta["apiCode"] != apiCodePictureKeyMalformed || !strings.Contains(refused.Hint, "1 to 200 letters") {
		t.Fatalf("envelope %+v", refused)
	}
	if requests := e.server.WritingRequests(); len(requests) != 0 {
		t.Fatalf("requests %+v", requests)
	}
}

func TestTheRefusalsOfAPictureSayWhatToDo(t *testing.T) {
	notAPicture := filepath.Join(t.TempDir(), "stage.txt")
	if err := os.WriteFile(notAPicture, []byte("no picture at all"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		prepare func(e *testEnv)
		args    func(e *testEnv, t *testing.T) []string
		exit    int
		apiCode string
		hint    string
	}{
		{
			name:    "unsaved co-editing",
			prepare: func(e *testEnv) { e.server.LeaveACoEditingStepUnsaved(e.fixture.Document.ID) },
			args: func(e *testEnv, t *testing.T) []string {
				return []string{"replace", e.fixture.Document.ID, "stage", writeOtherPicture(t, 1)}
			},
			exit: ExitValidation, apiCode: apiCodeBeingEdited, hint: "once it is saved there",
		},
		{
			name: "no picture",
			args: func(e *testEnv, _ *testing.T) []string {
				return []string{"replace", e.fixture.Document.ID, "stage", notAPicture}
			},
			exit: ExitValidation, apiCode: apiCodeNotAPicture, hint: "Send a JPEG, PNG, GIF or WebP picture",
		},
		{
			name: "a key another picture carries",
			prepare: func(e *testEnv) {
				e.fixture.Document.SetPictureKey(pictureInDocument(e, "other.png").ID, "taken")
			},
			args: func(e *testEnv, _ *testing.T) []string {
				return []string{"key", e.fixture.Document.ID, "stage.png", "taken"}
			},
			exit: ExitValidation, apiCode: "pictureKeyTaken", hint: "Choose another key",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			file := pictureInDocument(e, "stage.png")
			e.fixture.Document.SetPictureKey(file.ID, "stage")
			if c.prepare != nil {
				c.prepare(e)
			}
			body, uploads := e.fixture.Document.Body, len(e.server.Uploads)
			refused, r := e.runJSON("", append([]string{"docs", "pictures"}, c.args(e, t)...)...)
			expectCode(t, r, c.exit)
			if refused.Meta["apiCode"] != c.apiCode || !strings.Contains(refused.Hint, c.hint) {
				t.Fatalf("envelope %+v", refused)
			}
			if e.fixture.Document.Body != body || len(e.server.Uploads) != uploads {
				t.Fatal("a refusal changed the text or stored a file")
			}
		})
	}
}
