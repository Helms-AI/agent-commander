package plugins

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	pluginapi "agentcommander/plugin-api"
	"github.com/google/jsonschema-go/jsonschema"
)

func TestOperationV2SchemaValidation(t *testing.T) {
	cases := []struct {
		name, schema string
		valid        bool
	}{
		{"valid array", `{"type":"array","items":{"type":"object","properties":{"name":{"type":"string"}}}}`, true},
		{"valid local ref and distinct names", `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object","$defs":{"A":{"type":"string"},"a":{"type":"integer"}},"properties":{"Name":{"$ref":"#/$defs/A"},"name":{"$ref":"#/$defs/a"}}}`, true},
		{"literal data are not schemas", `{"type":"object","properties":{"a":{"const":{"Type":"arbitrary","type":"data"}},"b":{"enum":[{"Type":1,"type":2}]},"c":{"default":{"Type":1,"type":2}}}}`, true},
		{"boolean nested schema", `{"type":"array","items":{"type":"object","additionalProperties":false}}`, true},
		{"invalid nested type", `{"type":"array","items":{"type":"nonsense"}}`, false},
		{"negative minimum", `{"type":"array","items":{"type":"object"},"minItems":-1}`, false},
		{"fractional minimum", `{"type":"array","items":{"type":"object"},"minItems":0.5}`, false},
		{"invalid required", `{"type":"object","required":[1]}`, false},
		{"empty oneOf", `{"type":"object","oneOf":[]}`, false},
		{"alias alone", `{"type":"object","properties":{"x":{"Type":"string"}}}`, false},
		{"alias with key", `{"type":"object","properties":{"x":{"type":"string","Type":"integer"}}}`, false},
		{"external reference", `{"type":"object","$ref":"https://example.invalid/schema"}`, false},
		{"nested foreign dialect", `{"type":"object","properties":{"x":{"$schema":"https://example.invalid/schema"}}}`, false},
		{"foreign root dialect", `{"type":"object","$schema":"https://json-schema.org/draft-07/schema"}`, false},
		{"id changes reference base", `{"type":"object","$id":"https://example.invalid/"}`, false},
		{"unresolved local reference", `{"type":"object","$ref":"#/$defs/missing"}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateOperationV2Schema(json.RawMessage(tc.schema))
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%t error=%v", tc.valid, err)
			}
		})
	}
}

func TestOperationV2BoundedBeforeSchemaValidation(t *testing.T) {
	cases := []struct {
		name, raw string
		valid     bool
	}{
		{"normal", `{"a":[1,1e308,-1e-308]}`, true},
		{"depth", strings.Repeat(`{"x":`, operationV2MaxDepth) + `{}` + strings.Repeat(`}`, operationV2MaxDepth), false},
		{"large exponent", `{"x":1e309}`, false},
		{"long exponent", `{"x":1e999999999999999999999999}`, false},
		{"long number", `{"x":` + strings.Repeat("1", operationV2MaxNumberDigits+1) + `}`, false},
		{"many tokens", `{"x":[` + strings.Repeat(`0,`, operationV2MaxTokens) + `0]}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := boundOperationV2JSON([]byte(tc.raw))
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%t error=%v", tc.valid, err)
			}
		})
	}
}

func TestOperationV2ChecksEveryContributedSchema(t *testing.T) {
	raw, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"input_schema", "result_schema", "error_schema"} {
		t.Run(field, func(t *testing.T) {
			cloned := make(map[string]json.RawMessage, len(document))
			for key, value := range document {
				cloned[key] = value
			}
			if field == "result_schema" {
				cloned[field] = json.RawMessage(`{"type":"array","items":{"type":"nonsense"}}`)
			} else {
				cloned[field] = json.RawMessage(`{"type":"object","properties":{"x":{"type":"nonsense"}}}`)
			}
			value, err := json.Marshal(cloned)
			if err != nil {
				t.Fatal(err)
			}
			got, problems := Operations(pluginapi.ContributionSnapshot{Contributions: []pluginapi.Contribution{entry(OperationPointV2, "acme.example", false, string(value))}})
			if len(got) != 0 || len(problems["acme.example"]) == 0 {
				t.Fatalf("invalid %s accepted: %+v %+v", field, got, problems)
			}
		})
	}
}

func TestV2SchemaProfileDoesNotChangeV1(t *testing.T) {
	raw, err := os.ReadFile("../../plugin-api/examples/operation-entry/valid/delegate.json")
	if err != nil {
		t.Fatal(err)
	}
	value := strings.Replace(string(raw), `"type": "string"`, `"type": "nonsense"`, 1)
	got, problems := Operations(pluginapi.ContributionSnapshot{Contributions: []pluginapi.Contribution{
		entry(OperationPoint, "commander.agents", true, value),
	}})
	if len(got) != 1 || len(problems) != 0 {
		t.Fatalf("v2 validation changed legacy v1 behavior: %+v %+v", got, problems)
	}
}

