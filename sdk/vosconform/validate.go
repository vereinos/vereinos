// Package vosconform checks a module against the contract of its
// endpoints /vos/export, /vos/erase, /vos/records and, with
// provides.exports, /vos/club-export, with provides.tools,
// /vos/mcp-tool, with provides.setup, /vos/setup, with provides.ledger,
// /vos/ledger and, with provides.imports, /vos/import/{kind}/check and
// /save (sdk/pflicht-endpunkte.md, schemas in sdk/contracts). Validate checks one answer against a schema;
// the package conformtest puts a module through every check of the
// contract in a test. ValidateHelpers and CheckGuestRights check what a
// module reads from the helper directory of the core and the guest
// rights of its manifest.
//
// It only uses the standard library and imports nothing of core/ or
// modules/, so every module can use it in its tests.
package vosconform

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"

	"vereinos.org/vereinos/sdk/contracts"
)

// The contracts of the endpoints /vos/*. /vos/records may answer in
// Records or RecordsV2 (RecordsContract tells which); RecordsV2 is the
// one to use.
const (
	Export    = "vos-export.v1"
	Erase     = "vos-erase.v1"
	Records   = "vos-records.v1"
	RecordsV2 = "vos-records.v2"
	Error     = "vos-error.v1"
)

var contractName = regexp.MustCompile(`^[a-z][a-z0-9-]*\.v[1-9][0-9]*$`)

