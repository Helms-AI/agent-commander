package plugins

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
)

//go:embed schema2020/schema.json schema2020/meta/*.json
var operationMetaFiles embed.FS

// These are the exact assets whose inspected numeric constraints are modeled
// by operationV2MetaShape. Changing an asset requires re-auditing that model.
var operationMetaHashes = map[string]string{
	"schema2020/schema.json":                 "41da76f5afb7ce062d248f762463a92f7ca47e4e0f905b224ba6afeef91ded0f",
	"schema2020/meta/applicator.json":        "bf273b26f9f735b93ece78f2b61b36676e1d122ce78ab37ad5a2e45dfa1ca2b1",
	"schema2020/meta/content.json":           "a10456605b2b5bb12a1b4dcfc0300f02f54d3e8bb3646bed7724583866627682",
	"schema2020/meta/core.json":              "21f79d143fab1f180245c331e5657057045b36794d41fe151e6e4fed65035299",
	"schema2020/meta/format-annotation.json": "5c79404f831dd905c0f40fefac7c6f3e51bf3729b4a876a5c2020178d97f3bcc",
	"schema2020/meta/meta-data.json":         "c664d438a84d58889c8edecd248ce2f945a4bc0e3b087323b11303dc136abfbe",
	"schema2020/meta/unevaluated.json":       "fc99f32188da41689a9382af174dd42e8b255e4374965c157b8286556b4ab2bc",
	"schema2020/meta/validation.json":        "e921c5b79264d3689af01c1af1ffdf692e09f1c45df90a0f08eb7288c9acdeab",
}

func verifyOperationMetaAsset(name string, raw []byte) error {
	want, ok := operationMetaHashes[name]
	if !ok || fmt.Sprintf("%x", sha256.Sum256(raw)) != want {
		return fmt.Errorf("unrecognized or changed metaschema asset %q", name)
	}
	return nil
}

const operationDialectV2 = "https://json-schema.org/draft/2020-12/schema"
const operationV2MaxDepth = 32
const operationV2MaxTokens = 2048
const operationV2MaxNumberDigits = 128
const operationV2MaxExponent = 308

var operationMeta = sync.OnceValues(func() (*jsonschema.Resolved, error) {
	read := func(name string) (*jsonschema.Schema, error) {
		raw, err := operationMetaFiles.ReadFile(name)
		if err != nil {
			return nil, err
		}
		if err := verifyOperationMetaAsset(name, raw); err != nil {
			return nil, err
		}
		var s jsonschema.Schema
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		return &s, nil
	}
	root, err := read("schema2020/schema.json")
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, name := range []string{"core", "applicator", "unevaluated", "validation", "meta-data", "format-annotation", "content"} {
		files["https://json-schema.org/draft/2020-12/meta/"+name] = "schema2020/meta/" + name + ".json"
	}
	return root.Resolve(&jsonschema.ResolveOptions{Loader: func(uri *url.URL) (*jsonschema.Schema, error) {
		name, ok := files[uri.String()]
		if !ok {
			return nil, fmt.Errorf("unsupported metaschema reference %q", uri)
		}
		return read(name)
	}})
})

// boundOperationV2JSON limits traversal and exact-number work before any
// schema validation. It does not limit the bytes read before the snapshot.
func boundOperationV2JSON(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	depth, tokens := 0, 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		tokens++
		if tokens > operationV2MaxTokens {
			return fmt.Errorf("too many JSON tokens")
		}
		switch v := tok.(type) {
		case json.Delim:
			switch v {
			case '{', '[':
				depth++
				if depth > operationV2MaxDepth {
					return fmt.Errorf("JSON nesting exceeds %d", operationV2MaxDepth)
				}
			case '}', ']':
				depth--
			}
		case json.Number:
			s := string(v)
			if len(s) > operationV2MaxNumberDigits {
				return fmt.Errorf("number token too long")
			}
			if i := strings.IndexAny(s, "eE"); i >= 0 {
				exp, err := strconv.Atoi(s[i+1:])
				if err != nil || exp > operationV2MaxExponent || exp < -operationV2MaxExponent {
					return fmt.Errorf("number exponent exceeds limit")
				}
			}
		}
	}
	return nil
}

var operationV2ScalarKeywords = map[string]bool{
	"$comment": true, "title": true, "description": true, "default": true, "examples": true, "deprecated": true, "readOnly": true, "writeOnly": true,
	"type": true, "enum": true, "const": true, "multipleOf": true, "maximum": true, "exclusiveMaximum": true, "minimum": true, "exclusiveMinimum": true,
	"maxLength": true, "minLength": true, "pattern": true, "maxItems": true, "minItems": true, "uniqueItems": true, "maxContains": true, "minContains": true,
	"maxProperties": true, "minProperties": true, "required": true, "dependentRequired": true, "format": true,
}
var operationV2SchemaKeywords = map[string]bool{
	"items": true, "contains": true, "additionalProperties": true, "propertyNames": true, "unevaluatedItems": true, "unevaluatedProperties": true,
	"not": true, "if": true, "then": true, "else": true,
}
var operationV2SchemaMapKeywords = map[string]bool{"properties": true, "patternProperties": true, "$defs": true, "dependentSchemas": true}
var operationV2SchemaArrayKeywords = map[string]bool{"allOf": true, "anyOf": true, "oneOf": true, "prefixItems": true}

