// Copyright the Hyperledger Fabric contributors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/go-openapi/spec"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/require"
)

func parseJSON(t *testing.T, value string) any {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader([]byte(value)))
	require.NoError(t, err)
	return doc
}

func TestNormalizeSchema(t *testing.T) {
	tests := map[string]struct {
		input    string
		expected string
	}{
		"component pointer reference": {
			input:    `{"$ref": "#/components/schemas/Owner"}`,
			expected: `{"$ref": "http://fabric/Owner"}`,
		},
		"component pointer reference into component": {
			input:    `{"$ref": "#/components/schemas/Owner/properties/name"}`,
			expected: `{"$ref": "http://fabric/Owner#/properties/name"}`,
		},
		"relative reference unchanged": {
			input:    `{"$ref": "Owner"}`,
			expected: `{"$ref": "Owner"}`,
		},
		"keywords alongside $ref removed": {
			input:    `{"$ref": "Owner", "type": "string", "description": "d"}`,
			expected: `{"$ref": "Owner"}`,
		},
		"exclusiveMinimum true": {
			input:    `{"minimum": 5, "exclusiveMinimum": true}`,
			expected: `{"exclusiveMinimum": 5}`,
		},
		"exclusiveMaximum false": {
			input:    `{"maximum": 5, "exclusiveMaximum": false}`,
			expected: `{"maximum": 5}`,
		},
		"exclusiveMinimum true without minimum": {
			input:    `{"exclusiveMinimum": true}`,
			expected: `{}`,
		},
		"numeric exclusiveMinimum unchanged": {
			input:    `{"minimum": 1, "exclusiveMinimum": 5}`,
			expected: `{"minimum": 1, "exclusiveMinimum": 5}`,
		},
		"array items": {
			input:    `{"items": [{"type": "string"}]}`,
			expected: `{"prefixItems": [{"type": "string"}]}`,
		},
		"array items with additionalItems": {
			input:    `{"items": [{"type": "string"}], "additionalItems": false}`,
			expected: `{"prefixItems": [{"type": "string"}], "items": false}`,
		},
		"schema items with additionalItems": {
			input:    `{"items": {"type": "string"}, "additionalItems": false}`,
			expected: `{"items": {"type": "string"}}`,
		},
		"dependencies": {
			input:    `{"dependencies": {"a": ["b"], "c": {"required": ["d"]}}}`,
			expected: `{"dependentRequired": {"a": ["b"]}, "dependentSchemas": {"c": {"required": ["d"]}}}`,
		},
		"nested subschemas": {
			input: `{
				"properties": {"p": {"items": [{"$ref": "#/components/schemas/A"}]}},
				"allOf": [{"minimum": 1, "exclusiveMinimum": true}],
				"additionalProperties": {"$ref": "B", "type": "string"}
			}`,
			expected: `{
				"properties": {"p": {"prefixItems": [{"$ref": "http://fabric/A"}]}},
				"allOf": [{"exclusiveMinimum": 1}],
				"additionalProperties": {"$ref": "B"}
			}`,
		},
		"property names matching keywords unchanged": {
			input:    `{"properties": {"items": {"type": "string"}, "$ref": {"type": "integer"}, "exclusiveMinimum": true}}`,
			expected: `{"properties": {"items": {"type": "string"}, "$ref": {"type": "integer"}, "exclusiveMinimum": true}}`,
		},
		"values of non-schema keywords unchanged": {
			input:    `{"enum": [{"$ref": "#/components/schemas/A", "items": [1]}], "default": {"exclusiveMinimum": true}}`,
			expected: `{"enum": [{"$ref": "#/components/schemas/A", "items": [1]}], "default": {"exclusiveMinimum": true}}`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			doc := parseJSON(t, tt.input)
			normalizeSchema(doc)

			actual, err := json.Marshal(doc)
			require.NoError(t, err)
			require.JSONEq(t, tt.expected, string(actual))
		})
	}
}

func TestCompileSchema_LegacyKeywords(t *testing.T) {
	anyType := reflect.TypeOf((*any)(nil)).Elem()

	tests := map[string]struct {
		schema  string
		valid   []string
		invalid []string
	}{
		"array items": {
			schema:  `{"type": "array", "items": [{"type": "string"}, {"type": "integer"}]}`,
			valid:   []string{`["a", 1]`, `["a", 1, true]`, `[]`},
			invalid: []string{`[1, "a"]`},
		},
		"array items with additionalItems": {
			schema:  `{"type": "array", "items": [{"type": "string"}], "additionalItems": {"type": "integer"}}`,
			valid:   []string{`["a", 1]`},
			invalid: []string{`["a", "b"]`},
		},
		"keywords alongside $ref ignored": {
			schema:  `{"$ref": "#/components/schemas/Address", "type": "string"}`,
			valid:   []string{`{"street": "Main St"}`},
			invalid: []string{`{}`},
		},
		"boolean exclusiveMinimum": {
			schema:  `{"type": "integer", "minimum": 5, "exclusiveMinimum": true}`,
			valid:   []string{`6`},
			invalid: []string{`5`},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var propSchema spec.Schema
			require.NoError(t, json.Unmarshal([]byte(tt.schema), &propSchema))

			v, err := CompileSchema("prop", &propSchema, addressComponents())
			require.NoError(t, err)

			for _, value := range tt.valid {
				require.NoError(t, v.Validate(anyType, "", parseJSON(t, value)), value)
			}
			for _, value := range tt.invalid {
				require.Error(t, v.Validate(anyType, "", parseJSON(t, value)), value)
			}
		})
	}
}