// Validate checks body against the schema of contract, such as
// "vos-export.v1", from sdk/contracts. It knows the subset of JSON Schema
// 2020-12 the schemas of the contracts use and refuses a schema with any
// other keyword rather than pass it unchecked. For vos-records it also
// checks that every record id appears once.
//
// Errors name the place in body and the rule, never a value of body: an
// answer may hold personal data.
func Validate(contract string, body []byte) error {
	root, err := load(contract)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	var v any
	if err := dec.Decode(&v); err != nil {
		return fmt.Errorf("%s: invalid JSON: %w", contract, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: more than one JSON value", contract)
	}
	s := schema{root: root}
	if err := s.check(root, v, "$"); err != nil {
		return fmt.Errorf("%s: %w", contract, err)
	}
	if strings.HasPrefix(contract, "vos-records.") {
		return uniqueIDs(contract, v)
	}
	return nil
}

// RecordsContract returns the contract an answer of /vos/records claims,
// Records or RecordsV2, so the caller knows which schema to validate it
// against. Any other contract, a missing one or a body that is not a JSON
// object is an error. Like Validate, the error never holds a value of
// body.
func RecordsContract(body []byte) (string, error) {
	var env map[string]json.RawMessage
	if json.Unmarshal(body, &env) != nil {
		return "", errors.New("vos-records: not a JSON object")
	}
	raw, ok := env["contract"]
	if !ok {
		return "", errors.New("vos-records: $: contract missing")
	}
	var c string
	if json.Unmarshal(raw, &c) != nil {
		return "", errors.New("vos-records: $.contract: wrong type, want string")
	}
	switch c {
	case Records, RecordsV2:
		return c, nil
	}
	return "", fmt.Errorf("vos-records: $.contract: neither %s nor %s", Records, RecordsV2)
}

func uniqueIDs(contract string, v any) error {
	obj, _ := v.(map[string]any)
	records, _ := obj["records"].([]any)
	seen := map[string]bool{}
	for i, r := range records {
		rec, _ := r.(map[string]any)
		id, _ := rec["id"].(string)
		if seen[id] {
			return fmt.Errorf("%s: $.records[%d].id: appears twice", contract, i)
		}
		seen[id] = true
	}
	return nil
}

// load reads the schema of contract and checks that it uses known
// keywords only.
func load(contract string) (map[string]any, error) {
	if !contractName.MatchString(contract) {
		return nil, fmt.Errorf("vosconform: invalid contract name %q", contract)
	}
	raw, err := contracts.FS.ReadFile(contract + ".json")
	if err != nil {
		return nil, fmt.Errorf("vosconform: unknown contract %q: %w", contract, err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("vosconform: schema %s: %w", contract, err)
	}
	if err := supported(root, "#"); err != nil {
		return nil, fmt.Errorf("vosconform: schema %s: %w", contract, err)
	}
	return root, nil
}

// keywords the validator applies, and annotations it may ignore.
var (
	applied = map[string]bool{
		"$ref": true, "const": true, "enum": true, "type": true,
		"properties": true, "required": true, "additionalProperties": true, "propertyNames": true,
		"minProperties": true, "maxProperties": true,
		"items": true, "minItems": true, "maxItems": true, "uniqueItems": true,
		"pattern": true, "minLength": true, "maxLength": true,
		"minimum": true, "maximum": true,
	}
	annotations = map[string]bool{
		"$schema": true, "$id": true, "$comment": true, "$defs": true,
		"title": true, "description": true, "default": true, "examples": true, "format": true,
	}
)

// supported walks a schema and fails at the first keyword it does not
// know.
func supported(s any, at string) error {
	m, ok := s.(map[string]any)
	if !ok {
		if _, ok := s.(bool); ok {
			return nil
		}
		return fmt.Errorf("%s: a schema must be an object or a boolean", at)
	}
	for k, v := range m {
		switch {
		case k == "properties" || k == "$defs":
			children, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("%s/%s: not an object", at, k)
			}
			for name, child := range children {
				if err := supported(child, at+"/"+k+"/"+name); err != nil {
					return err
				}
			}
		case k == "items" || k == "additionalProperties" || k == "propertyNames":
			if err := supported(v, at+"/"+k); err != nil {
				return err
			}
		case k == "$ref":
			if ref, _ := v.(string); !strings.HasPrefix(ref, "#/$defs/") {
				return fmt.Errorf("%s/$ref: only #/$defs/… is supported", at)
			}
		case applied[k] || annotations[k]:
		default:
			return fmt.Errorf("%s: unsupported keyword %q", at, k)
		}
	}
	return nil
}

type schema struct{ root map[string]any }

func (s schema) check(sch, v any, at string) error {
	m, ok := sch.(map[string]any)
	if !ok {
		if b, _ := sch.(bool); !b {
			return fmt.Errorf("%s: not allowed", at)
		}
		return nil
	}
	if ref, ok := m["$ref"].(string); ok {
		defs, _ := s.root["$defs"].(map[string]any)
		target, ok := defs[strings.TrimPrefix(ref, "#/$defs/")]
		if !ok {
			return fmt.Errorf("%s: unknown $ref %s", at, ref)
		}
		if err := s.check(target, v, at); err != nil {
			return err
		}
	}
	if c, ok := m["const"]; ok && !reflect.DeepEqual(c, v) {
		return fmt.Errorf("%s: not the constant of the contract", at)
	}
	if enum, ok := m["enum"].([]any); ok && !containsJSON(enum, v) {
		return fmt.Errorf("%s: not one of the allowed values", at)
	}
	if t, ok := m["type"]; ok && !hasType(t, v) {
		return fmt.Errorf("%s: wrong type, want %v", at, t)
	}
	switch v := v.(type) {
	case map[string]any:
		return s.object(m, v, at)
	case []any:
		return s.array(m, v, at)
	case string:
		n := utf8.RuneCountInString(v)
		if min, ok := m["minLength"].(float64); ok && float64(n) < min {
			return fmt.Errorf("%s: shorter than %v", at, min)
		}
		if max, ok := m["maxLength"].(float64); ok && float64(n) > max {
			return fmt.Errorf("%s: longer than %v", at, max)
		}
		if p, ok := m["pattern"].(string); ok {
			re, err := regexp.Compile(p)
			if err != nil {
				return fmt.Errorf("%s: pattern of the schema: %w", at, err)
			}
			if !re.MatchString(v) {
				return fmt.Errorf("%s: does not match %s", at, p)
			}
		}
	case float64:
		if min, ok := m["minimum"].(float64); ok && v < min {
			return fmt.Errorf("%s: below %v", at, min)
		}
		if max, ok := m["maximum"].(float64); ok && v > max {
			return fmt.Errorf("%s: above %v", at, max)
		}
	}
	return nil
}

func (s schema) object(m map[string]any, obj map[string]any, at string) error {
	req, _ := m["required"].([]any)
	for _, k := range req {
		if _, ok := obj[k.(string)]; !ok {
			return fmt.Errorf("%s: %v missing", at, k)
		}
	}
	if min, ok := m["minProperties"].(float64); ok && float64(len(obj)) < min {
		return fmt.Errorf("%s: fewer than %v properties", at, min)
	}
	if max, ok := m["maxProperties"].(float64); ok && float64(len(obj)) > max {
		return fmt.Errorf("%s: more than %v properties", at, max)
	}
	props, _ := m["properties"].(map[string]any)
	for k, child := range obj {
		if names, ok := m["propertyNames"]; ok {
			if err := s.check(names, k, at+" (property name)"); err != nil {
				return err
			}
		}
		if p, ok := props[k]; ok {
			if err := s.check(p, child, at+"."+k); err != nil {
				return err
			}
		} else if ap, ok := m["additionalProperties"]; ok {
			// The key name is left out: it comes from the module and may
			// carry any text into the core's log.
			if err := s.check(ap, child, at+".*"); err != nil {
				return fmt.Errorf("%s: a property not in the contract: %w", at, err)
			}
		}
	}
	return nil
}

func (s schema) array(m map[string]any, arr []any, at string) error {
	if min, ok := m["minItems"].(float64); ok && float64(len(arr)) < min {
		return fmt.Errorf("%s: fewer than %v items", at, min)
	}
	if max, ok := m["maxItems"].(float64); ok && float64(len(arr)) > max {
		return fmt.Errorf("%s: more than %v items", at, max)
	}
	if u, _ := m["uniqueItems"].(bool); u {
		for i := range arr {
			if containsJSON(arr[:i], arr[i]) {
				return fmt.Errorf("%s[%d]: appears twice", at, i)
			}
		}
	}
	if items, ok := m["items"]; ok {
		for i, item := range arr {
			if err := s.check(items, item, fmt.Sprintf("%s[%d]", at, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

func containsJSON(list []any, v any) bool {
	for _, e := range list {
		if reflect.DeepEqual(e, v) {
			return true
		}
	}
	return false
}

func hasType(t, v any) bool {
	if list, ok := t.([]any); ok {
		for _, one := range list {
			if hasType(one, v) {
				return true
			}
		}
		return false
	}
	switch t {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "null":
		return v == nil
	case "number":
		_, ok := v.(float64)
		return ok
	case "integer":
		n, ok := v.(float64)
		return ok && n == math.Trunc(n) && !math.IsInf(n, 0)
	}
	return false
}
