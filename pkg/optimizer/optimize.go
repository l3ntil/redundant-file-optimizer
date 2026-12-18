package optimizer

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"os"
	"slices"
)

type action struct {
	ref    *file
	target *file
}

// plan adds a proposed change and its size to the report.
func (o *Optimizer) plan(a action) {
	o.report.Planned++
	o.report.Bytes += a.target.info.Size()

	if o.dryRun {
		change := Change{Path: a.target.path}
		if a.ref != nil {
			change.Reference = a.ref.path
		}

		o.report.Changes = append(o.report.Changes, change)
	}
}

// Optimize replaces duplicate files with hard links or copy-on-write clones.
func (o *Optimizer) Optimize() error {
	if o.clone {
		return o.run("clone", o.optimize)
	}

	return o.run("optimize", o.optimize)
}

// candidates returns files of the same size on the same volume that can be optimized.
func (o *Optimizer) candidates(t *tree, managed map[fileID][]*file) []*file {
	first := make(map[sizeKey]*file)
	var files []*file

	for _, f := range t.files {
		if f.info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
			o.skip(f.path, "special permissions")
			continue
		}

		if !o.selected(f) {
			o.skip(f.path, "filtered")
			continue
		}

		if f.links > 1 {
			members := managed[f.id]
			if len(members) == 0 || uint64(len(members)) != f.links {
				o.skip(f.path, "pre-existing or external hard link")
				continue
			}

			if f != members[0] {
				continue
			}

			if slices.ContainsFunc(members, func(m *file) bool { return !o.selected(m) }) {
				o.skip(f.path, "group contains excluded paths")
				continue
			}
		}

		key := sizeKey{f.id.Device, f.info.Size()}
		prior, ok := first[key]
		if !ok {
			first[key] = f
			continue
		}

		if prior != nil {
			files = append(files, prior)
			first[key] = nil
		}

		files = append(files, f)
	}

	return files
}

// optimize finds duplicate files and applies the corresponding links or clones.
func (o *Optimizer) optimize(root *os.Root) error {
	t, err := o.scanForUpdate(root)
	if err != nil {
		return err
	}

	managed := make(map[fileID][]*file)
	var existing []*file

	for _, members := range o.data.groups(t) {
		managed[members[0].id] = members
		existing = append(existing, members[0])
		o.report.Linked += len(members) - 1
	}

	next := newData()
	files, pairs, err := o.shortlist(root, o.candidates(t, managed), next)
	if err != nil {
		return err
	}

	if err := o.hashFiles(root, append(existing, files...), !o.noCache); err != nil {
		return err
	}

	if !o.noCache {
		next.FileCache = make(map[string]fileCacheEntry, len(files)+len(existing))
	}

	for _, ref := range existing {
		for _, member := range managed[ref.id] {
			next.remember(ref.hash, ref, member, o.data)
		}

		if !o.noCache {
			next.FileCache[ref.path] = ref.cache()
		}
	}

	actions, err := o.planLinks(root, files, pairs, next)
	if err != nil || o.dryRun {
		return err
	}

	return o.applyLinks(root, next, actions)
}

// planLinks selects duplicate files with matching contents and compatible metadata.
func (o *Optimizer) planLinks(root *os.Root, files []*file, pairs []candidate, next *data) ([]action, error) {
	// Use an existing hard link as the reference file if possible
	slices.SortStableFunc(files, func(a, b *file) int {
		return cmp.Compare(b.links, a.links)
	})

	type key struct {
		hash     FileHash
		device   uint64
		owner    uint64
		mode     os.FileMode
		security string
	}

	refs := make(map[key]*file, len(files))
	seen := make(map[FileHash]bool)

	for _, f := range files {
		// A cache entry takes up about 200 bytes
		if !o.noCache && f.info.Size() >= 256 {
			next.FileCache[f.path] = f.cache()
		}

		k := key{f.hash, f.id.Device, f.owner, f.info.Mode(), f.security}
		ref := refs[k]
		if ref == nil {
			refs[k] = f
			if seen[f.hash] {
				o.skip(f.path, "different volume, permissions or ownership")
			}

			seen[f.hash] = true

			continue
		}

		if f.links > 1 {
			continue
		}

		pairs = append(pairs, candidate{action: action{ref, f}})
	}

	reasons := make([]string, len(pairs))
	err := o.forEach(len(pairs), func(ctx context.Context, i int) error {
		reason, err := compare(ctx, root, pairs[i])
		reasons[i] = reason

		return err
	})

	if err != nil {
		return nil, err
	}

	actions := make([]action, 0, len(pairs))
	for i, pair := range pairs {
		ref, f := pair.ref, pair.target
		if pair.fresh && reasons[i] != differentContents {
			next.Distinct = ""
		}

		if reason := reasons[i]; reason != "" {
			o.skip(f.path, reason)
			delete(next.FileCache, f.path)
			delete(next.FileCache, ref.path)
			continue
		}

		if pair.fresh {
			o.report.Hashed++
		}

		if !o.clone {
			if _, ok := next.Origins[ref.path]; !ok {
				next.remember(ref.hash, ref, ref, o.data)
			}

			next.remember(ref.hash, ref, f, o.data)
		}

		actions = append(actions, pair.action)
		o.plan(pair.action)
	}

	return actions, nil
}

