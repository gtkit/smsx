package smsprovider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"
)

// durationType is compared against config field types to find duration fields.
var durationType = reflect.TypeOf(time.Duration(0))

// DecodeConfig converts a provider configuration payload into the provider's own config type.
//
// It accepts three forms:
//
//   - T, returned unchanged
//   - *T, dereferenced (a nil pointer is an error)
//   - map[string]any, decoded into T using the json tags on T's fields
//
// The map form is what lets a consumer build a provider without importing that provider's
// package: the vendor config type stays an implementation detail of the provider module,
// while the caller supplies plain configuration data read from a file or environment.
//
// Anything else returns ErrInvalidConfig. Accepting arbitrary marshalable values would
// turn a caller mistake into a config silently decoded to zero values.
func DecodeConfig[T any](raw any) (T, error) {
	var zero T

	if cfg, ok := raw.(T); ok {
		return cfg, nil
	}
	if ptr, ok := raw.(*T); ok {
		if ptr == nil {
			return zero, fmt.Errorf("smsprovider: nil config pointer: %w", ErrInvalidConfig)
		}
		return *ptr, nil
	}

	payload, ok := raw.(map[string]any)
	if !ok {
		return zero, fmt.Errorf("smsprovider: unsupported config type %T: %w", raw, ErrInvalidConfig)
	}

	normalized, err := normalizePayload(payload, reflect.TypeOf(zero))
	if err != nil {
		return zero, err
	}

	encoded, err := json.Marshal(normalized)
	if err != nil {
		return zero, fmt.Errorf("smsprovider: encode config payload: %w: %w", ErrInvalidConfig, err)
	}

	dec := json.NewDecoder(bytes.NewReader(encoded))
	// Reject keys that match no field: an unmatched key is almost always a typo or a key
	// belonging to another provider's shape, and ignoring it yields a credential or
	// template that silently never applies.
	dec.DisallowUnknownFields()

	var out T
	if err := dec.Decode(&out); err != nil {
		return zero, fmt.Errorf("smsprovider: decode config payload: %w: %w", ErrInvalidConfig, err)
	}
	return out, nil
}

// normalizePayload returns a copy of payload with duration strings rewritten to nanosecond
// counts, guided by the shape of typ.
//
// It works on a copy so the caller's map is never mutated — callers commonly reuse the
// same config map across routes, and rewriting it underneath them would make the second
// use behave differently from the first.
//
// Numbers are carried as json.Number rather than float64 so large integers survive the
// round-trip; yunpian template IDs are int64 and would lose precision above 2^53 otherwise.
func normalizePayload(payload map[string]any, typ reflect.Type) (map[string]any, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("smsprovider: encode config payload: %w: %w", ErrInvalidConfig, err)
	}

	dec := json.NewDecoder(bytes.NewReader(encoded))
	dec.UseNumber()

	var copied map[string]any
	if err := dec.Decode(&copied); err != nil {
		return nil, fmt.Errorf("smsprovider: decode config payload: %w: %w", ErrInvalidConfig, err)
	}

	if err := convertDurations(copied, typ); err != nil {
		return nil, err
	}
	return copied, nil
}

// convertDurations rewrites string values bound for time.Duration fields into nanosecond
// counts, recursing through nested structs, maps and slices.
//
// encoding/json decodes time.Duration only as an integer nanosecond count, so a payload
// written as "30s" would otherwise leave the field at zero — a timeout that looks
// configured and is not.
func convertDurations(value any, typ reflect.Type) error {
	if typ == nil {
		return nil
	}
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}

	switch typ.Kind() {
	case reflect.Struct:
		fields, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		for i := range typ.NumField() {
			field := typ.Field(i)
			if !field.IsExported() {
				continue
			}
			key := payloadKey(field)
			if key == "" {
				continue
			}
			current, present := fields[key]
			if !present {
				continue
			}
			converted, err := convertDurationValue(current, field.Type, key)
			if err != nil {
				return err
			}
			if converted != nil {
				fields[key] = converted
				continue
			}
			if err := convertDurations(current, field.Type); err != nil {
				return err
			}
		}
	case reflect.Map:
		entries, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		elem := typ.Elem()
		for key, current := range entries {
			converted, err := convertDurationValue(current, elem, key)
			if err != nil {
				return err
			}
			if converted != nil {
				entries[key] = converted
				continue
			}
			if err := convertDurations(current, elem); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		items, ok := value.([]any)
		if !ok {
			return nil
		}
		elem := typ.Elem()
		for i, current := range items {
			converted, err := convertDurationValue(current, elem, fmt.Sprintf("[%d]", i))
			if err != nil {
				return err
			}
			if converted != nil {
				items[i] = converted
				continue
			}
			if err := convertDurations(current, elem); err != nil {
				return err
			}
		}
	}
	return nil
}

// convertDurationValue converts a single duration string to its nanosecond count.
//
// It returns (nil, nil) when the value needs no conversion, so callers can distinguish
// "converted" from "recurse into it".
func convertDurationValue(value any, typ reflect.Type, key string) (any, error) {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ != durationType {
		return nil, nil
	}
	text, ok := value.(string)
	if !ok {
		// Already numeric: the nanosecond form json handles natively.
		return nil, nil
	}
	parsed, err := time.ParseDuration(text)
	if err != nil {
		return nil, fmt.Errorf("smsprovider: field %q: invalid duration %q: %w", key, text, ErrInvalidConfig)
	}
	return json.Number(fmt.Sprintf("%d", int64(parsed))), nil
}

// payloadKey returns the payload key for a struct field, honouring its json tag.
// A field tagged "-" is skipped.
func payloadKey(field reflect.StructField) string {
	tag, ok := field.Tag.Lookup("json")
	if !ok {
		return field.Name
	}
	name, _, _ := strings.Cut(tag, ",")
	switch name {
	case "-":
		return ""
	case "":
		return field.Name
	default:
		return name
	}
}
