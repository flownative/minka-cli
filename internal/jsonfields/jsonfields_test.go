package jsonfields

import (
	"encoding/json"
	"runtime"
	"sort"
	"strings"
	"testing"
)

var names = map[string]string{"projectId": "areaId", "project": "area"}

func TestWithNamesPutsInWhatAnObjectLacks(t *testing.T) {
	for name, c := range map[string]struct{ document, want string }{
		"in front, at any depth": {
			`{"id":"c1","projectId":"a1","in":[{"project":{"id":"a1","name":"N"},"n":1.0}],"later":"<kept>"}`,
			`{"id":"c1","areaId":"a1","projectId":"a1","in":[{"area":{"id":"a1","name":"N"},"project":{"id":"a1","name":"N"},"n":1.0}],"later":"<kept>"}`,
		},
		"spaces and numbers stay as written": {
			"{ \"big\": 12345678901234567890,\n  \"projectId\" : \"a1\" , \"e\\u00e4\": 1.50 }",
			"{ \"big\": 12345678901234567890,\n  \"areaId\":\"a1\",\"projectId\" : \"a1\" , \"e\\u00e4\": 1.50 }",
		},
		"one name there, the other not": {
			`{"area":"new","project":"old","projectId":"a1"}`,
			`{"area":"new","project":"old","areaId":"a1","projectId":"a1"}`,
		},
		"a value put in a second time carries its own": {
			`{"project":{"projectId":"a1"}}`,
			`{"area":{"areaId":"a1","projectId":"a1"},"project":{"areaId":"a1","projectId":"a1"}}`,
		},
		"a name written with an escape": {
			`{"proj\u0065ctId":null}`,
			`{"areaId":null,"proj\u0065ctId":null}`,
		},
		"a name inside a string is no field": {
			`{"text":"{\"projectId\":\"a1\"}","list":["projectId","project"]}`,
			`{"text":"{\"projectId\":\"a1\"}","list":["projectId","project"]}`,
		},
		"a list at the top": {`[{"projectId":1},{"areaId":2,"projectId":2}]`, `[{"areaId":1,"projectId":1},{"areaId":2,"projectId":2}]`},
		"a scalar":          {`"projectId"`, `"projectId"`},
	} {
		got := string(WithNames([]byte(c.document), names))
		if got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
		if !json.Valid([]byte(got)) {
			t.Errorf("%s: the result is no JSON: %s", name, got)
		}
	}
}

// A document that needs nothing, and one that is no JSON, is handed back
// itself and not a copy of it.
func TestWithNamesHandsBackTheSameBytes(t *testing.T) {
	for _, document := range []string{
		`{"areaId": "a1", "projectId": "a1", "in": {"area": 1, "project": 1}}`,
		`{"id": "c1"}`, `<html>projectId</html>`, `{"projectId":`, ``,
	} {
		in := []byte(document)
		out := WithNames(in, names)
		if len(out) != len(in) || (len(in) > 0 && &out[0] != &in[0]) {
			t.Errorf("%q came back as other bytes: %q", document, out)
		}
	}
}

// The work grows with the length of a document and not with its depth: ten
// thousand objects inside one another, each lacking a name, cost a small
// multiple of the document in memory. Reading every level anew would cost
// the depth times as much.
func TestTheWorkDoesNotGrowWithTheDepth(t *testing.T) {
	const depth = 10000
	document := []byte(strings.Repeat(`{"projectId":"a1","in":`, depth) + `null` + strings.Repeat(`}`, depth))

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	out := WithNames(document, names)
	runtime.ReadMemStats(&after)

	if strings.Count(string(out), `"areaId":"a1","projectId":"a1"`) != depth {
		t.Fatalf("not every level gained its name")
	}
	if allocated, bound := after.TotalAlloc-before.TotalAlloc, uint64(100*len(document)); allocated > bound {
		t.Errorf("allocated %d bytes for a document of %d, more than %d", allocated, len(document), bound)
	}
}

// A named field inside a named field doubles what is put in, at every level.
// A document that would grow past a small multiple of itself comes back as
// it is, at once.
func TestADocumentThatWouldGrowWithoutBoundIsLeftAlone(t *testing.T) {
	for _, depth := range []int{12, 40} {
		document := []byte(strings.Repeat(`{"project":`, depth) + `{"projectId":"a1"}` + strings.Repeat(`}`, depth))
		out := WithNames(document, names)
		if len(out) != len(document) || &out[0] != &document[0] {
			t.Fatalf("depth %d: %d bytes became %d", depth, len(document), len(out))
		}
	}

	// Named fields beside one another, and one level inside one another,
	// are what a document may hold.
	beside := []byte(`[` + strings.Repeat(`{"projectId":"a1","project":{"id":"a1","projectId":"a1"}},`, 500) + `null]`)
	out := WithNames(beside, names)
	if got := strings.Count(string(out), `"areaId"`); got != 1500 {
		t.Errorf("%d names were put in, want 1500", got)
	}
	if want := lengthWith(beside, sortedAdditions(beside)); int64(len(out)) != want {
		t.Errorf("counted %d bytes, wrote %d", want, len(out))
	}
}

func sortedAdditions(document []byte) []addition {
	additions := additionsFor(document, names)
	sort.SliceStable(additions, func(i, j int) bool { return additions[i].at < additions[j].at })
	return additions
}
