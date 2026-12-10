package api

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

// DocumentPicture is a picture the current text of a document shows. Its key
// is nil until somebody gives it one, and stays on the file after a new one
// took its place.
type DocumentPicture struct {
	Key          *string `json:"key"`
	BlobID       string  `json:"blobId"`
	Filename     string  `json:"filename"`
	Caption      string  `json:"caption"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	PixelDensity int     `json:"pixelDensity"`
	ByteSize     int64   `json:"byteSize"`
	ContentType  string  `json:"contentType"`
	Checksum     string  `json:"checksum"` // MD5 of the file as it was sent, in Base64
	Places       int     `json:"places"`
}

// PictureReplacement is the answer to a new file for a picture. Changed is
// false where the file was the one the picture shows already.
type PictureReplacement struct {
	Changed bool            `json:"changed"`
	Picture DocumentPicture `json:"picture"`
	Version int             `json:"version"`
}

// DocumentPictures lists the pictures of a document's current text in the
// order of their first place.
func (c *Client) DocumentPictures(ctx context.Context, documentID string) (Result[[]DocumentPicture], error) {
	return request[[]DocumentPicture](ctx, c, http.MethodGet, documentPath(documentID)+"/pictures", nil)
}

// KeyDocumentPicture gives the picture named by its blob ID, or else by its
// file name, a key.
func (c *Client) KeyDocumentPicture(ctx context.Context, documentID, key, blobID, filename string) (Result[DocumentPicture], error) {
	body := map[string]string{"filename": filename}
	if blobID != "" {
		body = map[string]string{"blobId": blobID}
	}
	return request[DocumentPicture](ctx, c, http.MethodPut, documentPicturePath(documentID, key), body)
}

// ReplaceDocumentPicture sends the bytes of another file for the picture
// carrying the key. A density of 0 leaves it to what the file says.
func (c *Client) ReplaceDocumentPicture(ctx context.Context, documentID, key, filename, contentType string, density int, content io.Reader, size int64) (Result[PictureReplacement], error) {
	query := url.Values{"filename": {filename}}
	if density != 0 {
		query.Set("density", strconv.Itoa(density))
	}
	return send[PictureReplacement](ctx, c, c.uploads, http.MethodPost, documentPicturePath(documentID, key)+"/replacement?"+query.Encode(), content, contentType, size)
}

// documentPicturePath escapes a slash of the key, which the key may hold.
func documentPicturePath(documentID, key string) string {
	return documentPath(documentID) + "/pictures/" + url.PathEscape(key)
}
