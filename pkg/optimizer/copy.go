package optimizer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/util"
)

// checkEmpty rejects a copy destination that already contains files.
func checkEmpty(toPath string) error {
	pathEmpty, err := util.PathIsEmpty(toPath)
	if err != nil {
		return err
	}

	if !pathEmpty {
		return fmt.Errorf("path %s is not empty", toPath)
	}

	return nil
}

// getDestinationPath resolves and validates the given destination path.
func getDestinationPath(fromPath, toPath string) (string, error) {
	if toPath == "" {
		return "", errors.New("empty copy destination")
	}

	path, err := filepath.Abs(toPath)
	if err != nil {
		return "", err
	}

	parent := path
	var tail string

	for {
		_, err = os.Lstat(parent)
		if !errors.Is(err, os.ErrNotExist) {
			break
		}

		if filepath.Dir(parent) == parent {
			return "", err
		}

		tail = filepath.Join(filepath.Base(parent), tail)
		parent = filepath.Dir(parent)
	}

	base, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}

	toPath = filepath.Join(base, tail)

	// Neither directory can contain the other
	source := strings.ToLower(fromPath)
	target := strings.ToLower(toPath)

	contains := func(parent, path string) bool {
		relativePath, err := filepath.Rel(parent, path)

		return err == nil && filepath.IsLocal(relativePath)
	}

	if contains(source, target) || contains(target, source) {
		return "", errors.New("copy directories must not overlap")
	}

	if tail == "" {
		return toPath, checkEmpty(toPath)
	}

	return toPath, nil
}

// Copy copies this optimizer to a new path and returns a new corresponding optimizer.
func (o *Optimizer) Copy(toPath string) (*Optimizer, error) {
	var result *Optimizer

	err := o.run("copy", func(root *os.Root) error {
		path, err := getDestinationPath(root.Name(), toPath)
		if err != nil {
			return err
		}

		source, err := o.scan(root)
		if err != nil {
			return err
		}

		target := path
		_, err = os.Lstat(path)
		staged := errors.Is(err, os.ErrNotExist)

		if staged && !o.dryRun {
			parent := filepath.Dir(path)
			if err := os.MkdirAll(parent, 0700); err != nil {
				return err
			}

			target, err = os.MkdirTemp(parent, ".rfo-copy-")
			if err != nil {
				return err
			}

			// Discard the temporary directory if the copy fails
			defer func() {
				if result == nil {
					o.report.Completed = 0
					os.RemoveAll(target)
				}
			}()
		}

		copied, err := o.copyTree(root, target, source)
		if err != nil {
			if !staged && !o.dryRun {
				return fmt.Errorf("copy to %s incomplete: %w", path, err)
			}

			return err
		}

		if o.dryRun {
			return nil
		}

		if staged {
			if err := os.Rename(target, path); err != nil {
				return err
			}
		}

		result = &Optimizer{
			settings: o.settings,
			data:     copied,
		}

		result.targetPath = path

		return nil
	})

	return result, err
}

// copyTree copies the files and links to the given directory.
func (o *Optimizer) copyTree(root *os.Root, path string, source *tree) (*data, error) {
	first := make(map[fileID]*file)
	var sources []action
	var aliases []*file

	o.report.Directories = len(source.dirs)
	o.report.Symlinks = len(source.symlinks)

	if o.dryRun {
		for _, dir := range source.dirs {
			o.report.Changes = append(o.report.Changes, Change{Path: dir.path, Kind: "directory"})
		}
	}

	for _, f := range source.files {
		if reference := first[f.id]; reference != nil {
			aliases = append(aliases, f)
			o.report.Linked++

			if o.dryRun {
				o.report.Changes = append(o.report.Changes, Change{Path: f.path, Reference: reference.path, Kind: "hard link"})
			}

			continue
		}

		first[f.id] = f
		a := action{target: f}
		sources = append(sources, a)
		o.plan(a)
	}

	if o.dryRun {
		for _, link := range source.symlinks {
			o.report.Changes = append(o.report.Changes, Change{Path: link.path, Kind: "symlink"})
		}

		return nil, nil
	}

	destination, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}

	defer destination.Close()

	unlock, err := lockRoot(destination)
	if err != nil {
		return nil, err
	}

	defer unlock()

	if err := checkEmpty(path); err != nil {
		return nil, err
	}

	for _, dir := range source.dirs {
		if err := destination.Mkdir(dir.path, 0700); err != nil {
			return nil, err
		}
	}

	err = o.parallel(sources, func(ctx context.Context, a action) error {
		return copyFile(ctx, root, destination, a.target, a.target.path, a.target.info.ModTime())
	})

	if err != nil {
		return nil, err
	}

	// Create the hard links after all of the reference files have been copied
	for _, f := range aliases {
		if err := o.ctx.Err(); err != nil {
			return nil, err
		}

		if err := f.current(root); err != nil {
			return nil, err
		}

		reference := first[f.id]
		if err := destination.Link(reference.path, f.path); err != nil {
			return nil, err
		}
	}

	for _, f := range source.symlinks {
		target, err := root.Readlink(f.path)
		if err != nil {
			return nil, err
		}

		if err := destination.Symlink(target, f.path); err != nil {
			return nil, err
		}
	}

	copied, err := o.copyData(destination, source)
	if err != nil {
		return nil, err
	}

	for i := len(source.dirs) - 1; i >= 0; i-- {
		dir := source.dirs[i]
		if err := destination.Chmod(dir.path, dir.info.Mode()); err != nil {
			return nil, err
		}
	}

	if err := o.ctx.Err(); err != nil {
		return nil, err
	}

	if err := copied.save(destination, true); err != nil {
		return nil, err
	}

	return copied, nil
}

// copyData builds a new data object using the file IDs and hashes of the copied files.
func (o *Optimizer) copyData(root *os.Root, source *tree) (*data, error) {
	next := newData()

	for _, group := range o.data.groups(source) {
		var reference *file

		for _, f := range group {
			info, err := root.Lstat(f.path)
			if err != nil {
				return nil, err
			}

			if reference == nil {
				meta, err := identify(root, f.path, info)
				if err != nil {
					return nil, err
				}

				reference = &file{metadata: meta, info: info, path: f.path}
				if err := reference.digest(o.ctx, root); err != nil {
					return nil, err
				}

				next.FileCache[reference.path] = reference.cache()
			}

			if !os.SameFile(reference.info, info) {
				return nil, fmt.Errorf("copy lost link %s", f.path)
			}

			next.remember(reference.hash, reference, f, o.data)
		}
	}

	return next, nil
}
