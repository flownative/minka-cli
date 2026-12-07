package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/flownative/minka-cli/internal/jsonfields"
)

// An older Minka calls an area a project and speaks that spelling alone: in
// its addresses, in the name of a query, in the fields of its answers and in
// the codes of its refusals. What stands here lets the rest of the client
// speak "area" to every Minka.

// areaCodes are the codes of the refusals that name an area as a Minka of
// the former spelling answers them, each with the code that says "area".
var areaCodes = map[string]string{
	"projectArchived":                 "areaArchived",
	"projectCategoryUnknown":          "areaCategoryUnknown",
	"projectDescriptionTooLong":       "areaDescriptionTooLong",
	"projectNameHasControlCharacters": "areaNameHasControlCharacters",
	"projectNameMissing":              "areaNameMissing",
	"projectNameTooLong":              "areaNameTooLong",
	"projectQuotaReached":             "areaQuotaReached",
	"projectWithoutClientAccess":      "areaWithoutClientAccess",
	"lastProjectMember":               "lastAreaMember",
	"personNotAProjectMember":         "personNotAnAreaMember",
	"principalNotAProjectMember":      "principalNotAnAreaMember",
	"unknownProjectStatus":            "unknownAreaStatus",
}

// areaCode is the code of a refusal in the spelling that says "area",
// whichever of the two the server answered, so that a refusal is told by one
// code on every Minka. A code that names no area comes back as it is.
func areaCode(code string) string {
	if area, former := areaCodes[code]; former {
		return area
	}
	return code
}

// areaFields are the fields of an answer that name the area, by the name a
// Minka of the former spelling gives them.
var areaFields = map[string]string{"projectId": "areaId", "project": "area"}

// withAreaNames puts "areaId" and "area" into every object of an answer that
// names the area by its former fields alone, in front of them, as a Minka
// that speaks both spellings orders them. The former fields stay, and an
// answer that needs nothing comes back byte for byte.
func withAreaNames(raw []byte) []byte {
	if !bytes.Contains(raw, []byte(`"project`)) {
		return raw
	}
	return jsonfields.WithNames(raw, areaFields)
}

// areaQuery names the area in a query under both spellings. A Minka of the
// former spelling passes over a name it does not know and would answer
// unnarrowed, without a word; one that reads both lets the new name win.
func areaQuery(values url.Values, areaID string) {
	values.Set("areaId", areaID)
	values.Set("projectId", areaID)
}

const (
	areasAddress  = "/areas"
	formerAddress = "/projects"
)

// inFormerSpelling is the former address of a path that begins with the
// areas, and false for every other path.
func inFormerSpelling(path string) (string, bool) {
	rest, areas := strings.CutPrefix(path, areasAddress)
	if !areas || (rest != "" && rest[0] != '/' && rest[0] != '?') {
		return "", false
	}
	return formerAddress + rest, true
}

// isNoAddress says whether an answer is the 404 of a server that has no such
// address: a page of its web, where Minka's own "not found" is JSON.
func isNoAddress(status int, raw []byte) bool {
	return status == http.StatusNotFound && !json.Valid(raw)
}

// isMinkas says whether an answer came from a handler of Minka and not from
// something in front of it: a refusal in Minka's shape, which names its code,
// or a success that is JSON or carries nothing. A proxy answers in JSON too,
// and a page can come with a 200.
func isMinkas(status int, raw []byte) bool {
	var refusal struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &refusal) == nil && refusal.Error.Code != "" {
		return true
	}
	succeeded := status >= 200 && status <= 299
	return succeeded && (len(bytes.TrimSpace(raw)) == 0 || json.Valid(raw))
}

// The spelling of the addresses a host knows the areas at.
const (
	spellingUnknown int32 = iota
	spellingArea
	spellingFormer
)
