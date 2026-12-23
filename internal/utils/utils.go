// Copyright the Hyperledger Fabric contributors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// errorPrinter formats validation error messages in English. The POSIX variant is used so that numbers are not
// formatted with digit grouping separators, which the jsonschema package default (plain English) would add.
var errorPrinter = message.NewPrinter(language.MustParse("en-US-u-va-posix"))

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

	causes := valErr.Causes
	switch valErr.ErrorKind.(type) {
	case *kind.AnyOf, *kind.OneOf:
		causes = closestAlternatives(causes)
	}

	for _, cause := range causes {
		msgs = leafErrorMessages(cause, msgs)
	}

	return msgs
}

// closestAlternatives selects, from the failed alternatives of an anyOf or oneOf, those that most closely matched the
// instance. Reporting errors from every alternative is misleading, since only one of them needs to be satisfied.
// Alternatives whose errors are deepest within the instance matched furthest before failing; of those, the ones with
// the fewest errors are closest to matching. All alternatives that are equally close are returned.
func closestAlternatives(causes []*jsonschema.ValidationError) []*jsonschema.ValidationError {
	var closest []*jsonschema.ValidationError
	bestDepth, bestCount := -1, 0

	for _, cause := range causes {
		depth, count := leafErrorStats(cause)
		if depth > bestDepth || (depth == bestDepth && count < bestCount) {
			closest = closest[:0]
			bestDepth, bestCount = depth, count
		}
		if depth == bestDepth && count == bestCount {
			closest = append(closest, cause)
		}
	}

	return closest
}

// leafErrorStats returns the maximum instance location depth and the number of leaf errors in a validation error tree.
func leafErrorStats(valErr *jsonschema.ValidationError) (depth int, count int) {
	if len(valErr.Causes) == 0 {
		return len(valErr.InstanceLocation), 1
	}

	for _, cause := range valErr.Causes {
		causeDepth, causeCount := leafErrorStats(cause)
		depth = max(depth, causeDepth)
		count += causeCount
	}

	return depth, count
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
