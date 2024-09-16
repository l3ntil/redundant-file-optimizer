package optimizer

import (
	"log/slog"
	"regexp"
)

// Option represents an option that can used to configure a
// Optimizer.
type Option func(*Optimizer)

// WithSharedDirectory can be used to configure the name of the shared directory.
func WithSharedDirectory(dirName string) Option {
	return func(optimizer *Optimizer) {
		optimizer.sharedDirectory = dirName
	}
}

// WithParallelLimit can be used to configure the maximum number of parallel goroutines
// to use in any single operation.
func WithParallelLimit(parallelLimit int) Option {
	return func(optimizer *Optimizer) {
		optimizer.parallelLimit = parallelLimit
	}
}

// WithIncludes configures Regex patterns for files that should be explicitly
// included in the optimization. If defined, all other files will be excluded.
// NOTE: This option conflicts with WithExcludes.
func WithIncludes(patterns ...*regexp.Regexp) Option {
	return func(optimizer *Optimizer) {
		optimizer.includePatterns = patterns
	}
}

// WithExcludes configures Regex patterns for files that should be explicitly
// excluded from the optimization.
// NOTE: This option conflicts with WithIncludes.
func WithExcludes(patterns ...*regexp.Regexp) Option {
	return func(optimizer *Optimizer) {
		optimizer.excludePatterns = patterns
	}
}

// WithCacheDisabled disables caching when generating the file hash table.
func WithCacheDisabled() Option {
	return func(optimizer *Optimizer) {
		optimizer.noCache = true
	}
}

// WithLogger configures the optimizer to output to the given logger.
func WithLogger(logger *slog.Logger) Option {
	return func(optimizer *Optimizer) {
		optimizer.logger = logger
	}
}
