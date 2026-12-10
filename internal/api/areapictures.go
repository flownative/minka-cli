package api

import (
	"context"
	"io"
	"net/http"
	"net/url"
)

// AreaPicture is the picture in one place of an area's look. Its ID changes
// with every picture put in, and Variants are the renderings Minka made of
// it, which differ between a logo and a banner and with the picture's size.
type AreaPicture struct {
	ID       string        `json:"id"`
	URL      string        `json:"url"` // the bytes of the original
	Variants []FileVariant `json:"variants"`
}

// AreaPictures are the four places of an area's look, each nil where it
// holds no picture.
type AreaPictures struct {
	Logo       *AreaPicture `json:"logo"`
	DarkLogo   *AreaPicture `json:"darkLogo"`
	Banner     *AreaPicture `json:"banner"`
	DarkBanner *AreaPicture `json:"darkBanner"`
}

// In is the picture of one place, kind "logo" or "banner".
func (p AreaPictures) In(kind string, dark bool) *AreaPicture {
	switch {
	case kind == "logo" && dark:
		return p.DarkLogo
	case kind == "logo":
		return p.Logo
	case dark:
		return p.DarkBanner
	default:
		return p.Banner
	}
}

// AreaPictureAddresses are the addresses of the originals as the list of
// areas names them, each nil for an empty place.
type AreaPictureAddresses struct {
	Logo       *string `json:"logo"`
	DarkLogo   *string `json:"darkLogo"`
	Banner     *string `json:"banner"`
	DarkBanner *string `json:"darkBanner"`
}

// AreaPictures reads the logo and the banner of an area.
func (c *Client) AreaPictures(ctx context.Context, areaID string) (Result[AreaPictures], error) {
	return request[AreaPictures](ctx, c, http.MethodGet, areaPath(areaID)+"/pictures", nil)
}

// PutAreaPicture puts a picture into one place and answers with all four.
// The bytes are sent as they are; Minka reads their type from them.
func (c *Client) PutAreaPicture(ctx context.Context, areaID, kind, theme, contentType string, content io.Reader, size int64) (Result[AreaPictures], error) {
	return send[AreaPictures](ctx, c, c.uploads, http.MethodPut, areaPicturePlacePath(areaID, kind, theme), content, contentType, size)
}

// RemoveAreaPicture empties one place; an empty place stays as it is.
func (c *Client) RemoveAreaPicture(ctx context.Context, areaID, kind, theme string) error {
	_, err := request[struct{}](ctx, c, http.MethodDelete, areaPicturePlacePath(areaID, kind, theme), nil)
	return err
}

// AreaPictureBytes opens one rendering of a picture the area shows for
// reading. The caller closes it. The address is built here, as for
// FileBytes, and never taken from an answer.
func (c *Client) AreaPictureBytes(ctx context.Context, areaID, pictureID, variant string) (*FileBytes, error) {
	return c.fetchBytes(ctx, areaPath(areaID)+"/pictures/"+url.PathEscape(pictureID)+"/"+url.PathEscape(variant))
}

func areaPicturePlacePath(areaID, kind, theme string) string {
	return areaPath(areaID) + "/pictures/" + url.PathEscape(kind) + "/" + url.PathEscape(theme)
}
