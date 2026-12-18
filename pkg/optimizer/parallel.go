package optimizer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"golang.org/x/sync/errgroup"
)

// forEach runs the indexed tasks concurrently until one fails or the operation is canceled.
func (o *Optimizer) forEach(n int, work func(context.Context, int) error) error {
	if n <= 1 || o.parallelLimit == 1 {
		for i := range n {
			if err := o.ctx.Err(); err != nil {
				return err
			}

			if err := work(o.ctx, i); err != nil {
				return err
			}
		}

		return o.ctx.Err()
	}

	group, ctx := errgroup.WithContext(o.ctx)
	group.SetLimit(min(o.parallelLimit, n))

	for i := range n {
		if ctx.Err() != nil {
			break
		}

		group.Go(func() error {
			return work(ctx, i)
		})
	}

	if err := group.Wait(); err != nil {
		return err
	}

	return o.ctx.Err()
}

// linkBatches groups hard links by reference file so they can be created in order.
func linkBatches(actions []action) [][]action {
	indexes := make(map[*file]int)
	var batches [][]action

	for i, a := range actions {
		if index, ok := indexes[a.ref]; ok {
			batches[index] = append(batches[index], a)
			continue
		}

		// Limit the capacity so appending to a batch can't overwrite the next action
		indexes[a.ref] = len(batches)
		batches = append(batches, actions[i:i+1:i+1])
	}

	return batches
}

// parallel applies independent changes concurrently and reports each completed file.
func (o *Optimizer) parallel(actions []action, apply func(context.Context, action) error) error {
	count := len(actions)
	var batches [][]action

	if count > 1 && o.parallelLimit > 1 && o.report.Operation == "optimize" {
		batches = linkBatches(actions)
		count = len(batches)
	}

	var progressLock sync.Mutex

	return o.forEach(count, func(ctx context.Context, i int) error {
		batch := actions[i : i+1]
		if batches != nil {
			batch = batches[i]
		}

		for _, a := range batch {
			if err := ctx.Err(); err != nil {
				return err
			}

			if err := apply(ctx, a); err != nil {
				return fmt.Errorf("%s: %w", a.target.path, err)
			}

			progressLock.Lock()
			o.report.Completed++

			if o.progress != nil {
				o.progress(o.report.Completed, o.report.Planned)
			}

			progressLock.Unlock()
		}

		return nil
	})
}

// syncParents syncs the parent directories of the modified files.
func (o *Optimizer) syncParents(root *os.Root, actions []action) error {
	dirs := make(map[string]uint64)
	for _, a := range actions {
		dirs[filepath.Dir(a.target.path)] = a.target.id.Device
	}

	return o.syncDirs(root, dirs)
}

// syncDirs flushes all affected directories even if the operation was canceled.
func (o *Optimizer) syncDirs(root *os.Root, dirs map[string]uint64) error {
	// On macOS, only flush the drive cache once per volume
	last := make(map[uint64]string)
	var group errgroup.Group
	group.SetLimit(min(o.parallelLimit, len(dirs)))

	for dir, device := range dirs {
		if runtime.GOOS == "darwin" && (o.fullSync || o.report.Operation != "optimize") {
			if _, ok := last[device]; !ok {
				last[device] = dir
				continue
			}
		}

		group.Go(func() error {
			return syncDir(root, dir, false)
		})
	}

	err := group.Wait()
	for _, dir := range last {
		err = errors.Join(err, syncDir(root, dir, true))
	}

	return err
}
