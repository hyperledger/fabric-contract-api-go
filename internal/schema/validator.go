// Copyright the Hyperledger Fabric contributors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/go-openapi/spec"
	"github.com/hyperledger/fabric-contract-api-go/v2/internal/utils"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// baseURL is the base against which property and component schema resources are registered. Each component schema is
// registered as baseURL + <escaped component name>, so the relative references generated for nested components (e.g.
// {"$ref": "Owner"}) resolve to them.
const baseURL = "http://fabric/"

// componentRefPrefix is the reference prefix used to point at a component schema from within metadata.
const componentRefPrefix = "#/components/schemas/"

// Validator validates values for a single named property against its compiled schema.
type Validator struct {
	name   string
	schema *jsonschema.Schema
}

// Validate checks the value against the compiled property schema. The typ is the Go type of the value, stringValue is
// its serialized string form, and obj is the value itself. Values of struct type are validated using their string
// (JSON) form, and time.Time values are validated using their string form; other values are validated using obj.
func (v *Validator) Validate(typ reflect.Type, stringValue string, obj any) error {
	if v == nil || v.schema == nil || typ == nil {
		return nil
	}

	var value any
	if typ == reflect.TypeOf(time.Time{}) {
		value = stringValue
	} else if typ.Kind() == reflect.Struct || (typ.Kind() == reflect.Pointer && typ.Elem().Kind() == reflect.Struct) {
		value = json.RawMessage(stringValue)
	} else {
		value = obj
	}

	raw, err := json.Marshal(map[string]any{v.name: value})
	if err != nil {
		return err
	}

	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return err
	}

	if err := v.schema.Validate(instance); err != nil {
		return fmt.Errorf("value did not match schema:\n%s", utils.ValidateErrorsToString(err))
	}

	return nil
}

// Compiler compiles property schemas that may reference a shared set of component schemas. The component schemas are
// parsed once when the Compiler is created, and each is compiled at most once regardless of how many property schemas
// reference it.
type Compiler struct {
	compiler      *jsonschema.Compiler
	propertyCount int
}

// NewCompiler creates a Compiler for property schemas that may reference the supplied components. The components
// value must marshal to JSON of the form {"schemas": {"<name>": <schema>, ...}}, and may be nil.
func NewCompiler(components any) (*Compiler, error) {
	compiler := newJSONSchemaCompiler()

	componentSchemas, err := parseComponentSchemas(components)
	if err != nil {
		return nil, err
	}

	for name, doc := range componentSchemas {
		if err := compiler.AddResource(componentURL(name), doc); err != nil {
			return nil, err
		}
	}

	return &Compiler{compiler: compiler}, nil
}

// Compile compiles the schema for the named property into a Validator.
func (c *Compiler) Compile(propName string, propSchema *spec.Schema) (*Validator, error) {
	doc, err := toJSONSchemaDocument(map[string]any{
		"properties": map[string]any{propName: propSchema},
	})
	if err != nil {
		return nil, err
	}

	normalizeSchema(doc)

	// Use a query to make the resource URL unique without changing the base path, so that relative references
	// resolve to component schemas. Component URLs never contain a query since "?" is escaped in component names.
	c.propertyCount++
	resourceURL := fmt.Sprintf("%s?property=%d", baseURL, c.propertyCount)

	if err := c.compiler.AddResource(resourceURL, doc); err != nil {
		return nil, err
	}

	compiled, err := c.compiler.Compile(resourceURL)
	if err != nil {
		return nil, formatCompileError(err)
	}

	return &Validator{name: propName, schema: compiled}, nil
}

// CompileSchema compiles a single property schema, which may reference the supplied components, into a Validator.
// When compiling several property schemas that share components, use a Compiler instead.
func CompileSchema(propName string, propSchema *spec.Schema, components any) (*Validator, error) {
	compiler, err := NewCompiler(components)
	if err != nil {
		return nil, err
	}

	return compiler.Compile(propName, propSchema)
}

