package fakeapi

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"html"
	"image"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

func (s *Server) registerDocumentPictureRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/documents/{documentId}/pictures", s.authenticated(s.documentPictures))
	mux.HandleFunc("PUT /api/v1/documents/{documentId}/pictures/{key}", s.authenticated(s.keyDocumentPicture))
	mux.HandleFunc("POST /api/v1/documents/{documentId}/pictures/{key}/replacement", s.authenticated(s.replaceDocumentPicture))
}

// pictureKeyPattern is what Minka takes as the key of a picture.
var pictureKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._:/-]{1,200}$`)

var (
	attachmentSgid    = regexp.MustCompile(`\bsgid="([^"]*)"`)
	attachmentCaption = regexp.MustCompile(`\bcaption="([^"]*)"`)
)

// documentPicture is a picture of a document's current text: the file, how
// often the text shows it and the caption of its first place.
type documentPicture struct {
	file    *Upload
	caption string
	places  int
}

// SetPictureKey gives a picture of a document a key, as a script did before.
func (d *Document) SetPictureKey(blobID, key string) {
	if d.PictureKeys == nil {
		d.PictureKeys = map[string]string{}
	}
	d.PictureKeys[blobID] = key
}

// PictureChecksum is the checksum Minka lists for a file: the MD5 of its
// bytes as they were sent, in Base64.
func PictureChecksum(content []byte) string {
	sum := md5.Sum(content)
	return base64.StdEncoding.EncodeToString(sum[:])
}

func (s *Server) documentPictures(w http.ResponseWriter, r *http.Request, person *Person) {
	tool, document := s.visibleDocument(r.PathValue("documentId"), person)
	if document == nil {
		notFound(w)
		return
	}
	list := []any{}
	for _, picture := range s.picturesOf(tool, document) {
		list = append(list, pictureResource(document, picture))
	}
	writeJSON(w, http.StatusOK, list)
}

// keyDocumentPicture refuses in Minka's order: the document, the key, a write
// on it, then the picture named and a key another picture carries. A lock
// leaves the keys open.
func (s *Server) keyDocumentPicture(w http.ResponseWriter, r *http.Request, person *Person) {
	fields, ok := readBody(w, r)
	if !ok {
		return
	}
	tool, document, key, refused := s.documentAndKey(w, r, person)
	if refused {
		return
	}
	blobID, ok := stringField(w, fields, "blobId")
	if !ok {
		return
	}
	filename, ok := stringField(w, fields, "filename")
	if !ok {
		return
	}
	if blobID == nil && filename == nil {
		unprocessable(w, "pictureMissing", `Naming a picture needs the field "blobId" or "filename" of a picture in the text of the document.`)
		return
	}
	pictures := s.picturesOf(tool, document)
	var named []documentPicture
	for _, picture := range pictures {
		if blobID != nil && strings.EqualFold(picture.file.ID, *blobID) || blobID == nil && picture.file.Filename == *filename {
			named = append(named, picture)
		}
	}
	switch {
	case len(named) > 1:
		unprocessable(w, "pictureAmbiguous", `More than one picture in the text has this file name; name it by "blobId".`)
		return
	case len(named) == 0:
		unprocessable(w, "pictureNotInText", `The text of the document shows no picture by this "blobId" or "filename".`)
		return
	}
	for _, other := range pictures {
		if other.file.ID != named[0].file.ID && document.PictureKeys[other.file.ID] == key {
			writeJSON(w, http.StatusConflict, errorBody("pictureKeyTaken", "Another picture in this document carries this key."))
			return
		}
	}
	document.SetPictureKey(named[0].file.ID, key)
	writeJSON(w, http.StatusOK, pictureResource(document, named[0]))
}

