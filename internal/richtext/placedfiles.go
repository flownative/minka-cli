package richtext

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// PlacedFile is a file standing in the source of a text: the handle that
// places it and how it stands there.
type PlacedFile struct {
	Handle       string
	Caption      string
	Presentation string
}

// PlacedFiles are the files a source places, by the lower-case ID of their
// file, the first place of each. A mention is no file and is left out.
func PlacedFiles(source string) map[string]PlacedFile {
	files := map[string]PlacedFile{}
	if !strings.Contains(source, "action-text-attachment") {
		return files
	}
	context := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(source), context)
	if err != nil {
		return files
	}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "action-text-attachment" && attribute(n, "content-type") != "application/vnd.minka.person" {
			handle := attribute(n, "sgid")
			if separator := strings.LastIndex(handle, "--"); separator > 0 {
				blobID := strings.ToLower(handle[:separator])
				if _, known := files[blobID]; !known {
					files[blobID] = PlacedFile{Handle: handle, Caption: attribute(n, "caption"), Presentation: attribute(n, "presentation")}
				}
			}
		}
		for _, child := range children(n) {
			visit(child)
		}
	}
	for _, n := range nodes {
		visit(n)
	}
	return files
}
