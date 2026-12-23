// Copyright the Hyperledger Fabric contributors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package schema

// Keywords whose value is a single subschema.
var subschemaKeywords = []string{
	"additionalProperties", "items", "not", "if", "then", "else", "contains", "propertyNames",
	"unevaluatedItems", "unevaluatedProperties", "contentSchema",
}

// Keywords whose value is an array of subschemas.
var subschemaArrayKeywords = []string{"allOf", "anyOf", "oneOf", "prefixItems"}

// Keywords whose value is an object with subschema values.
var subschemaMapKeywords = []string{"properties", "patternProperties", "$defs", "definitions", "dependentSchemas"}

// normalizeSchema prepares a JSON schema document, in place, for compilation as JSON Schema draft 2020-12:
//
//   - References to component schemas are rewritten to reference the registered component resources.
//   - Keyword forms from earlier drafts that were accepted before draft 2020-12 was adopted are converted to their
//     draft 2020-12 equivalents, so that existing metadata continues to compile and validate values as before.
//
// Only schema locations are visited, so values of keywords such as enum, const and default are never modified.
func normalizeSchema(schema any) {
	obj, ok := schema.(map[string]any)
	if !ok {
		return // Boolean schema
	}

	if ref, ok := obj["$ref"].(string); ok {
		normalizeRef(obj, ref)
		return
	}

	normalizeExclusiveBound(obj, "exclusiveMinimum", "minimum")
	normalizeExclusiveBound(obj, "exclusiveMaximum", "maximum")
	normalizeArrayItems(obj)
	normalizeDependencies(obj)

	for _, keyword := range subschemaKeywords {
		if subschema, ok := obj[keyword]; ok {
			normalizeSchema(subschema)
		}
	}

	for _, keyword := range subschemaArrayKeywords {
		if subschemas, ok := obj[keyword].([]any); ok {
			for _, subschema := range subschemas {
				normalizeSchema(subschema)
			}
		}
	}

	for _, keyword := range subschemaMapKeywords {
		if subschemas, ok := obj[keyword].(map[string]any); ok {
			for _, subschema := range subschemas {
				normalizeSchema(subschema)
			}
		}
	}
}

// normalizeRef rewrites component references and removes keywords alongside $ref. Before draft 2019-09, keywords
// alongside $ref were ignored; from draft 2019-09 they also apply. Removing them retains the original behavior.
func normalizeRef(obj map[string]any, ref string) {
	for keyword := range obj {
		if keyword != "$ref" {
			delete(obj, keyword)
		}
	}

	if rewritten, ok := componentRef(ref); ok {
		obj["$ref"] = rewritten
	}
}

// normalizeExclusiveBound converts a draft-04 boolean exclusiveMinimum or exclusiveMaximum, which modifies the
// corresponding minimum or maximum, to the numeric form used since draft-06.
func normalizeExclusiveBound(obj map[string]any, exclusiveKeyword string, boundKeyword string) {
	exclusive, ok := obj[exclusiveKeyword].(bool)
	if !ok {
		return
	}

	delete(obj, exclusiveKeyword)

	if bound, ok := obj[boundKeyword]; ok && exclusive {
		obj[exclusiveKeyword] = bound
		delete(obj, boundKeyword)
	}
}

// normalizeArrayItems converts the array form of items, and the associated additionalItems, used before draft
// 2020-12 to the equivalent prefixItems and items. When items is not an array, additionalItems has no effect.
func normalizeArrayItems(obj map[string]any) {
	additionalItems, hasAdditionalItems := obj["additionalItems"]
	delete(obj, "additionalItems")

	items, ok := obj["items"].([]any)
	if !ok {
		return
	}

	if _, exists := obj["prefixItems"]; !exists {
		obj["prefixItems"] = items
	}

	if hasAdditionalItems {
		obj["items"] = additionalItems
	} else {
		delete(obj, "items")
	}
}

// normalizeDependencies converts the dependencies keyword used before draft 2019-09 to the equivalent
// dependentRequired (for array values) and dependentSchemas (for schema values).
func normalizeDependencies(obj map[string]any) {
	dependencies, ok := obj["dependencies"].(map[string]any)
	if !ok {
		return
	}

	delete(obj, "dependencies")

	for property, dependency := range dependencies {
		keyword := "dependentSchemas"
		if _, isArray := dependency.([]any); isArray {
			keyword = "dependentRequired"
		}

		target, ok := obj[keyword].(map[string]any)
		if !ok {
			target = make(map[string]any)
			obj[keyword] = target
		}

		if _, exists := target[property]; !exists {
			target[property] = dependency
		}
	}
}
