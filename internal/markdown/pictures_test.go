package markdown

import (
	"slices"
	"strings"
	"testing"
)

func TestOnlyImagesNamingAFileAreLocalPictures(t *testing.T) {
	source := "![a](pics/a.png) ![b](/home/me/b.png) ![a again](pics/a.png)\n\n" +
		"![web](https://example.com/w.png) ![data](data:image/png;base64,AA) ![frag](#top) ![host](//cdn.example/x.png)\n\n" +
		"[![inside a link](pics/c.png)](https://example.com)\n\n```\n![code](pics/d.png)\n```"
	got := LocalPictures(source)
	if want := []string{"pics/a.png", "/home/me/b.png"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAPlacedPictureCarriesItsWordsAsCaption(t *testing.T) {
	pictures := map[string]Picture{
		"new.png":  {Handle: "n--1", Presentation: "gallery", Filename: "new.png"},
		"held.png": {Handle: "h--1", Presentation: "gallery", Filename: "Held.png", Caption: "As it was"},
	}
	cases := []struct{ name, source, want string }{
		{"words", `![A "stage"](new.png)`, `<p><action-text-attachment sgid="n--1" presentation="gallery" caption="A &#34;stage&#34;"></action-text-attachment></p>`},
		{"only the file name", `![new.png](new.png)`, `<p><action-text-attachment sgid="n--1" presentation="gallery"></action-text-attachment></p>`},
		{"no words", `![](new.png)`, `<p><action-text-attachment sgid="n--1" presentation="gallery"></action-text-attachment></p>`},
		{"held, its name", `![Held.png](held.png)`, `<p><action-text-attachment sgid="h--1" presentation="gallery" caption="As it was"></action-text-attachment></p>`},
		{"held, new words", `![Now](held.png)`, `<p><action-text-attachment sgid="h--1" presentation="gallery" caption="Now"></action-text-attachment></p>`},
		{"not listed", `![x](other.png)`, `<p><a href="other.png">x</a></p>`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ToHTML(c.source, PlacePictures(pictures)).HTML; got != c.want {
				t.Fatalf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

func TestACaptionMinkaDropsIsWarnedAbout(t *testing.T) {
	pictures := map[string]Picture{"new.png": {Handle: "n--1", Presentation: "gallery", Filename: "new.png"}}
	for _, c := range []struct {
		length int
		warned bool
	}{{1000, false}, {1001, true}} {
		result := ToHTML("!["+strings.Repeat("ä", c.length)+"](new.png)", PlacePictures(pictures))
		if slices.Contains(result.Warnings, WarningLongCaption) != c.warned {
			t.Errorf("a caption of %d characters: warnings %q", c.length, result.Warnings)
		}
	}
}
