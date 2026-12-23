// Copyright the Hyperledger Fabric contributors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// errorPrinter formats validation error messages, matching the default used by the jsonschema package.
var errorPrinter = message.NewPrinter(language.English)

// ValidateErrorsToString converts errors from JSON schema output into readable string. Each line describes a single
// failed validation rule and the location within the instance at which it failed.
func ValidateErrorsToString(err error) string {
	var valErr *jsonschema.ValidationError
	if !errors.As(err, &valErr) {
		return err.Error()
	}

	msgs := leafErrorMessages(valErr, nil)
	if len(msgs) == 0 {
		return valErr.Error()
	}

	slices.Sort(msgs)
	msgs = slices.Compact(msgs)

	var sb strings.Builder
	for i, v := range msgs {
		sb.WriteString(strconv.Itoa(i + 1))
		sb.WriteString(". ")
		sb.WriteString(v)
		sb.WriteByte('\n')
	}

	return strings.TrimSuffix(sb.String(), "\n")
}

// leafErrorMessages collects messages for the most specific errors within a validation error tree. Intermediate
// errors, such as those for $ref, allOf or properties keywords, only summarise their causes so are not reported.
// The flattened BasicOutput is not used since it replaces the message of a single-cause $ref error with a generic
// "validation failed" message.
func leafErrorMessages(valErr *jsonschema.ValidationError, msgs []string) []string {
	if len(valErr.Causes) == 0 {
		location := "(root)"
		if len(valErr.InstanceLocation) > 0 {
			location = strings.Join(valErr.InstanceLocation, "/")
		}

		return append(msgs, location+": "+valErr.ErrorKind.LocalizedString(errorPrinter))
	}

	for _, cause := range valErr.Causes {
		msgs = leafErrorMessages(cause, msgs)
	}

	return msgs
}

// StringInSlice returns whether string exists in string slice
func StringInSlice(a string, list []string) bool {
	for _, b := range list {
		if b == a {
			return true
		}
	}
	return false
}

// SliceAsCommaSentence returns string slice as comma separated sentence
func SliceAsCommaSentence(slice []string) string {
	return strings.Replace(strings.Join(slice, " and "), " and ", ", ", len(slice)-2)
}
