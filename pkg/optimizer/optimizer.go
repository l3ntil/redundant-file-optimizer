package optimizer

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
)

const (
	// DefaultParallelLimit is the maximum number of concurrent goroutines that can be used for a
	// single operation.
	DefaultParallelLimit = 8
)

// Optimizer optimizes the files in a given directory.
type Optimizer struct {
	mu sync.Mutex

	settings

	data    *data
	initial *FileHash
	report  Report
}

type settings struct {
	targetPath string

	includePatterns []*regexp.Regexp
	excludePatterns []*regexp.Regexp
	parallelLimit   int
	noCache         bool
	logger          *slog.Logger
	minSize         int64
	dryRun          bool
	clone           bool
	fullSync        bool
	ctx             context.Context
	progress        func(int, int)
}

// Reason describes a skipped file or a difference found during verification.
type Reason string

// Change represents a single file in a dry run or verification report.
type Change struct {
	Path      string `json:"path"`
	Reference string `json:"reference,omitempty"`
	Reason    Reason `json:"reason,omitempty"`
	Kind      string `json:"-"`
}

// Report contains the results of an optimizer operation.
type Report struct {
	Version   int      `json:"version"`
	Operation string   `json:"operation"`
	DryRun    bool     `json:"dry_run"`
	Files     int      `json:"files"`
	Skipped   int      `json:"skipped"`
	Linked    int      `json:"already_linked"`
	Hashed    int      `json:"hashed"`
	Hits      int      `json:"cache_hits"`
	Planned   int      `json:"planned"`
	Completed int      `json:"completed"`
	Bytes     int64    `json:"logical_bytes"`
	Available *uint64  `json:"available_bytes,omitempty"`
	Changes   []Change `json:"changes,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`

	Directories int `json:"-"`
	Symlinks    int `json:"-"`
}

// Report returns the results of the last operation.
func (o *Optimizer) Report() Report {
	o.mu.Lock()
	defer o.mu.Unlock()

	result := o.report
	result.Changes = slices.Clone(result.Changes)
	result.Warnings = slices.Clone(result.Warnings)

	return result
}

// NewOptimizer returns a new Optimizer object initialized with the given options.
func NewOptimizer(targetPath string, options ...Option) (*Optimizer, error) {
	if targetPath == "" {
		return nil, errors.New("directory cannot be empty")
	}

	targetPath, err := filepath.EvalSymlinks(targetPath)
	if err != nil {
		return nil, err
	}

	targetPathAbs, err := filepath.Abs(targetPath)
	if err != nil {
		return nil, err
	}

	result := &Optimizer{
		settings: settings{
			targetPath:    targetPathAbs,
			parallelLimit: DefaultParallelLimit,
			minSize:       1,
			logger:        slog.Default(),
			ctx:           context.Background(),
		},
	}

	for _, option := range options {
		option(result)
	}

	if result.parallelLimit < 1 {
		return nil, fmt.Errorf("--parallel-limit must be positive, got %d", result.parallelLimit)
	}

	if result.ctx == nil || result.logger == nil {
		return nil, errors.New("context and logger must be set")
	}

	if result.minSize < 0 {
		return nil, errors.New("--min-size cannot be negative")
	}

	root, err := os.OpenRoot(targetPathAbs)
	if err != nil {
		return nil, err
	}

	defer root.Close()

	if err := result.initData(root); err != nil {
		return nil, err
	}

	return result, nil
}

// initData loads the data file if it exists or initializes a new data object.
func (o *Optimizer) initData(root *os.Root) error {
	raw, err := readDataFile(root)
	if err != nil {
		return fmt.Errorf("read %s: %w", DataFileName, err)
	}

	initial := o.initial
	o.initial = nil

	if raw == nil {
		o.data = newData()
		return nil
	}

	// Check whether the data file changed before we acquired the lock
	if initial != nil && sha256.Sum256(raw) == *initial {
		return nil
	}

	d, err := decodeData(raw)
	if err != nil {
		return fmt.Errorf("read %s: %w", DataFileName, err)
	}

	if o.data == nil {
		hash := FileHash(sha256.Sum256(raw))
		o.initial = &hash
	}

	o.data = d

	return nil
}

// GetDataFilePath returns the path to the data file.
func (o *Optimizer) GetDataFilePath() string {
	return filepath.Join(o.targetPath, DataFileName)
}

// Clone returns a new Optimizer with the same values as this optimizer.
func (o *Optimizer) Clone() *Optimizer {
	o.mu.Lock()
	defer o.mu.Unlock()

	return &Optimizer{
		settings: o.settings,
		data:     o.data.Clone(),
	}
}

// run locks the target directory and reloads the data file before running the given operation.
func (o *Optimizer) run(name string, fn func(*os.Root) error) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.report = Report{
		Version:   1,
		Operation: name,
		DryRun:    o.dryRun,
	}

	if err := o.ctx.Err(); err != nil {
		return err
	}

	root, err := os.OpenRoot(o.targetPath)
	if err != nil {
		return err
	}

	defer root.Close()

	unlock, err := lockRoot(root)
	if err != nil {
		return fmt.Errorf("lock %s: %w", root.Name(), err)
	}

	defer unlock()

	if err := o.initData(root); err != nil {
		return err
	}

	if o.data.Pending != "" {
		o.report.Warnings = append(
			o.report.Warnings,
			"Previous operation was interrupted. Checking surviving links.",
		)
	}

	if o.data.Version == 0 && len(o.data.SharedFiles) > 0 {
		o.report.Warnings = append(
			o.report.Warnings,
			"Legacy manifest. Original hard links cannot be distinguished from RFO links.",
		)
	}

	o.logger.Info(name, "directory", root.Name(), "dry_run", o.dryRun)

	return fn(root)
}
