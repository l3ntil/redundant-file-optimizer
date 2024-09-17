package util

import (
	"fmt"
	"regexp"
)

// AtLeastOneMatch returns whether the given value matches at least one of the given
// Regex patterns.
func AtLeastOneMatch(patterns []*regexp.Regexp, value string) bool {
	for _, pattern := range patterns {
		if pattern.MatchString(value) {
			return true
		}
	}

	return false
}

// BulkCompile compiles the given patterns in bulk and returned the result.
func BulkCompile(patternsRaw []string) ([]*regexp.Regexp, error) {
	result := make([]*regexp.Regexp, len(patternsRaw))

	for i, patternRaw := range patternsRaw {
		pattern, err := regexp.Compile(patternRaw)
		if err != nil {
			return nil, fmt.Errorf("failed to compile pattern %s: %w", patternRaw, err)
		}

		result[i] = pattern
	}

	return result, nil
}

// BulkTransform transforms the given set of values with the given function and returns
// the result.
// TODO: Replace this with an iterator after upgrading to Go 1.23.
func BulkTransform[I, O any](items []I, transform func(I) O) []O {
	result := make([]O, len(items))

	for i, item := range items {
		result[i] = transform(item)
	}

	return result
}

// BulkTransformError transforms the given set of values with the given function and returns
// the result or an error raised from the transform func.
// TODO: Replace this with an iterator after upgrading to Go 1.23.
func BulkTransformError[I, O any](items []I, transform func(I) (O, error)) ([]O, error) {
	result := make([]O, len(items))

	for i, item := range items {
		transformed, err := transform(item)
		if err != nil {
			return nil, fmt.Errorf("failed to transform item: %w", err)
		}

		result[i] = transformed
	}

	return result, nil
}
