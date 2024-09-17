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