func TestOperationV2MetaShapeNumericConstraints(t *testing.T) {
	integerKeywords := []string{"maxLength", "minLength", "maxItems", "minItems", "maxContains", "minContains", "maxProperties", "minProperties"}
	for _, key := range integerKeywords {
		for _, tc := range []struct {
			number string
			valid  bool
		}{{"0", true}, {"1", true}, {"1.0", true}, {"-1", false}, {"0.1", false}, {"1.00000000000000000001", false}, {"\"1\"", false}} {
			t.Run(key+"/"+tc.number, func(t *testing.T) {
				raw := json.RawMessage(`{"type":"object","` + key + `":` + tc.number + `}`)
				err := validateOperationV2Schema(raw)
				if (err == nil) != tc.valid {
					t.Fatalf("valid=%t err=%v", tc.valid, err)
				}
			})
		}
	}
	for _, key := range []string{"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum"} {
		for _, number := range []string{"0", "-1", "0.1", "9007199254740993", "-1e-100"} {
			t.Run(key+"/"+number, func(t *testing.T) {
				err := validateOperationV2Schema(json.RawMessage(`{"type":"object","` + key + `":` + number + `}`))
				if err != nil {
					t.Fatal(err)
				}
			})
		}
	}
	for _, tc := range []struct {
		number string
		valid  bool
	}{{"0.1", true}, {"1", true}, {"1e-100", true}, {"0", false}, {"-0.1", false}, {"\"0.1\"", false}} {
		t.Run("multipleOf/"+tc.number, func(t *testing.T) {
			err := validateOperationV2Schema(json.RawMessage(`{"type":"object","multipleOf":` + tc.number + `}`))
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%t err=%v", tc.valid, err)
			}
		})
	}
	for _, raw := range []string{`{"type":"object","required":[1,2]}`, `{"type":"object","required":["x","x"]}`, `{"type":"object","dependentRequired":{"x":[1]}}`, `{"type":["object","object"]}`, `{"type":"object","description":123}`} {
		if err := validateOperationV2Schema(json.RawMessage(raw)); err == nil {
			t.Errorf("accepted invalid shape %s", raw)
		}
	}
}

func TestOperationV2MetaShapeKeepsOpaqueValuesAndSchemaBytes(t *testing.T) {
	raw := json.RawMessage(`{"type":"object","const":9007199254740993,"enum":[9007199254740993,9007199254740992],"default":{"n":9007199254740993},"examples":[9007199254740993],"properties":{"const":{"type":"integer","minimum":9007199254740993}}}`)
	var original map[string]any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&original); err != nil {
		t.Fatal(err)
	}
	shape, err := operationV2MetaShape(original)
	if err != nil {
		t.Fatal(err)
	}
	projected := shape.(map[string]any)
	for _, key := range []string{"const", "enum", "default", "examples"} {
		before, _ := json.Marshal(original[key])
		after, _ := json.Marshal(projected[key])
		if string(before) != string(after) {
			t.Fatalf("opaque %s changed: %s -> %s", key, before, after)
		}
	}
	if err := validateOperationV2Schema(raw); err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]json.RawMessage
	if err := json.Unmarshal(fixture, &d); err != nil {
		t.Fatal(err)
	}
	d["result_schema"] = raw
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	got, problems := Operations(pluginapi.ContributionSnapshot{Contributions: []pluginapi.Contribution{entry(OperationPointV2, "acme.example", false, string(data))}})
	if len(got) != 1 || len(problems) != 0 || string(got[0].Entry.ResultSchema) != string(raw) {
		t.Fatalf("raw schema changed or refused: %+v %+v", got, problems)
	}
}

func TestOperationV2PinnedMetaAssets(t *testing.T) {
	if len(operationMetaHashes) != 8 {
		t.Fatalf("unexpected asset count %d", len(operationMetaHashes))
	}
	for name := range operationMetaHashes {
		raw, err := operationMetaFiles.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := verifyOperationMetaAsset(name, raw); err != nil {
			t.Fatal(err)
		}
		altered := append([]byte(nil), raw...)
		altered[0] ^= 1
		if err := verifyOperationMetaAsset(name, altered); err == nil {
			t.Fatalf("changed asset %s accepted", name)
		}
	}
	if err := verifyOperationMetaAsset("unknown", []byte("{}")); err == nil {
		t.Fatal("unknown asset accepted")
	}
}

func TestOperationV2ConsumerNumericFidelityLimitation(t *testing.T) {
	// The reader preserves this exact schema, but the current library's
	// resolved form rounds its const. V2 has no executable bindings; a
	// future consumer must address this before claiming numeric fidelity.
	raw := []byte(`{"type":"integer","const":9007199254740993}`)
	var schema jsonschema.Schema
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Validate(int64(9007199254740993)) == nil || resolved.Validate(int64(9007199254740992)) != nil {
		t.Fatal("numeric consumer limitation changed; re-evaluate v2 fidelity and this regression")
	}
}

func TestOperationV2ResolverNumericCompatibilityLimit(t *testing.T) {
	for _, schema := range []string{
		`{"type":"array","items":{"type":"object"},"minItems":1e0}`,
		`{"type":"array","items":{"type":"object"},"minItems":2147483648}`,
		`{"type":"object","maximum":2e308}`,
	} {
		if err := validateOperationV2Schema(json.RawMessage(schema)); err == nil {
			t.Fatalf("resolver compatibility changed; re-evaluate v2 profile: %s", schema)
		}
	}
}
