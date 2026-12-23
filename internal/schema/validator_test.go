// Copyright the Hyperledger Fabric contributors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"reflect"
	"testing"
	"time"

	"github.com/go-openapi/spec"
	"github.com/stretchr/testify/require"
)

func TestCompileSchema_Basic(t *testing.T) {
	v, err := CompileSchema("prop", spec.Int64Property(), nil)
	require.NoError(t, err)

	tests := map[string]struct {
		typ         reflect.Type
		stringValue string
		obj         any
		errContains string
	}{
		"valid int": {
			typ:         reflect.TypeOf(int64(42)),
			stringValue: "42",
			obj:         int64(42),
		},
		"invalid int": {
			typ:         reflect.TypeOf("not-a-number"),
			stringValue: "not-a-number",
			obj:         "not-a-number",
			errContains: "value did not match schema",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := v.Validate(tt.typ, tt.stringValue, tt.obj)
			if tt.errContains != "" {
				require.ErrorContains(t, err, tt.errContains)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestCompileSchema_Time(t *testing.T) {
	v, err := CompileSchema("prop", spec.DateTimeProperty(), nil)
	require.NoError(t, err)

	now := time.Now().UTC()

	tests := map[string]struct {
		stringValue string
		wantErr     bool
	}{
		"valid date-time": {
			stringValue: now.Format(time.RFC3339),
			wantErr:     false,
		},
		"invalid date-time": {
			stringValue: "invalid-date",
			wantErr:     true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := v.Validate(reflect.TypeOf(time.Time{}), tt.stringValue, now)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestCompileSchema_NilValidator(t *testing.T) {
	t.Run("nil validator returns no error", func(t *testing.T) {
		var v *Validator
		err := v.Validate(reflect.TypeOf(""), "", "")
		require.NoError(t, err)
	})
}

func addressComponents() map[string]any {
	return map[string]any{
		"schemas": map[string]any{
			"Address": map[string]any{
				"$id":  "Address",
				"type": "object",
				"properties": map[string]any{
					"street": map[string]any{"type": "string"},
				},
				"required":             []string{"street"},
				"additionalProperties": false,
			},
			"Person": map[string]any{
				"$id":  "Person",
				"type": "object",
				"properties": map[string]any{
					"home": map[string]any{"$ref": "#/components/schemas/Address"},
					"work": map[string]any{"$ref": "Address"},
				},
				"additionalProperties": false,
			},
		},
	}
}

func TestCompileSchema_WithComponents(t *testing.T) {
	structType := reflect.TypeOf(struct{}{})

	tests := map[string]struct {
		ref         string
		stringValue string
		errContains string
	}{
		"pointer reference valid": {
			ref:         "#/components/schemas/Address",
			stringValue: `{"street":"Main St"}`,
		},
		"pointer reference invalid": {
			ref:         "#/components/schemas/Address",
			stringValue: `{"number":123}`,
			errContains: "address: missing property 'street'",
		},
		"relative reference valid": {
			ref:         "Address",
			stringValue: `{"street":"Main St"}`,
		},
		"relative reference invalid": {
			ref:         "Address",
			stringValue: `{"number":123}`,
			errContains: "address: missing property 'street'",
		},
		"pointer into component valid": {
			ref:         "#/components/schemas/Address/properties/street",
			stringValue: `"Main St"`,
		},
		"nested pointer reference valid": {
			ref:         "#/components/schemas/Person",
			stringValue: `{"home":{"street":"Main St"},"work":{"street":"High St"}}`,
		},
		"nested pointer reference invalid": {
			ref:         "#/components/schemas/Person",
			stringValue: `{"home":{"street":1}}`,
			errContains: "address/home/street: got number, want string",
		},
		"nested relative reference invalid": {
			ref:         "#/components/schemas/Person",
			stringValue: `{"work":{"street":1}}`,
			errContains: "address/work/street: got number, want string",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			v, err := CompileSchema("address", spec.RefProperty(tt.ref), addressComponents())
			require.NoError(t, err)

			err = v.Validate(structType, tt.stringValue, nil)
			if tt.errContains != "" {
				require.ErrorContains(t, err, tt.errContains)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestCompileSchema_ComponentNameEscaping(t *testing.T) {
	components := map[string]any{
		"schemas": map[string]any{
			"a/b c~d?": map[string]any{"type": "string"},
		},
	}

	v, err := CompileSchema("prop", spec.RefProperty("#/components/schemas/a~1b%20c~0d%3F"), components)
	require.NoError(t, err)

	require.NoError(t, v.Validate(reflect.TypeOf(""), "x", "x"))
	require.ErrorContains(t, v.Validate(reflect.TypeOf(1), "1", 1), "prop: got number, want string")
}

func TestCompileSchema_MissingComponent(t *testing.T) {
	tests := map[string]struct {
		ref      string
		expected string
	}{
		"pointer reference": {
			ref:      "#/components/schemas/Missing",
			expected: `component schema "Missing" not found`,
		},
		"pointer reference with path": {
			ref:      "#/components/schemas/Missing/properties/street",
			expected: `component schema "Missing" not found`,
		},
		"relative reference": {
			ref:      "Missing",
			expected: `component schema "Missing" not found`,
		},
		"escaped name": {
			ref:      "#/components/schemas/a~1b%20c~0d%3F",
			expected: `component schema "a/b c~d?" not found`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := CompileSchema("prop", spec.RefProperty(tt.ref), addressComponents())
			require.EqualError(t, err, tt.expected)
		})
	}
}

func TestCompileSchema_MissingNestedComponent(t *testing.T) {
	components := map[string]any{
		"schemas": map[string]any{
			"Person": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"home": map[string]any{"$ref": "#/components/schemas/Missing"},
				},
			},
		},
	}

	_, err := CompileSchema("prop", spec.RefProperty("#/components/schemas/Person"), components)
	require.EqualError(t, err, `component schema "Missing" not found`)
}

func TestCompileSchema_InvalidSchemaDetail(t *testing.T) {
	var invalid spec.Schema
	require.NoError(t, invalid.UnmarshalJSON([]byte(`{"type":"string","minLength":-1}`)))

	_, err := CompileSchema("prop", &invalid, nil)
	require.ErrorContains(t, err, "schema is not a valid JSON schema")
	require.ErrorContains(t, err, "properties/prop/minLength")
}

func TestCompiler_SharedComponents(t *testing.T) {
	compiler, err := NewCompiler(addressComponents())
	require.NoError(t, err)

	first, err := compiler.Compile("first", spec.RefProperty("#/components/schemas/Address"))
	require.NoError(t, err)
	second, err := compiler.Compile("second", spec.RefProperty("#/components/schemas/Person"))
	require.NoError(t, err)

	structType := reflect.TypeOf(struct{}{})
	require.NoError(t, first.Validate(structType, `{"street":"Main St"}`, nil))
	require.ErrorContains(t, first.Validate(structType, `{}`, nil), "first: missing property 'street'")
	require.NoError(t, second.Validate(structType, `{"home":{"street":"Main St"}}`, nil))
	require.ErrorContains(t, second.Validate(structType, `{"home":{}}`, nil), "second/home: missing property 'street'")
}

type samplePerson struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

func TestCompileSchema_Struct(t *testing.T) {
	personSchema := new(spec.Schema)
	personSchema.Typed("object", "")
	personSchema.AddRequired("name")
	nameProp := spec.StringProperty()
	ageProp := spec.Int64Property()
	personSchema.SetProperty("name", *nameProp)
	personSchema.SetProperty("age", *ageProp)

	v, err := CompileSchema("person", personSchema, nil)
	require.NoError(t, err)

	p := samplePerson{Name: "Alice", Age: 30}

	tests := map[string]struct {
		typ         reflect.Type
		stringValue string
		obj         any
		errContains string
	}{
		"valid struct value": {
			typ:         reflect.TypeOf(p),
			stringValue: `{"name":"Alice","age":30}`,
			obj:         p,
		},
		"valid struct pointer": {
			typ:         reflect.TypeOf(&p),
			stringValue: `{"name":"Alice","age":30}`,
			obj:         &p,
		},
		"invalid struct missing required property": {
			typ:         reflect.TypeOf(p),
			stringValue: `{"age":30}`,
			obj:         p,
			errContains: "missing property 'name'",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := v.Validate(tt.typ, tt.stringValue, tt.obj)
			if tt.errContains != "" {
				require.ErrorContains(t, err, tt.errContains)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestCompileSchema_NilType(t *testing.T) {
	v, err := CompileSchema("prop", spec.StringProperty(), nil)
	require.NoError(t, err)

	t.Run("nil type returns no error", func(t *testing.T) {
		err := v.Validate(nil, "", nil)
		require.NoError(t, err)
	})
}

func TestCompileRawSchema(t *testing.T) {
	t.Run("valid schema", func(t *testing.T) {
		s, err := CompileRawSchema("test.json", []byte(`{"type": "string"}`))
		require.NoError(t, err)
		require.NotNil(t, s)
	})

	t.Run("invalid json", func(t *testing.T) {
		_, err := CompileRawSchema("test.json", []byte(`invalid json`))
		require.Error(t, err)
	})
}

func TestValidateMetadata(t *testing.T) {
	schemaJSON := []byte(`{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type": "object",
		"required": ["info"],
		"properties": {
			"info": { "type": "string" }
		}
	}`)

	compiledSchema, err := CompileRawSchema("schema.json", schemaJSON)
	require.NoError(t, err)

	tests := map[string]struct {
		metadata    any
		errContains string
	}{
		"valid metadata": {
			metadata: map[string]any{"info": "test"},
		},
		"invalid metadata": {
			metadata:    map[string]any{"info": 123},
			errContains: "cannot use metadata. Metadata did not match schema",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := ValidateMetadata(tt.metadata, compiledSchema)
			if tt.errContains != "" {
				require.ErrorContains(t, err, tt.errContains)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
