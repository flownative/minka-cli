package markdown

import (
	"bytes"
	"html"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Picture is a file in Minka that an image of the text stands for: the
// handle that places it, and what decides its caption.
type Picture struct {
	Handle       string // the sgid of an action-text-attachment
	Presentation string // "gallery" for a picture shown where it stands, empty for a download
	Filename     string // the name of the file in Minka
	Caption      string // the caption it carries already, empty for a file new to the text
}

// LocalPictures are the destinations of the images in a text that name a
// file of this machine rather than an address, each once, in their order. An
// image inside a link is left out: it keeps only its words.
func LocalPictures(source string) []string {
	src := []byte(source)
	document := markdownParser.Parse(text.NewReader(src), parser.WithContext(parser.NewContext()))
	var found []string
	seen := map[string]bool{}
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.Link:
			return ast.WalkSkipChildren, nil
		case *ast.Image:
			destination := string(n.Destination)
			if IsLocalPath(destination) && !seen[destination] {
				seen[destination] = true
				found = append(found, destination)
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return found
}

// IsLocalPath says whether the destination of an image names a file rather
// than an address: it has no scheme, and is no fragment, query or address
// without a scheme. An absolute path is one too, to be refused rather than
// sent as a link.
func IsLocalPath(destination string) bool {
	trimmed := strings.TrimSpace(destination)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "?") || strings.HasPrefix(trimmed, "//") {
		return false
	}
	parsed, err := url.Parse(trimmed)
	// A Windows drive letter reads as a scheme of one letter.
	return err != nil || parsed.Scheme == "" || len(parsed.Scheme) == 1
}

// maxCaptionLength is the longest caption Minka keeps; it drops a longer one.
const maxCaptionLength = 1000

// WarningLongCaption says that a picture will stand without its caption.
const WarningLongCaption = "a picture's caption is longer than 1000 characters, and Minka drops it"

// PlacePictures sends each image whose destination is listed as the file it
// stands for, captioned with its words, rather than as a link.
func PlacePictures(pictures map[string]Picture) Option {
	return func(c *converter) {
		c.pictures = pictures
	}
}

// placePicture writes the attachment an image stands for, and reports false
// for an image that stands for none.
func (c *converter) placePicture(n *ast.Image) bool {
	picture, found := c.pictures[string(n.Destination)]
	if !found || c.linkDepth > 0 {
		return false
	}
	c.write(`<action-text-attachment sgid="` + html.EscapeString(picture.Handle) + `"`)
	if picture.Presentation != "" {
		c.write(` presentation="` + html.EscapeString(picture.Presentation) + `"`)
	}
	if caption := captionOf(string(bytes.TrimSpace(plainText(n, c.source))), picture); caption != "" {
		if utf8.RuneCountInString(caption) > maxCaptionLength {
			c.warn(WarningLongCaption)
		}
		c.write(` caption="` + html.EscapeString(caption) + `"`)
	}
	c.write(`></action-text-attachment>`)
	return true
}

// captionOf is the caption the words of an image give a file. Words that are
// only the file's name, as a reading view writes them for a file without a
// caption, keep the caption it has.
func captionOf(words string, picture Picture) string {
	if words == picture.Filename {
		return picture.Caption
	}
	return words
}