// applyLinks replaces duplicate files and updates the data file.
func (o *Optimizer) applyLinks(root *os.Root, next *data, actions []action) error {
	if err := o.ctx.Err(); err != nil {
		return err
	}

	if len(actions) == 0 && o.data.matches(next) {
		return nil
	}

	fullSync := o.fullSync || o.clone

	// Save the expected file IDs before linking so we can recover after an interruption
	if len(actions) > 0 {
		next.Pending = o.report.Operation
		if err := next.save(root, fullSync); err != nil {
			return err
		}

		err := o.parallel(actions, func(ctx context.Context, a action) error {
			return o.replace(ctx, root, a)
		})

		if err := errors.Join(err, o.syncParents(root, actions)); err != nil {
			return err
		}
	}

	if !o.noCache {
		for _, a := range actions {
			next.FileCache[a.ref.path] = a.ref.cache()
			if o.clone {
				next.FileCache[a.target.path] = a.target.cache()
			} else {
				delete(next.FileCache, a.target.path)
			}
		}
	}

	next.Pending = ""
	if err := next.save(root, fullSync); err != nil {
		return err
	}

	o.data = next

	return nil
}

const differentContents = "different contents"

// compare returns the reason the given files cannot be linked, if any.
func compare(ctx context.Context, root *os.Root, a candidate) (string, error) {
	left, err := a.ref.open(root)
	if err != nil {
		return "", err
	}

	defer left.Close()

	right, err := a.target.open(root)
	if err != nil {
		return "", err
	}

	defer right.Close()

	for _, f := range []*os.File{left, right} {
		ok, err := plainFile(f)
		if err != nil {
			return "", fmt.Errorf("check metadata of %s: %w", f.Name(), err)
		}

		if !ok {
			return "extended metadata", nil
		}
	}

	var digest hash.Hash
	if a.fresh {
		digest = sha256.New()
	}

	equal, err := equalBytes(ctx, left, right, digest)
	if err != nil {
		return "", err
	}

	if !equal {
		if a.fresh {
			return differentContents, nil
		}

		return "cached digest disagrees with contents", nil
	}

	if a.fresh {
		digest.Sum(a.ref.hash[:0])
		a.target.hash = a.ref.hash

		return "", a.unchanged(root)
	}

	return "", nil
}

// unchanged checks that both files still match the scan before staging a change.
func (a action) unchanged(root *os.Root) error {
	if err := a.ref.unchanged(root); err != nil {
		return err
	}

	return a.target.unchanged(root)
}

// replace stages a hard link or clone in the target directory.
func (o *Optimizer) replace(ctx context.Context, root *os.Root, a action) error {
	ref, target := a.ref, a.target
	tmp := tempName(target.path)

	if err := a.unchanged(root); err != nil {
		return err
	}

	if o.clone {
		in, err := ref.open(root)
		if err != nil {
			return err
		}

		err = cloneFile(root, in, tmp)
		in.Close()
		if err != nil {
			return fmt.Errorf("clone unavailable: %w", err)
		}
	} else if err := root.Link(ref.path, tmp); err != nil {
		return err
	}

	return o.install(ctx, root, a, tmp)
}

// install checks the staged file and both paths before atomically replacing the target.
func (o *Optimizer) install(ctx context.Context, root *os.Root, a action, tmp string) error {
	defer func() {
		if tmp != "" {
			root.Remove(tmp)
		}
	}()

	ref, target := a.ref, a.target
	restoring := o.report.Operation == "restore"
	cloning := o.report.Operation == "clone"

	if cloning {
		out, err := root.Open(tmp)
		if err != nil {
			return err
		}

		err = finishFile(root, out, tmp, target.info.Mode(), target.info.ModTime())
		if err = errors.Join(err, out.Close()); err != nil {
			return err
		}
	}

	info, err := root.Lstat(tmp)
	if err != nil {
		return err
	}

	if cloning || restoring {
		meta, err := identify(root, tmp, info)
		if err != nil {
			return err
		}

		if meta.owner != target.owner || meta.security != target.security || info.Mode() != target.info.Mode() {
			if cloning {
				return errors.New("clone would change permissions or ownership")
			}

			return errors.New("cannot preserve ownership or file attributes")
		}
	} else if !os.SameFile(info, ref.info) {
		return errors.New("staged link changed")
	}

	if err := ref.current(root); err != nil {
		return err
	}

	// Restoring another name for the same inode changes its link count and change time.
	if restoring {
		err = target.current(root)
	} else {
		err = target.unchanged(root)
	}

	if err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if err := root.Rename(tmp, target.path); err != nil {
		return err
	}

	tmp = ""
	installed, err := root.Lstat(target.path)
	if err != nil {
		return err
	}

	if restoring {
		if !os.SameFile(info, installed) || os.SameFile(target.info, installed) {
			return errors.New("file was not separated")
		}

		return nil
	}

	if !os.SameFile(info, installed) {
		return errors.New("replacement changed")
	}

	meta, err := identify(root, target.path, installed)
	if err != nil {
		return err
	}

	if cloning {
		target.info, target.metadata = installed, meta
	} else {
		ref.metadata = meta
	}

	return nil
}
