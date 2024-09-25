package optimizer

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

const (
	// DefaultParallelLimit is the maximum number of concurrent goroutines that can be used for a
	// single operation.
	DefaultParallelLimit = 8
)

// Optimizer optimizes the files in a given directory.
type Optimizer struct {
	targetPath string

	includePatterns []*regexp.Regexp
	excludePatterns []*regexp.Regexp
	parallelLimit   int
	noCache         bool
	logger          *slog.Logger

	data *data
}

// NewOptimizer returns a new Optimizer object initialized with the given options.
func NewOptimizer(targetPath string, options ...Option) (*Optimizer, error) {
	if _, err := os.Stat(targetPath); errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("path %s does not exist", targetPath)
	}

	targetPathAbs, err := filepath.Abs(targetPath)
	if err != nil {
		return nil, fmt.Errorf("failed to get absolute path of target path %s: %w", targetPath, err)
	}

	logger := slog.New(
		slog.NewJSONHandler(
			os.Stderr,
			&slog.HandlerOptions{
				Level: slog.LevelInfo,
			},
		),
	)

	logger = logger.With("target_path", targetPathAbs)

	result := &Optimizer{
		targetPath:    targetPathAbs,
		parallelLimit: DefaultParallelLimit,
		logger:        logger,
	}

	for _, option := range options {
		option(result)
	}

	if err := result.initData(); err != nil {
		return nil, fmt.Errorf("failed to initialize data: %w", err)
	}

	return result, nil
}

// initData is a helper that loads a data file if it exists under the given path,
// otherwise creating a new data object.
func (o *Optimizer) initData() error {
	o.data = newData()

	dataFilePath := o.GetDataFilePath()

	if _, err := os.Lstat(dataFilePath); err == nil {
		if err := o.data.LoadFromPath(dataFilePath); err != nil {
			return fmt.Errorf("failed to load data from path: %w", err)
		}
	}

	return nil
}

// GetDataFilePath returns the path to the data file.
func (o *Optimizer) GetDataFilePath() string {
	return filepath.Join(o.targetPath, DataFileName)
}

// Clone returns a new Optimizer with the same values as this optimizer.
func (o *Optimizer) Clone() *Optimizer {
	return &Optimizer{
		targetPath:      o.targetPath,
		parallelLimit:   o.parallelLimit,
		noCache:         o.noCache,
		logger:          o.logger,
		data:            o.data.Clone(),
		includePatterns: slices.Clone(o.includePatterns),
		excludePatterns: slices.Clone(o.excludePatterns),
	}
}

// relativeToTarget returns the given path relative to the optimizer's target path.
func (o *Optimizer) relativeToTarget(path string) string {
	return filepath.Join(o.targetPath, path)
}
