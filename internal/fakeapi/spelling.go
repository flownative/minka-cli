package fakeapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// Spelling is which of the two names of an area a Minka answers to: "area",
// and "project", the name an older Minka gives it.
type Spelling int

const (
	// SpeaksBoth is a Minka that calls it an area and keeps the former
	// spelling answering beside it: the former addresses are served in place,
	// the former query name is read as the new one, an answer repeats the
	// area fields under their former names, and a refusal carries its former
	// code at every address, since one field holds one code.
	SpeaksBoth Spelling = iota
	// SpeaksProject is a Minka that knows the former spelling alone.
	SpeaksProject
	// SpeaksArea is a Minka that has dropped the former spelling.
	SpeaksArea
)

var (
	formerAddress = regexp.MustCompile(`^/api/v1/projects(/|$)`)
	areaAddress   = regexp.MustCompile(`^/api/v1/areas(/|$)`)
)

// formerFields are the fields of an answer that name the area, each with its
// name in the former spelling.
var formerFields = map[string]string{"areaId": "projectId", "area": "project"}

// formerCodes are the codes of the refusals that name the area, each with its
// code in the former spelling.
var formerCodes = map[string]string{
	"areaArchived":                 "projectArchived",
	"areaCategoryUnknown":          "projectCategoryUnknown",
	"areaDescriptionTooLong":       "projectDescriptionTooLong",
	"areaNameHasControlCharacters": "projectNameHasControlCharacters",
	"areaNameMissing":              "projectNameMissing",
	"areaNameTooLong":              "projectNameTooLong",
	"areaQuotaReached":             "projectQuotaReached",
	"areaWithoutClientAccess":      "projectWithoutClientAccess",
	"lastAreaMember":               "lastProjectMember",
	"personNotAnAreaMember":        "personNotAProjectMember",
	"principalNotAnAreaMember":     "principalNotAProjectMember",
	"unknownAreaStatus":            "unknownProjectStatus",
}

// inTheSpelling puts the spelling of this Minka around the handlers, which
// speak "area" alone.
func (s *Server) inTheSpelling(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		spelling := s.Spelling
		// The handlers know neither a former address nor the former name of
		// the query: a Minka that says "area" alone is the handlers themselves.
		if !strings.HasPrefix(r.URL.Path, "/api/v1/") || spelling == SpeaksArea {
			next.ServeHTTP(w, r)
			return
		}

		if spelling == SpeaksProject {
			if areaAddress.MatchString(r.URL.Path) {
				unknownAddress(w)
				return
			}
			withoutQuery(r, "areaId")
		}
		if formerAddress.MatchString(r.URL.Path) {
			r.URL.Path = "/api/v1/areas" + strings.TrimPrefix(r.URL.Path, "/api/v1/projects")
			r.URL.RawPath = ""
		}
		query := r.URL.Query()
		if former, named := query["projectId"]; named {
			if _, alsoNew := query["areaId"]; !alsoNew {
				query["areaId"] = former
			}
			delete(query, "projectId")
			r.URL.RawQuery = query.Encode()
		}

		answer := &answerInFormerNames{ResponseWriter: w, repeat: spelling == SpeaksBoth}
		next.ServeHTTP(answer, r)
		answer.send()
	})
}

func withoutQuery(r *http.Request, name string) {
	query := r.URL.Query()
	if _, named := query[name]; named {
		delete(query, name)
		r.URL.RawQuery = query.Encode()
	}
}

// answerInFormerNames holds back an answer in JSON until it is complete and
// sends it on with the former names. Anything else, such as the bytes of a
// file, passes as it is written.
type answerInFormerNames struct {
	http.ResponseWriter
	repeat  bool // beside the new names, and not in their place
	status  int
	held    bytes.Buffer
	holding bool
	decided bool
}

func (a *answerInFormerNames) WriteHeader(status int) {
	if a.decided {
		return
	}
	a.decided = true
	a.status = status
	a.holding = strings.HasPrefix(a.Header().Get("Content-Type"), "application/json")
	if !a.holding {
		a.ResponseWriter.WriteHeader(status)
	}
}

func (a *answerInFormerNames) Write(body []byte) (int, error) {
	if !a.decided {
		a.WriteHeader(http.StatusOK)
	}
	if a.holding {
		return a.held.Write(body)
	}
	return a.ResponseWriter.Write(body)
}

// Flush lets an answer that is not held back reach the client while it is
// written.
func (a *answerInFormerNames) Flush() {
	if flusher, ok := a.ResponseWriter.(http.Flusher); ok && a.decided && !a.holding {
		flusher.Flush()
	}
}

func (a *answerInFormerNames) send() {
	if !a.holding {
		return
	}
	body := a.held.Bytes()
	// As Minka does, an answer that names nothing of an area goes out byte
	// for byte.
	if bytes.Contains(body, []byte(`"area`)) || bytes.Contains(body, []byte("AreaM")) || bytes.Contains(body, []byte("AreaStatus")) {
		if former, err := inFormerNames(body, a.repeat); err == nil {
			body = former
		}
	}
	if a.Header().Get("Content-Length") != "" {
		a.Header().Set("Content-Length", strconv.Itoa(len(body)))
	}
	a.ResponseWriter.WriteHeader(a.status)
	_, _ = a.ResponseWriter.Write(body)
}

func inFormerNames(body []byte, repeat bool) ([]byte, error) {
	renamed, err := rewriteFields(body, func(fields []jsonField) []jsonField {
		var out []jsonField
		for _, field := range fields {
			former, known := formerFields[field.Name]
			switch {
			case !known:
				out = append(out, field)
			case !repeat:
				out = append(out, jsonField{Name: former, Value: field.Value})
			default:
				out = append(out, field)
				if !named(fields, former) {
					out = append(out, jsonField{Name: former, Value: field.Value})
				}
			}
		}
		return out
	})
	if err != nil {
		return nil, err
	}

	return withFormerCode(renamed), nil
}

// withFormerCode answers a refusal under its code in the former spelling. The code
// stands in the error of the answer itself and nowhere deeper.
func withFormerCode(body []byte) []byte {
	answer, err := fieldsOf(body)
	if err != nil {
		return body
	}
	for i, field := range answer {
		if field.Name != "error" {
			continue
		}
		refusal, err := fieldsOf(field.Value)
		if err != nil {
			return body
		}
		for j, detail := range refusal {
			var code string
			if detail.Name != "code" || json.Unmarshal(detail.Value, &code) != nil {
				continue
			}
			former, known := formerCodes[code]
			if !known {
				return body
			}
			refusal[j].Value = json.RawMessage(strconv.Quote(former))
			answer[i].Value = objectOf(refusal)
			return objectOf(answer)
		}
	}
	return body
}

func named(fields []jsonField, name string) bool {
	for _, field := range fields {
		if field.Name == name {
			return true
		}
	}
	return false
}