// CompileRawSchema compiles a raw JSON schema into a *jsonschema.Schema.
func CompileRawSchema(resName string, raw []byte) (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}

	c := newJSONSchemaCompiler()
	if err := c.AddResource(resName, doc); err != nil {
		return nil, err
	}

	compiled, err := c.Compile(resName)
	if err != nil {
		return nil, formatCompileError(err)
	}

	return compiled, nil
}

// ValidateMetadata validates a metadata object against the provided JSON schema.
func ValidateMetadata(metadata any, compiledSchema *jsonschema.Schema) error {
	instanceDoc, err := toJSONSchemaDocument(metadata)
	if err != nil {
		return err
	}

	if err := compiledSchema.Validate(instanceDoc); err != nil {
		return fmt.Errorf("cannot use metadata. Metadata did not match schema:\n%s", utils.ValidateErrorsToString(err))
	}

	return nil
}

// newJSONSchemaCompiler creates a compiler configured consistently for all schema compilation. Schemas that do not
// declare a $schema are treated as draft 2020-12, rather than relying on the library default, which may change.
func newJSONSchemaCompiler() *jsonschema.Compiler {
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	return c
}

// toJSONSchemaDocument converts a Go value to the generic JSON representation used by the jsonschema package.
func toJSONSchemaDocument(value any) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	return jsonschema.UnmarshalJSON(bytes.NewReader(raw))
}

// parseComponentSchemas returns the component schemas keyed by name, normalized for compilation.
func parseComponentSchemas(components any) (map[string]any, error) {
	if components == nil {
		return nil, nil
	}

	doc, err := toJSONSchemaDocument(components)
	if err != nil {
		return nil, err
	}

	componentsObj, _ := doc.(map[string]any)
	schemas, _ := componentsObj["schemas"].(map[string]any)

	for _, componentSchema := range schemas {
		if obj, ok := componentSchema.(map[string]any); ok {
			// The component is registered under a URL derived from its name, so its $id is not needed to resolve
			// references to it. Removing $id ensures references within the component resolve relative to that URL,
			// even if the $id differs from the component name.
			delete(obj, "$id")
		}

		normalizeSchema(componentSchema)
	}

	return schemas, nil
}

// componentURL returns the URL at which the named component schema is registered.
func componentURL(name string) string {
	return baseURL + url.PathEscape(name)
}

// componentRef converts a "#/components/schemas/<name>[/<pointer>]" reference to the equivalent reference to the
// registered component resource. It returns false if the reference does not point at a component schema.
func componentRef(ref string) (string, bool) {
	rest, ok := strings.CutPrefix(ref, componentRefPrefix)
	if !ok || rest == "" {
		return "", false
	}

	segment, pointer, hasPointer := strings.Cut(rest, "/")

	// The reference is a URI fragment containing a JSON pointer, so the name is percent-encoded and pointer-escaped.
	segment, err := url.PathUnescape(segment)
	if err != nil {
		return "", false
	}

	name := strings.ReplaceAll(strings.ReplaceAll(segment, "~1", "/"), "~0", "~")

	result := componentURL(name)
	if hasPointer {
		result += "#/" + pointer
	}

	return result, true
}

// formatCompileError adds detail to errors caused by a schema not being valid against its metaschema, and reports
// references to component schemas that do not exist.
func formatCompileError(err error) error {
	var schemaErr *jsonschema.SchemaValidationError
	if errors.As(err, &schemaErr) {
		return fmt.Errorf("schema is not a valid JSON schema:\n%s", utils.ValidateErrorsToString(schemaErr.Err))
	}

	var loadErr *jsonschema.LoadURLError
	if errors.As(err, &loadErr) {
		if name, ok := componentName(loadErr.URL); ok {
			return fmt.Errorf("component schema %q not found", name)
		}
	}

	return err
}

// componentName returns the name of the component schema at the supplied URL. It returns false if the URL is not a
// component schema URL.
func componentName(resourceURL string) (string, bool) {
	escapedName, ok := strings.CutPrefix(resourceURL, baseURL)
	if !ok {
		return "", false
	}

	escapedName, _, _ = strings.Cut(escapedName, "#")

	name, err := url.PathUnescape(escapedName)
	if err != nil || name == "" {
		return "", false
	}

	return name, true
}
