package optimizer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/util"
	"golang.org/x/sync/errgroup"
)

type metadata struct {
	id       fileID
	links    uint64
	owner    uint64
	security string
	changed  int64
}

type file struct {
	metadata
	path string
	info os.FileInfo
	hash FileHash
}

type tree struct {
	files    []*file
	byPath   map[string]*file
	dirs     []*file
	symlinks []*file
}

// scan collects file metadata under the given directory without following symbolic links.
func (o *Optimizer) scan(root *os.Root) (*tree, error) {
	t := &tree{byPath: make(map[string]*file)}
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if err := o.ctx.Err(); err != nil {
			return err
		}

		if name == "." || name == DataFileName {
			return nil
		}

		path := filepath.FromSlash(name)
		if !validPath(path) {
			return fmt.Errorf("unsafe or reserved path %q", path)
		}

		info, err := d.Info()
		if err != nil {
			return err
		}

		f := &file{path: path, info: info}

		switch {
		case info.IsDir():
			if o.report.Operation == "copy" {
				t.dirs = append(t.dirs, f)
			}

		case info.Mode()&fs.ModeSymlink != 0:
			if o.report.Operation == "copy" {
				t.symlinks = append(t.symlinks, f)
			} else {
				o.skip(path, "symbolic link")
			}

		case info.Mode().IsRegular():
			f.metadata, err = identify(root, path, info)
			if err != nil {
				return fmt.Errorf("identify %s: %w", path, err)
			}

			t.byPath[path] = f
			t.files = append(t.files, f)
			o.report.Files++

		default:
			o.skip(path, "special file")
		}

		return nil
	})

	return t, err
}

// scanForUpdate scans the target directory and syncs any changes from an interrupted operation.
func (o *Optimizer) scanForUpdate(root *os.Root) (*tree, error) {
	t, err := o.scan(root)
	if err != nil || o.dryRun || o.data.Pending == "" {
		return t, err
	}

	// The previous operation may have stopped between renaming a file and syncing its directory.
	dirs := make(map[string]uint64)
	for _, f := range t.files {
		if _, linked := o.data.Origins[f.path]; linked || o.data.Pending == "clone" {
			dirs[filepath.Dir(f.path)] = f.id.Device
		}
	}

	return t, o.syncDirs(root, dirs)
}

// skip counts a skipped path and records the reason in the dry run report.
func (o *Optimizer) skip(path, reason string) {
	o.report.Skipped++
	o.logger.Debug("skipped", "path", path, "reason", reason)

	if o.dryRun {
		o.report.Changes = append(o.report.Changes, Change{Path: path, Reason: Reason(reason)})
	}
}

// selected reports whether the file meets the size and path filters.
func (o *Optimizer) selected(f *file) bool {
	return f.info.Size() >= o.minSize &&
		(len(o.includePatterns) == 0 || util.AtLeastOneMatch(o.includePatterns, f.path)) &&
		!util.AtLeastOneMatch(o.excludePatterns, f.path)
}

// check compares the file's identity, size, mode and modification time with the scan results.
func (f *file) check(info os.FileInfo) error {
	if !os.SameFile(f.info, info) || info.Size() != f.info.Size() ||
		info.Mode() != f.info.Mode() || !info.ModTime().Equal(f.info.ModTime()) {
		return fmt.Errorf("%s changed during operation", f.path)
	}

	return nil
}

// current checks whether the file still matches its original file info.
func (f *file) current(root *os.Root) error {
	info, err := root.Lstat(f.path)
	if err != nil {
		return err
	}

	return f.check(info)
}

// unchanged checks the file info, link count and change time against the original values.
func (f *file) unchanged(root *os.Root) error {
	info, err := root.Lstat(f.path)
	if err != nil {
		return err
	}

	if err := f.check(info); err != nil {
		return err
	}

	meta, err := identify(root, f.path, info)
	if err != nil {
		return err
	}

	if meta != f.metadata {
		return fmt.Errorf("%s changed during operation", f.path)
	}

	return nil
}

// open returns a handle to the file after validating its file info.
func (f *file) open(root *os.Root) (*os.File, error) {
	handle, err := root.Open(f.path)
	if err != nil {
		return nil, err
	}

	info, err := handle.Stat()
	if err == nil {
		err = f.check(info)
	}

	if err != nil {
		handle.Close()
		return nil, err
	}

	return handle, nil
}