// replaceDocumentPicture shows another file at every place of the picture
// carrying the key, as one edit of the text with a version. The file the
// picture shows already writes nothing.
func (s *Server) replaceDocumentPicture(w http.ResponseWriter, r *http.Request, person *Person) {
	tool, document, key, refused := s.documentAndKey(w, r, person)
	if refused {
		return
	}
	if document.Lock != nil {
		unprocessable(w, "documentLocked", "This document is locked. Its title and text stay as they are until someone on the team unlocks it.")
		return
	}
	var carrying []documentPicture
	for _, picture := range s.picturesOf(tool, document) {
		if document.PictureKeys[picture.file.ID] == key {
			carrying = append(carrying, picture)
		}
	}
	if len(carrying) == 0 {
		writeJSON(w, http.StatusNotFound, errorBody("pictureKeyUnknown", "No picture in the text of this document carries this key."))
		return
	}
	if document.SharedDraft != nil {
		sharedDraftWaiting(w)
		return
	}
	if document.CoEditing != nil && document.CoEditing.Unsaved {
		writeJSON(w, http.StatusConflict, errorBody("beingEdited", "Someone is writing in this document and hasn’t saved yet. Nothing was written; try again once it is saved."))
		return
	}

	density := 0
	switch r.URL.Query().Get("density") {
	case "":
	case "1":
		density = 1
	case "2":
		density = 2
	default:
		unprocessable(w, "densityUnknown", "The density of a picture is 1 or 2.")
		return
	}
	filename := phpTrim(r.URL.Query().Get("filename"))
	if filename == "" {
		unprocessable(w, "filenameMissing", `The query argument "filename" has to name the file.`)
		return
	}
	contentType := mediaType(r.Header.Get("Content-Type"))
	if contentType == "" {
		unprocessable(w, "contentTypeMissing", `The header "Content-Type" has to name the media type of the file.`)
		return
	}
	content, err := io.ReadAll(io.LimitReader(r.Body, MaxUploadBytes+1))
	if err != nil {
		malformed(w, "The bytes of the file did not arrive whole.")
		return
	}
	if len(content) > MaxUploadBytes {
		tooLarge(w, MaxUploadBytes)
		return
	}
	checksum := PictureChecksum(content)
	unchanged := true
	for _, picture := range carrying {
		unchanged = unchanged && PictureChecksum(picture.file.Content) == checksum
	}
	if unchanged {
		s.answerReplacement(w, tool, document, key, false)
		return
	}
	stored := mediaType(http.DetectContentType(content))
	if !isPicture(stored) {
		unprocessable(w, "notAPicture", "The file is no picture this server can read, so it replaces no picture. Nothing was stored.")
		return
	}

	file := &Upload{
		ID: newID(), Circle: tool.AreaID, Filename: filename, ContentType: stored, Size: len(content),
		Content: content, Display: displayRenderingOf(content, stored), PixelDensity: density,
		UploaderID: person.ID, StandsInAText: true,
	}
	s.Uploads = append(s.Uploads, file)
	document.versions()
	for _, picture := range carrying {
		document.Body = strings.ReplaceAll(document.Body, `sgid="`+picture.file.Handle()+`"`, `sgid="`+file.Handle()+`"`)
	}
	document.SetPictureKey(file.ID, key)
	document.CoEditing = nil
	document.UpdatedAt = later(s.aWholeSecond(), document.UpdatedAt.Add(time.Second))
	document.keepAVersion(person.ID, document.UpdatedAt)
	s.answerReplacement(w, tool, document, key, true)
}

// documentAndKey finds the document a write on its pictures goes to, and
// the key the address names.
func (s *Server) documentAndKey(w http.ResponseWriter, r *http.Request, person *Person) (*FilesTool, *Document, string, bool) {
	tool, document := s.visibleDocument(r.PathValue("documentId"), person)
	if document == nil {
		notFound(w)
		return nil, nil, "", true
	}
	key := r.PathValue("key")
	if !pictureKeyPattern.MatchString(key) {
		unprocessable(w, "pictureKeyMalformed", "A picture key is 1 to 200 letters, digits and the characters . _ : / -")
		return nil, nil, "", true
	}
	if s.refusedAsArchived(w, s.areaWithID(tool.AreaID)) || s.refusedAsAnArchivedEntry(w, tool, document.FolderID, document.Archived, "document") {
		return nil, nil, "", true
	}
	return tool, document, key, false
}

func (s *Server) answerReplacement(w http.ResponseWriter, tool *FilesTool, document *Document, key string, changed bool) {
	for _, picture := range s.picturesOf(tool, document) {
		if document.PictureKeys[picture.file.ID] == key {
			writeJSON(w, http.StatusOK, map[string]any{
				"changed": changed, "picture": pictureResource(document, picture), "version": len(document.versions()),
			})
			return
		}
	}
	writeJSON(w, http.StatusNotFound, errorBody("pictureKeyUnknown", "No picture in the text of this document carries this key."))
}

// picturesOf are the pictures of the document's text in the order of their
// first place.
func (s *Server) picturesOf(tool *FilesTool, document *Document) []documentPicture {
	var pictures []documentPicture
	at := map[string]int{}
	for _, element := range attachmentElement.FindAllString(document.Body, -1) {
		sgid := attachmentSgid.FindStringSubmatch(element)
		if sgid == nil {
			continue
		}
		if i, seen := at[sgid[1]]; seen {
			pictures[i].places++
			continue
		}
		var file *Upload
		for _, upload := range s.Uploads {
			if upload.Circle == tool.AreaID && upload.Handle() == sgid[1] && isPicture(upload.ContentType) {
				file = upload
			}
		}
		if file == nil {
			continue
		}
		caption := ""
		if found := attachmentCaption.FindStringSubmatch(element); found != nil {
			caption = html.UnescapeString(found[1])
		}
		at[sgid[1]] = len(pictures)
		pictures = append(pictures, documentPicture{file: file, caption: caption, places: 1})
	}
	return pictures
}

func pictureResource(document *Document, picture documentPicture) map[string]any {
	density := max(picture.file.PixelDensity, 1)
	width, height := 0, 0
	if config, _, err := image.DecodeConfig(bytes.NewReader(picture.file.Content)); err == nil {
		width, height = config.Width, config.Height
	}
	return map[string]any{
		"key": nullable(document.PictureKeys[picture.file.ID]), "blobId": picture.file.ID, "filename": picture.file.Filename,
		"caption": picture.caption, "width": width, "height": height, "pixelDensity": density,
		"byteSize": len(picture.file.Content), "contentType": picture.file.ContentType,
		"checksum": PictureChecksum(picture.file.Content), "places": picture.places,
	}
}
