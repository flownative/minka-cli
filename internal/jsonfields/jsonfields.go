// Package jsonfields gives the fields of the objects in a JSON document a
// second name, and leaves everything else as it was written: the order of
// the fields, the values, the spaces, the fields nobody here knows.
package jsonfields

import (
	"bytes"
	"encoding/json"
	"sort"
)

// WithNames puts a field named names[n] in front of every field named n,
// with the same value, in every object that has the one and not the other,
// at any depth. A document that needs none, and one that is no JSON, comes
// back as it is, the very same bytes.
//
// The document is read once from front to back, so the reading grows with
// its length and not with its depth. The result does grow with the depth of
// named fields inside named fields, since a value put in a second time
// carries its own: every such level doubles it. A document whose result
// would be longer than growth times its own length and room bytes more comes
// back as it is, with no name put in.
func WithNames(document []byte, names map[string]string) []byte {
	if !json.Valid(document) {
		return document
	}
	additions := additionsFor(document, names)
	if len(additions) == 0 {
		return document
	}
	sort.SliceStable(additions, func(i, j int) bool { return additions[i].at < additions[j].at })
	if lengthWith(document, additions) > growth*int64(len(document))+room {
		return document
	}
	var out bytes.Buffer
	out.Grow(len(document) + 64*len(additions))
	write(&out, document, 0, len(document), additions)
	return out.Bytes()
}

// A value repeated once at most doubles a document, and its names add a
// little: that is every document whose named fields do not lie inside one
// another. Twice that leaves a level of them inside one another; room is for
// the names of a document that is small.
const (
	growth = 4
	room   = 1024
)

// lengthWith is how long the document becomes with its additions, counted
// without writing it. A length past the limit of any document is counted as
// just past it. The additions are in the order of their places.
func lengthWith(document []byte, additions []addition) int64 {
	limit := growth*int64(len(document)) + room

	// behind[i] is what the additions from the i-th on put in. A value lies
	// behind its name, so what it carries is counted before it is needed.
	behind := make([]int64, len(additions)+1)
	for i := len(additions) - 1; i >= 0; i-- {
		added := additions[i]
		first := sort.Search(len(additions), func(j int) bool { return additions[j].at >= added.from })
		after := sort.Search(len(additions), func(j int) bool { return additions[j].at >= added.upTo })
		name, _ := json.Marshal(added.name)
		length := int64(len(name)) + 2 + int64(added.upTo-added.from) + behind[first] - behind[after]
		behind[i] = behind[i+1] + min(length, limit+1)
	}
	return int64(len(document)) + behind[0]
}

// addition is a field to put in at a place of the document: a name, and the
// value that stands between two other places.
type addition struct {
	at         int
	name       string
	from, upTo int
}

// field is a field of an object by its places in the document.
type field struct {
	name       string
	at         int // where its name begins
	from, upTo int // its value
}

// level is an object or a list the reading is inside of.
type level struct {
	at       int
	object   bool
	fields   []field
	awaiting bool // an object that has read a name and not yet its value
}

// additionsFor reads a document that is JSON and says what to put in where.
func additionsFor(document []byte, names map[string]string) []addition {
	var additions []addition
	var levels []level

	// closed notes a value that ended, for the object it is a value of.
	closed := func(from, upTo int) {
		if len(levels) == 0 {
			return
		}
		top := &levels[len(levels)-1]
		if top.object && top.awaiting {
			last := &top.fields[len(top.fields)-1]
			last.from, last.upTo = from, upTo
			top.awaiting = false
		}
	}

	for i := 0; i < len(document); {
		switch c := document[i]; c {
		case ' ', '\t', '\n', '\r', ',', ':':
			i++
		case '{', '[':
			levels = append(levels, level{at: i, object: c == '{'})
			i++
		case '}', ']':
			ended := levels[len(levels)-1]
			levels = levels[:len(levels)-1]
			additions = append(additions, missing(ended.fields, names)...)
			i++
			closed(ended.at, i)
		case '"':
			end := endOfString(document, i)
			if top := len(levels) - 1; top >= 0 && levels[top].object && !levels[top].awaiting {
				levels[top].fields = append(levels[top].fields, field{name: nameAt(document, i, end), at: i})
				levels[top].awaiting = true
			} else {
				closed(i, end)
			}
			i = end
		default:
			end := i
			for end < len(document) && !endsAScalar(document[end]) {
				end++
			}
			closed(i, end)
			i = end
		}
	}
	return additions
}

// missing are the fields an object lacks: one for each of its fields that
// has a second name which no field of the object carries.
func missing(fields []field, names map[string]string) []addition {
	var additions []addition
	for _, one := range fields {
		second, has := names[one.name]
		if !has {
			continue
		}
		there := false
		for _, other := range fields {
			if other.name == second {
				there = true
				break
			}
		}
		if !there {
			additions = append(additions, addition{at: one.at, name: second, from: one.from, upTo: one.upTo})
		}
	}
	return additions
}

func endsAScalar(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', ',', ']', '}':
		return true
	}
	return false
}

// endOfString is the place behind the string that begins at from.
func endOfString(document []byte, from int) int {
	for i := from + 1; i < len(document); i++ {
		switch document[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(document)
}

func nameAt(document []byte, from, upTo int) string {
	quoted := document[from:upTo]
	if !bytes.ContainsRune(quoted, '\\') {
		return string(quoted[1 : len(quoted)-1])
	}
	var name string
	_ = json.Unmarshal(quoted, &name)
	return name
}

// write copies the document between two places and puts in what belongs
// there. A value that is put in a second time carries its own additions.
func write(out *bytes.Buffer, document []byte, from, upTo int, additions []addition) {
	first := sort.Search(len(additions), func(i int) bool { return additions[i].at >= from })
	for i := first; i < len(additions) && additions[i].at < upTo; i++ {
		added := additions[i]
		out.Write(document[from:added.at])
		name, _ := json.Marshal(added.name)
		out.Write(name)
		out.WriteByte(':')
		write(out, document, added.from, added.upTo, additions)
		out.WriteByte(',')
		from = added.at
	}
	out.Write(document[from:upTo])
}