// cache returns a cache entry containing the file's hash and metadata.
func (f *file) cache() fileCacheEntry {
	return fileCacheEntry{
		Hash:    f.hash.String(),
		Size:    f.info.Size(),
		Updated: f.info.ModTime().UTC(),
		ID:      f.id,
		Changed: f.changed,
	}
}

type reader struct {
	ctx  context.Context
	file *os.File
}

// Read checks for cancellation before reading from the file into p.
func (r reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}

	return r.file.Read(p)
}

type fileBuffer [64 * 1024]byte

var buffers = sync.Pool{
	New: func() any {
		return new(fileBuffer)
	},
}

// digest computes the file's SHA-256 hash and checks that the file has not changed.
func (f *file) digest(ctx context.Context, root *os.Root) error {
	handle, err := f.open(root)
	if err != nil {
		return err
	}

	defer handle.Close()

	buf := buffers.Get().(*fileBuffer)
	defer buffers.Put(buf)

	h := sha256.New()
	if _, err := io.CopyBuffer(h, reader{ctx, handle}, buf[:]); err != nil {
		return err
	}

	h.Sum(f.hash[:0])

	return f.unchanged(root)
}

// hashFiles obtains one hash per distinct file and reuses cached hashes when allowed.
func (o *Optimizer) hashFiles(root *os.Root, files []*file, allowCache bool) error {
	group, ctx := errgroup.WithContext(o.ctx)
	group.SetLimit(min(o.parallelLimit, len(files)))

	first := make(map[fileID]*file, len(files))
	for _, f := range files {
		if ctx.Err() != nil {
			break
		}

		if first[f.id] != nil {
			continue
		}

		first[f.id] = f
		cached, ok := o.data.FileCache[f.path]
		if allowCache && ok && cached.ID == f.id && cached.Changed == f.changed && cached.MatchesFileInfo(f.info) {
			hash, err := FileHashFromString(cached.Hash)
			if err == nil {
				f.hash = hash
				o.report.Hits++
				continue
			}
		}

		o.report.Hashed++
		group.Go(func() error { return f.digest(ctx, root) })
	}

	if err := group.Wait(); err != nil {
		return err
	}

	if err := o.ctx.Err(); err != nil {
		return err
	}

	for _, f := range files {
		f.hash = first[f.id].hash
	}

	return nil
}

// groups returns groups of recorded paths that still refer to the same file.
func (d *data) groups(t *tree) [][]*file {
	var groups [][]*file

	for _, paths := range d.SharedFiles {
		byID := make(map[fileID][]*file)

		for _, path := range paths {
			f := t.byPath[path]
			if f == nil || (d.Version != 0 && d.Origins[path].ID != f.id) {
				continue
			}

			byID[f.id] = append(byID[f.id], f)
		}

		for _, members := range byID {
			if len(members) > 1 {
				groups = append(groups, members)
			}
		}
	}

	slices.SortFunc(groups, func(a, b []*file) int {
		return strings.Compare(a[0].path, b[0].path)
	})

	return groups
}

// remember records a linked path and its original modification time for restoration.
func (d *data) remember(hash FileHash, ref, target *file, old *data) {
	modified := target.info.ModTime()
	if prior, ok := old.Origins[target.path]; ok && prior.ID == target.id {
		modified = prior.Modified
	}

	d.Origins[target.path] = origin{ref.id, modified}
	d.SharedFiles[hash] = append(d.SharedFiles[hash], target.path)
}

// equalBytes compares the contents of the two files and optionally hashes the matching bytes.
func equalBytes(ctx context.Context, a, b *os.File, digest hash.Hash) (bool, error) {
	left := buffers.Get().(*fileBuffer)
	right := buffers.Get().(*fileBuffer)
	defer buffers.Put(left)
	defer buffers.Put(right)

	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}

		n, leftErr := io.ReadFull(a, left[:])
		m, rightErr := io.ReadFull(b, right[:])

		for _, err := range []error{leftErr, rightErr} {
			if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				return false, err
			}
		}

		if !bytes.Equal(left[:n], right[:m]) {
			return false, nil
		}

		if digest != nil {
			digest.Write(left[:n])
		}

		if leftErr != nil {
			return true, nil
		}
	}
}
