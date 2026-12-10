package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flownative/minka-cli/internal/fakeapi"
)

func pictureFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAPictureGoesInComesOutAndIsTakenOut(t *testing.T) {
	e := newTestEnv(t)
	area := e.fixture.Area
	content := onePixelPNG()

	env, r := e.runJSON("", "areas", "pictures", "set", area.ID, "logo", "--dark", pictureFile(t, "night.png", content))
	expectCode(t, r, ExitOK)
	held := area.Pictures["darkLogo"]
	if held == nil || !bytes.Equal(held.Bytes, content) || len(area.Pictures) != 1 {
		t.Fatalf("places %v", area.Pictures)
	}
	if got := decode(t, env.Data); got["logo"] != nil || got["darkLogo"] == nil {
		t.Fatalf("data %s", env.Data)
	}

	r = e.run("", "areas", "pictures", "show", area.ID, "--styled")
	expectCode(t, r, ExitOK)
	for _, want := range []string{"dark logo    " + held.ID + "  original, logo, logo2x\n", "logo         none\n", "dark banner  none\n"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("text lacks %q:\n%s", want, r.stdout)
		}
	}

	here := t.TempDir()
	t.Chdir(here)
	env, r = e.runJSON("", "areas", "pictures", "download", area.ID, "logo", "--dark", "--variant", "logo2x")
	expectCode(t, r, ExitOK)
	written, err := os.ReadFile(filepath.Join(here, "logo-dark-logo2x.png"))
	if err != nil || !bytes.Equal(written, content) {
		t.Fatalf("written %d bytes, %v", len(written), err)
	}
	picture, _ := json.Marshal(decode(t, env.Data)["picture"])
	if !strings.Contains(string(picture), `"signedUrl":null`) {
		t.Errorf("the picture is not handed on as sent: %s", picture)
	}

	runOK(t, e, "areas", "pictures", "remove", area.ID, "logo", "--dark")
	if len(area.Pictures) != 0 {
		t.Fatalf("places %v", area.Pictures)
	}
	// An empty place is taken out again without a word.
	runOK(t, e, "areas", "pictures", "remove", area.ID, "logo", "--dark")
}

func TestTheListOfAreasNamesThePictures(t *testing.T) {
	e := newTestEnv(t)
	runOK(t, e, "areas", "pictures", "set", e.fixture.Area.ID, "banner", pictureFile(t, "b.png", onePixelPNG()))

	env := runOK(t, e, "areas", "list")
	var areas []map[string]any
	if err := json.Unmarshal(env.Data, &areas); err != nil {
		t.Fatal(err)
	}
	for _, area := range areas {
		if area["pictures"] == nil {
			t.Fatalf("an area without pictures: %s", env.Data)
		}
	}
	if !strings.Contains(string(env.Data), "/pictures/"+e.fixture.Area.Pictures["banner"].ID+"/original") {
		t.Fatalf("data %s", env.Data)
	}
}

func TestAnEmptyPlaceAndAMissingRenderingAreNotFetched(t *testing.T) {
	e := newTestEnv(t)
	t.Chdir(t.TempDir())

	env, r := e.runJSON("", "areas", "pictures", "download", e.fixture.Area.ID, "banner")
	expectCode(t, r, ExitNotFound)
	if !strings.Contains(env.Error, "no banner") {
		t.Errorf("message %q", env.Error)
	}

	runOK(t, e, "areas", "pictures", "set", e.fixture.Area.ID, "banner", pictureFile(t, "b.png", onePixelPNG()))
	env, r = e.runJSON("", "areas", "pictures", "download", e.fixture.Area.ID, "banner", "--variant", "logo")
	expectCode(t, r, ExitUsage)
	if !strings.Contains(env.Hint, "original, display") {
		t.Errorf("hint %q", env.Hint)
	}
}

func TestAPictureIsRefusedForWhatMinkaRefuses(t *testing.T) {
	e := newTestEnv(t)
	area := e.fixture.Area

	r := e.run("", "areas", "pictures", "set", area.ID, "icon", pictureFile(t, "a.png", onePixelPNG()))
	expectCode(t, r, ExitUsage)

	env, r := e.runJSON("", "areas", "pictures", "set", area.ID, "logo", pictureFile(t, "a.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)))
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "notAnImage" || !strings.Contains(env.Hint, "SVG") {
		t.Errorf("meta %v, hint %q", env.Meta, env.Hint)
	}

	large := filepath.Join(t.TempDir(), "large.png")
	if err := os.WriteFile(large, onePixelPNG(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(large, fakeapi.AreaPictureMaxBytes+1); err != nil {
		t.Fatal(err)
	}
	env, _ = e.runJSON("", "areas", "pictures", "set", area.ID, "banner", large)
	if env.Meta["apiCode"] != "tooLarge" || !strings.Contains(env.Hint, "10 MB") {
		t.Errorf("meta %v, hint %q", env.Meta, env.Hint)
	}

	// Beyond what Minka takes for any file the picture does not travel, and
	// the refusal names the limit of a picture, not that of a file.
	sent := len(e.server.Requests())
	if err := os.Truncate(large, maxUploadBytes+1); err != nil {
		t.Fatal(err)
	}
	env, r = e.runJSON("", "areas", "pictures", "set", area.ID, "banner", large)
	expectCode(t, r, ExitUsage)
	if !strings.Contains(env.Error, "a picture of at most 10 MB") || strings.Contains(env.Error, maxUploadSize) {
		t.Errorf("a picture over every limit: %q", env.Error)
	}
	if now := len(e.server.Requests()); now != sent {
		t.Errorf("%d requests for a picture that cannot be sent", now-sent)
	}

	// Minka answers the former code, and it is told in the spelling of areas.
	area.Archived = true
	env, r = e.runJSON("", "areas", "pictures", "remove", area.ID, "logo")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "areaArchived" {
		t.Errorf("meta %v", env.Meta)
	}
	if len(area.Pictures) != 0 {
		t.Fatalf("places %v", area.Pictures)
	}
}

func TestOnlyTheTeamChangesThePicturesAndAClientReadsThem(t *testing.T) {
	e := newTestEnv(t)
	e.server.Tokens["minka_pat_client"] = e.fixture.Client.ID
	e.vars["MINKA_TOKEN"] = "minka_pat_client"

	runOK(t, e, "areas", "pictures", "show", e.fixture.Area.ID)
	env, r := e.runJSON("", "areas", "pictures", "set", e.fixture.Area.ID, "logo", pictureFile(t, "a.png", onePixelPNG()))
	expectCode(t, r, ExitNotFound)
	if !strings.Contains(env.Hint, "client") || len(e.fixture.Area.Pictures) != 0 {
		t.Errorf("hint %q, places %v", env.Hint, e.fixture.Area.Pictures)
	}
}
