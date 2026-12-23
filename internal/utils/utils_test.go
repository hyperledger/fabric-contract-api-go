// Copyright the Hyperledger Fabric contributors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ================================
// TESTS
// ================================

func TestMain(m *testing.M) {
	rc := m.Run()

	if rc == 0 && testing.CoverMode() != "" {
		c := testing.Coverage()

		if c < 1 {
			fmt.Println("Tests passed but coverage failed at", c)
			rc = -1
		}
	}

	os.Exit(rc)
}

func TestValidateErrorsToString(t *testing.T) {
	// Non-validation error fallback
	genericErr := errors.New("generic error")
	assert.Equal(t, "generic error", ValidateErrorsToString(genericErr))

	// Single root error
	c := jsonschema.NewCompiler()
	_ = c.AddResource("schema1.json", map[string]any{
		"type": "string",
	})
	sch1, err := c.Compile("schema1.json")
	require.NoError(t, err)

	valErr1 := sch1.Validate(123)
	assert.Equal(t, "1. (root): got number, want string", ValidateErrorsToString(valErr1))

	// Multiple errors including a property location
	_ = c.AddResource("schema2.json", map[string]any{
		"type":     "object",
		"required": []any{"name"},
		"properties": map[string]any{
			"age": map[string]any{"type": "integer"},
		},
	})
	sch2, err := c.Compile("schema2.json")
	require.NoError(t, err)

	valErr2 := sch2.Validate(map[string]any{
		"age": "invalid",
	})
	assert.Equal(t, "1. (root): missing property 'name'\n2. age: got string, want integer", ValidateErrorsToString(valErr2))

	// Error within a single-cause $ref to another resource retains its specific message
	_ = c.AddResource("http://example/address.json", map[string]any{
		"type":     "object",
		"required": []any{"street"},
	})
	_ = c.AddResource("http://example/person.json", map[string]any{
		"properties": map[string]any{
			"home": map[string]any{"$ref": "address.json"},
		},
	})
	sch3, err := c.Compile("http://example/person.json")
	require.NoError(t, err)

	valErr3 := sch3.Validate(map[string]any{
		"home": map[string]any{},
	})
	assert.Equal(t, "1. home: missing property 'street'", ValidateErrorsToString(valErr3))
}

func TestValidateErrorsToStringAlternatives(t *testing.T) {
	c := jsonschema.NewCompiler()
	_ = c.AddResource("person.json", map[string]any{
		"type":     "object",
		"required": []any{"name"},
		"properties": map[string]any{
			"name": map[string]any{"type": "string"},
			"age":  map[string]any{"type": "integer"},
		},
	})
	_ = c.AddResource("reference.json", map[string]any{
		"type":                 "object",
		"required":             []any{"$ref"},
		"properties":           map[string]any{"$ref": map[string]any{"type": "string"}},
		"additionalProperties": false,
	})

	for _, keyword := range []string{"oneOf", "anyOf"} {
		t.Run(keyword, func(t *testing.T) {
			resource := keyword + ".json"
			_ = c.AddResource(resource, map[string]any{
				keyword: []any{
					map[string]any{"$ref": "reference.json"},
					map[string]any{"$ref": "person.json"},
				},
			})
			sch, err := c.Compile(resource)
			require.NoError(t, err)

			// Only errors from the alternative with the deepest errors are reported
			valErr := sch.Validate(map[string]any{"name": "Alice", "age": "old"})
			assert.Equal(t, "1. age: got string, want integer", ValidateErrorsToString(valErr))

			// At equal depth, only errors from the alternative with the fewest errors are reported
			valErr = sch.Validate(map[string]any{"age": 1})
			assert.Equal(t, "1. (root): missing property 'name'", ValidateErrorsToString(valErr))
		})
	}

	// Errors from all equally close alternatives are reported
	_ = c.AddResource("scalar.json", map[string]any{
		"oneOf": []any{
			map[string]any{"type": "string"},
			map[string]any{"type": "number"},
		},
	})
	sch, err := c.Compile("scalar.json")
	require.NoError(t, err)

	valErr := sch.Validate(true)
	assert.Equal(t, "1. (root): got boolean, want number\n2. (root): got boolean, want string", ValidateErrorsToString(valErr))
}

func TestValidateErrorsToStringNumbers(t *testing.T) {
	c := jsonschema.NewCompiler()
	_ = c.AddResource("schema.json", map[string]any{"maximum": 10})
	sch, err := c.Compile("schema.json")
	require.NoError(t, err)

	valErr := sch.Validate(12345)
	assert.Equal(t, "1. (root): maximum: got 12345, want 10", ValidateErrorsToString(valErr))
}

func TestStringInSlice(t *testing.T) {
	slice := []string{"word", "another word"}

	// Should return true when string present in slice
	assert.True(t, StringInSlice("word", slice), "should have returned true when string in slice")

	// Should return false when string not present in slice
	assert.False(t, StringInSlice("bad word", slice), "should have returned true when string in slice")
}

func TestSliceAsCommaSentence(t *testing.T) {
	slice := []string{"one", "two", "three"}

	assert.Equal(t, "one, two and three", SliceAsCommaSentence(slice), "should have put commas between slice elements and join last element with and")

	assert.Equal(t, "one", SliceAsCommaSentence([]string{"one"}), "should handle single item")
}
