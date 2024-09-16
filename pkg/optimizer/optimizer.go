package optimizer

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
)

const (
	// DefaultSharedDirectory is the default directory where shared files are stored.
	DefaultSharedDirectory = "rfo-shared"

	// DefaultParallelLimit is the maximum number of concurrent goroutines that can be used for a
	// single operation.
	DefaultParallelLimit = 8
)

// Optimizer optimizes the files in a given directory.
type Optimizer struct {
	targetPath string

	includePatterns []*regexp.Regexp
	excludePatterns []*regexp.Regexp
	sharedDirectory string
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

	result := &Optimizer{
		targetPath:      targetPathAbs,
		sharedDirectory: DefaultSharedDirectory,
		parallelLimit:   DefaultParallelLimit,
		logger: slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		})),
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

// GetSharedPath returns the path to the shared file directory.
func (o *Optimizer) GetSharedPath() string {
	return filepath.Join(o.targetPath, o.sharedDirectory)
}

// GetDataFilePath returns the path to the data file.
func (o *Optimizer) GetDataFilePath() string {
	return filepath.Join(o.GetSharedPath(), DataFileName)
}
