package fakeapi

import (
	"bytes"
	"encoding/json"
	"errors"
)

// jsonField is one field of an object, with its value as the document wrote it.
type jsonField struct {
	Name  string
	Value json.RawMessage
}

// rewriteFields changes the fields of the objects in a JSON document and
// leaves everything else as it was written. It hands the fields of every object in the document to change, the
// innermost objects first, and returns the document with what change gave
// back. A document that is no JSON comes back with an error.
func rewriteFields(document []byte, change func([]jsonField) []jsonField) ([]byte, error) {
	if !json.Valid(document) {
		return nil, errors.New("not a JSON document")
	}
	return rewrite(bytes.TrimSpace(document), change)
}

func rewrite(value json.RawMessage, change func([]jsonField) []jsonField) (json.RawMessage, error) {
	if len(value) == 0 || (value[0] != '{' && value[0] != '[') {
		return value, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(value))
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}

	var out bytes.Buffer
	if value[0] == '[' {
		out.WriteByte('[')
		for first := true; decoder.More(); first = false {
			element, err := next(decoder, change)
			if err != nil {
				return nil, err
			}
			if !first {
				out.WriteByte(',')
			}
			out.Write(element)
		}
		out.WriteByte(']')
		return out.Bytes(), nil
	}

	var fields []jsonField
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		element, err := next(decoder, change)
		if err != nil {
			return nil, err
		}
		fields = append(fields, jsonField{Name: name.(string), Value: element})
	}

	return objectOf(change(fields)), nil
}

// fieldsOf are the fields of one object in their order, with their values as
// written. Anything that is no object has none and is an error.
func fieldsOf(object []byte) ([]jsonField, error) {
	object = bytes.TrimSpace(object)
	if !json.Valid(object) || len(object) == 0 || object[0] != '{' {
		return nil, errors.New("not a JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(object))
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	var fields []jsonField
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		fields = append(fields, jsonField{Name: name.(string), Value: value})
	}
	return fields, nil
}

// objectOf writes fields as one object, in their order.
func objectOf(fields []jsonField) json.RawMessage {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, field := range fields {
		if i > 0 {
			out.WriteByte(',')
		}
		out.Write(quoted(field.Name))
		out.WriteByte(':')
		out.Write(field.Value)
	}
	out.WriteByte('}')
	return out.Bytes()
}

func next(decoder *json.Decoder, change func([]jsonField) []jsonField) (json.RawMessage, error) {
	var element json.RawMessage
	if err := decoder.Decode(&element); err != nil {
		return nil, err
	}
	return rewrite(element, change)
}

// quoted writes a name the way a server does that leaves "<" and "&" alone.
func quoted(name string) []byte {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(name)
	return bytes.TrimSpace(out.Bytes())
}
