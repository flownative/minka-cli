package fakeapi

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
)

// AreaPictureMaxBytes is Minka's default limit for one picture.
const AreaPictureMaxBytes = 10_000_000

// AreaPicture is a picture in one place of an area's look. Every rendering
// carries the same bytes here; only their names follow Minka's.
type AreaPicture struct {
	ID          string
	ContentType string
	Bytes       []byte
	Variants    []string
}

// picturePlaces name the places by kind and theme of the address.
var picturePlaces = map[[2]string]string{
	{"logo", "light"}:   "logo",
	{"logo", "dark"}:    "darkLogo",
	{"banner", "light"}: "banner",
	{"banner", "dark"}:  "darkBanner",
}

// pictureTypes are the types of the bytes Minka takes as a picture.
var pictureTypes = []string{"image/jpeg", "image/png", "image/gif", "image/webp"}

func (s *Server) registerAreaPicturesRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/areas/{areaId}/pictures", s.authenticated(s.areaPictures))
	mux.HandleFunc("PUT /api/v1/areas/{areaId}/pictures/{kind}/{theme}", s.authenticated(s.putAreaPicture))
	mux.HandleFunc("DELETE /api/v1/areas/{areaId}/pictures/{kind}/{theme}", s.authenticated(s.removeAreaPicture))
	mux.HandleFunc("GET /api/v1/areas/{areaId}/pictures/{pictureId}/{variant}", s.answeringInBytes(s.areaPictureBytes))
}

func (s *Server) areaPictures(w http.ResponseWriter, r *http.Request, person *Person) {
	area := s.visibleArea(r.PathValue("areaId"), person)
	if area == nil {
		notFound(w)
		return
	}
	writeJSON(w, http.StatusOK, s.picturesResource(area))
}

// putAreaPicture refuses in the order of Minka's controller; an archived
// area is answered under the code's former name, as Minka still does.
func (s *Server) putAreaPicture(w http.ResponseWriter, r *http.Request, person *Person) {
	area, place, ok := s.picturePlace(w, r, person)
	if !ok {
		return
	}
	if r.ContentLength > AreaPictureMaxBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, errorBody("tooLarge", "The picture is too large."))
		return
	}
	content, err := io.ReadAll(io.LimitReader(r.Body, AreaPictureMaxBytes+1))
	switch {
	case err != nil:
		malformed(w, "The body could not be read.")
		return
	case len(content) > AreaPictureMaxBytes:
		writeJSON(w, http.StatusRequestEntityTooLarge, errorBody("tooLarge", "The picture is too large."))
		return
	case len(content) == 0:
		unprocessable(w, "pictureMissing", "The body carries no picture.")
		return
	}
	contentType := http.DetectContentType(content)
	if !slices.Contains(pictureTypes, contentType) {
		unprocessable(w, "notAnImage", "The body is no picture Minka reads.")
		return
	}

	variants := []string{"original", "logo", "logo2x"}
	if r.PathValue("kind") == "banner" {
		variants = []string{"original", "display"}
	}
	if area.Pictures == nil {
		area.Pictures = map[string]*AreaPicture{}
	}
	area.Pictures[place] = &AreaPicture{ID: newID(), ContentType: contentType, Bytes: content, Variants: variants}
	writeJSON(w, http.StatusOK, s.picturesResource(area))
}

func (s *Server) removeAreaPicture(w http.ResponseWriter, r *http.Request, person *Person) {
	area, place, ok := s.picturePlace(w, r, person)
	if !ok {
		return
	}
	delete(area.Pictures, place)
	w.WriteHeader(http.StatusNoContent)
}

// picturePlace finds the place a write addresses, refusing what Minka
// refuses before it reads the body.
func (s *Server) picturePlace(w http.ResponseWriter, r *http.Request, person *Person) (*Area, string, bool) {
	area := s.visibleArea(r.PathValue("areaId"), person)
	if area == nil || s.isAClient(person.ID) {
		notFound(w)
		return nil, "", false
	}
	if area.Archived {
		unprocessable(w, "projectArchived", "This area is archived. Nothing is written in it until it is put back in use.")
		return nil, "", false
	}
	place, known := picturePlaces[[2]string{r.PathValue("kind"), r.PathValue("theme")}]
	if !known {
		notFound(w)
		return nil, "", false
	}
	return area, place, true
}

func (s *Server) areaPictureBytes(w http.ResponseWriter, r *http.Request, person *Person) {
	area := s.visibleArea(r.PathValue("areaId"), person)
	if area == nil {
		notFound(w)
		return
	}
	var picture *AreaPicture
	for _, held := range area.Pictures {
		if held.ID == r.PathValue("pictureId") {
			picture = held
		}
	}
	if picture == nil {
		notFound(w)
		return
	}
	variant := r.PathValue("variant")
	if !slices.Contains(picture.Variants, variant) {
		writeJSON(w, http.StatusNotFound, errorBody("variantNotAvailable", fmt.Sprintf(`This picture has no rendering called "%s".`, variant)))
		return
	}
	w.Header().Set("Content-Type", picture.ContentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(picture.Bytes)))
	w.Header().Set("Cache-Control", "private, max-age=31536000")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(picture.Bytes)
	}
}

func (s *Server) picturesResource(area *Area) map[string]any {
	resource := map[string]any{}
	for _, place := range picturePlaces {
		picture := area.Pictures[place]
		if picture == nil {
			resource[place] = nil
			continue
		}
		base := s.URL + "/api/v1/areas/" + area.ID + "/pictures/" + picture.ID + "/"
		variants := []any{}
		for _, name := range picture.Variants {
			variants = append(variants, map[string]any{
				"name": name, "contentType": picture.ContentType, "byteSize": len(picture.Bytes),
				"url": base + name, "signedUrl": nil, "signedUrlExpiresAt": nil,
			})
		}
		resource[place] = map[string]any{"id": picture.ID, "url": base + "original", "variants": variants}
	}
	return resource
}

func (s *Server) pictureAddresses(area *Area) map[string]any {
	addresses := map[string]any{}
	for _, place := range picturePlaces {
		if picture := area.Pictures[place]; picture != nil {
			addresses[place] = s.URL + "/api/v1/areas/" + area.ID + "/pictures/" + picture.ID + "/original"
		} else {
			addresses[place] = nil
		}
	}
	return addresses
}