// operationV2Profile walks only schema positions. Property/definition names
// and literal data are not treated as keywords. Unknown keywords are refused
// so case-insensitive Go binding cannot silently reinterpret an alias.
func operationV2Profile(value any, root bool) error {
	if _, ok := value.(bool); ok && !root {
		return nil
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return fmt.Errorf("schema must be an object or nested boolean")
	}
	for key, v := range obj {
		switch {
		case key == "$schema":
			if !root || v != operationDialectV2 {
				return fmt.Errorf("unsupported schema dialect")
			}
		case key == "$ref":
			ref, ok := v.(string)
			if !ok || !strings.HasPrefix(ref, "#") {
				return fmt.Errorf("only local schema references are supported")
			}
		case operationV2ScalarKeywords[key]:
		case operationV2SchemaKeywords[key]:
			if err := operationV2Profile(v, false); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
		case operationV2SchemaMapKeywords[key]:
			entries, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("%s must be an object", key)
			}
			for name, child := range entries {
				if err := operationV2Profile(child, false); err != nil {
					return fmt.Errorf("%s[%q]: %w", key, name, err)
				}
			}
		case operationV2SchemaArrayKeywords[key]:
			entries, ok := v.([]any)
			if !ok {
				return fmt.Errorf("%s must be an array", key)
			}
			for i, child := range entries {
				if err := operationV2Profile(child, false); err != nil {
					return fmt.Errorf("%s[%d]: %w", key, i, err)
				}
			}
		default:
			return fmt.Errorf("unsupported schema keyword %q", key)
		}
	}
	return nil
}

// operationV2MetaShape gives the library a separate representation for the
// fixed metaschema check. jsonschema-go classifies json.Number as string.
// Its pinned metaschemas inspect numeric values only for sign and integer
// type. The representatives below preserve those exact predicates, not the
// numeric value. Literal const, enum, default and examples are never changed:
// these metaschemas do not inspect their content. uniqueItems occurs only in
// arrays whose items must be strings; numeric items fail independently.
// The returned shape is never stored, exposed, or executed.
func operationV2MetaShape(value any) (any, error) {
	obj, ok := value.(map[string]any)
	if !ok {
		return value, nil // a nested boolean schema
	}
	shape := make(map[string]any, len(obj))
	for key, v := range obj {
		if key == "const" || key == "enum" || key == "default" || key == "examples" {
			shape[key] = v
			continue
		}
		switch {
		case operationV2SchemaKeywords[key]:
			child, err := operationV2MetaShape(v)
			if err != nil {
				return nil, err
			}
			shape[key] = child
		case operationV2SchemaMapKeywords[key]:
			children := v.(map[string]any) // operationV2Profile checked the shape
			out := make(map[string]any, len(children))
			for name, child := range children {
				var err error
				out[name], err = operationV2MetaShape(child)
				if err != nil {
					return nil, err
				}
			}
			shape[key] = out
		case operationV2SchemaArrayKeywords[key]:
			children := v.([]any) // operationV2Profile checked the shape
			out := make([]any, len(children))
			for i, child := range children {
				var err error
				out[i], err = operationV2MetaShape(child)
				if err != nil {
					return nil, err
				}
			}
			shape[key] = out
		default:
			var err error
			shape[key], err = operationV2MetaValue(v)
			if err != nil {
				return nil, err
			}
		}
	}
	return shape, nil
}

func operationV2MetaValue(value any) (any, error) {
	switch v := value.(type) {
	case json.Number:
		n, ok := new(big.Rat).SetString(string(v))
		if !ok {
			return nil, fmt.Errorf("invalid exact number")
		}
		if n.IsInt() {
			return n.Sign(), nil
		}
		if n.Sign() < 0 {
			return -0.5, nil
		}
		return 0.5, nil
	case []any:
		out := make([]any, len(v))
		for i, child := range v {
			var err error
			out[i], err = operationV2MetaValue(child)
			if err != nil {
				return nil, err
			}
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, child := range v {
			var err error
			out[key], err = operationV2MetaValue(child)
			if err != nil {
				return nil, err
			}
		}
		return out, nil
	default:
		return v, nil
	}
}

func validateOperationV2Schema(raw json.RawMessage) error {
	if err := boundOperationV2JSON(raw); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return err
	}
	if err := operationV2Profile(value, true); err != nil {
		return err
	}
	meta, err := operationMeta()
	if err != nil {
		return fmt.Errorf("load pinned metaschema: %w", err)
	}
	shape, err := operationV2MetaShape(value)
	if err != nil {
		return err
	}
	if err := meta.Validate(shape); err != nil {
		return fmt.Errorf("schema does not match draft 2020-12 metaschema: %w", err)
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	if _, err := s.Resolve(nil); err != nil {
		return fmt.Errorf("resolve local schema: %w", err)
	}
	return nil
}
