package optimizer

import (
	"context"
	"log/slog"
	"regexp"
)

// Option configures an Optimizer.
type Option func(*Optimizer)

// WithParallelLimit can be used to configure the maximum number of parallel goroutines
// to use in any single operation.
func WithParallelLimit(parallelLimit int) Option {
	return func(optimizer *Optimizer) {
		optimizer.parallelLimit = parallelLimit
	}
}

// WithIncludes configures the regex patterns for files to include in the optimization.
func WithIncludes(patterns ...*regexp.Regexp) Option {
	return func(optimizer *Optimizer) {
		optimizer.includePatterns = patterns
	}
}

// WithExcludes excludes matching files even if they match an include pattern.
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

// WithContext configures the context used by the optimizer.
func WithContext(ctx context.Context) Option {
	return func(optimizer *Optimizer) {
		optimizer.ctx = ctx
	}
}

// WithProgress configures a callback that receives the number of completed and planned changes.
func WithProgress(progress func(int, int)) Option {
	return func(optimizer *Optimizer) {
		optimizer.progress = progress
	}
}

// WithDryRun configures the optimizer to report proposed changes without writing files.
func WithDryRun() Option {
	return func(optimizer *Optimizer) {
		optimizer.dryRun = true
	}
}

// WithMinSize sets the minimum file size in bytes for optimization.
func WithMinSize(bytes int64) Option {
	return func(optimizer *Optimizer) {
		optimizer.minSize = bytes
	}
}

// WithFullSync configures the optimizer to flush the drive cache on macOS.
func WithFullSync() Option {
	return func(optimizer *Optimizer) {
		optimizer.fullSync = true
	}
}

// WithClone configures the optimizer to create copy-on-write clones instead of hard links.
func WithClone() Option {
	return func(optimizer *Optimizer) {
		optimizer.clone = true
	}
}
