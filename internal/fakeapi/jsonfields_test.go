package fakeapi

import (
	"slices"
	"testing"
)

func TestRewriteKeepsOrderValuesAndUnknownFields(t *testing.T) {
	document := []byte(` {"b": 1.0, "a": [{"x": "<&>", "n": null}, 2, "s"], "big": 12345678901234567890, "eä<": {"x": true}} `)
	var seen []string
	out, err := rewriteFields(document, func(fields []jsonField) []jsonField {
		for _, field := range fields {
			seen = append(seen, field.Name)
		}
		return fields
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"b":1.0,"a":[{"x":"<&>","n":null},2,"s"],"big":12345678901234567890,"eä<":{"x":true}}`; string(out) != want {
		t.Errorf("got  %s\nwant %s", out, want)
	}
	// The innermost objects come first.
	if want := []string{"x", "n", "x", "b", "a", "big", "eä<"}; !slices.Equal(seen, want) {
		t.Errorf("seen %v, want %v", seen, want)
	}
}

func TestRewriteChangesEveryObjectAtAnyDepth(t *testing.T) {
	out, err := rewriteFields([]byte(`[{"id":1,"in":{"id":2}}]`), func(fields []jsonField) []jsonField {
		for i, field := range fields {
			if field.Name == "id" {
				return slices.Insert(slices.Clone(fields), i+1, jsonField{Name: "same", Value: field.Value})
			}
		}
		return fields
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := `[{"id":1,"same":1,"in":{"id":2,"same":2}}]`; string(out) != want {
		t.Errorf("got %s, want %s", out, want)
	}
}

func TestRewriteRefusesWhatIsNoJSON(t *testing.T) {
	for _, document := range []string{"", "<html>", `{"a":1} trailing`, `{"a":`} {
		if _, err := rewriteFields([]byte(document), func(fields []jsonField) []jsonField { return fields }); err == nil {
			t.Errorf("%q passed for JSON", document)
		}
	}
	for _, scalar := range []string{`"text"`, "12", "null"} {
		out, err := rewriteFields([]byte(scalar), func(fields []jsonField) []jsonField { return fields })
		if err != nil || string(out) != scalar {
			t.Errorf("%s came back as %s, %v", scalar, out, err)
		}
	}
}

func TestFieldsAndObjectAreOneLevel(t *testing.T) {
	fields, err := fieldsOf([]byte(` {"error": {"code": "x"}, "n": 1.50} `))
	if err != nil || len(fields) != 2 || string(fields[0].Value) != `{"code": "x"}` {
		t.Fatalf("fields %v, %v", fields, err)
	}
	if out := objectOf(fields); string(out) != `{"error":{"code": "x"},"n":1.50}` {
		t.Errorf("object %s", out)
	}
	for _, other := range []string{`[1]`, `"s"`, ``, `{`} {
		if _, err := fieldsOf([]byte(other)); err == nil {
			t.Errorf("%q passed for an object", other)
		}
	}
}
