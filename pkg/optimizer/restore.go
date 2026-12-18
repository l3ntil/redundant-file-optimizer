package optimizer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// finishFile sets the file permissions and timestamps before syncing the file.
func finishFile(root *os.Root, out *os.File, path string, mode os.FileMode, modified time.Time) error {
	if err := out.Chmod(mode.Perm()); err != nil {
		return err
	}

	if err := root.Chtimes(path, modified, modified); err != nil {
		return err
	}

	return out.Sync()
}

// copyFile copies the source into a new file and removes the copy on failure.
func copyFile(ctx context.Context, source, destination *os.Root, f *file, path string, modified time.Time) error {
	in, err := f.open(source)
	if err != nil {
		return err
	}

	defer in.Close()

	if source == destination {
		ok, err := plainFile(in)
		if err != nil {
			return err
		}

		if !ok {
			return errors.New("restore would discard extended metadata")
		}
	}

	out, err := destination.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}

	buf := buffers.Get().(*fileBuffer)
	defer buffers.Put(buf)

	n, err := io.CopyBuffer(out, reader{ctx, in}, buf[:])
	if err == nil && n != f.info.Size() {
		err = io.ErrUnexpectedEOF
	}

	if err == nil {
		err = finishFile(destination, out, path, f.info.Mode(), modified)
	}

	err = errors.Join(err, out.Close())
	if err == nil {
		err = f.current(source)
	}

	if err != nil {
		destination.Remove(path)
	}

	return err
}

// Restore separates the hard links created by the optimizer.
func (o *Optimizer) Restore() error {
	return o.run("restore", o.restore)
}

// restore copies the linked files and removes the data file once the operation completes.
func (o *Optimizer) restore(root *os.Root) error {
	t, err := o.scanForUpdate(root)
	if err != nil {
		return err
	}

	var actions []action
	required := make(map[uint64]uint64)
	dirs := make(map[uint64]string)

	for _, group := range o.data.groups(t) {
		for _, f := range group[1:] {
			actions = append(actions, action{group[0], f})
			required[f.id.Device] += uint64(f.info.Size())
			dirs[f.id.Device] = filepath.Dir(f.path)
		}
	}

	slices.SortFunc(actions, func(a, b action) int {
		return strings.Compare(a.target.path, b.target.path)
	})

	for _, a := range actions {
		o.plan(a)
	}

	var available uint64
	for dev, needed := range required {
		free, err := freeSpace(root, dirs[dev])
		if err != nil {
			return err
		}

		available += free
		if free < needed {
			msg := fmt.Sprintf("restore needs %d bytes on %s, only %d available", needed, dirs[dev], free)
			if !o.dryRun {
				return errors.New(msg)
			}

			o.report.Warnings = append(o.report.Warnings, msg)
		}
	}

	if len(required) > 0 {
		o.report.Available = &available
	}

	if o.dryRun {
		return nil
	}

	if len(actions) > 0 {
		o.data.Pending = "restore"
		if err := o.data.save(root, true); err != nil {
			return err
		}
	}

	err = o.parallel(actions, func(ctx context.Context, a action) error {
		return o.split(ctx, root, a)
	})

	if err := errors.Join(err, o.syncParents(root, actions)); err != nil {
		return err
	}

	if err := root.Remove(DataFileName); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	o.data = newData()

	return syncDir(root, ".", true)
}

// split replaces a hard link with an independent copy of its current contents.
func (o *Optimizer) split(ctx context.Context, root *os.Root, a action) error {
	f := a.target
	tmp := tempName(f.path)

	// Use the original modification time if available
	modified := f.info.ModTime()
	if prior, ok := o.data.Origins[f.path]; ok {
		modified = prior.Modified
	}

	if err := copyFile(ctx, root, root, f, tmp, modified); err != nil {
		return err
	}

	return o.install(ctx, root, a, tmp)
}
