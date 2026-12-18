package optimizer

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"os"
)

const prefixSize = 64

type sizeKey struct {
	device uint64
	size   int64
}

type candidate struct {
	action
	fresh bool
}

// shortlist groups files by size and compares the first few bytes of larger groups.
func (o *Optimizer) shortlist(root *os.Root, files []*file, next *data) ([]*file, []candidate, error) {
	const minSampleSize = 64 * 1024

	type bucket struct {
		count  int
		cached bool
		first  *file
	}

	buckets := make(map[sizeKey]*bucket)
	for _, f := range files {
		key := sizeKey{f.id.Device, f.info.Size()}
		group := buckets[key]
		if group == nil {
			group = &bucket{first: f}
			buckets[key] = group
		}

		_, cached := o.data.FileCache[f.path]
		group.cached = group.cached || cached || f.links > 1
		group.count++
	}

	var pairs []candidate
	var sampled []*file
	remaining := files[:0]

	for _, f := range files {
		group := buckets[sizeKey{f.id.Device, f.info.Size()}]
		switch {
		case group.cached:
			remaining = append(remaining, f)
		case group.count > 2:
			// Avoid opening a file twice if hashing it is cheaper than sampling it
			size := f.info.Size()
			if size <= prefixSize || size >= minSampleSize {
				sampled = append(sampled, f)
			} else {
				remaining = append(remaining, f)
			}

		case f != group.first:
			ref := group.first
			if ref.owner == f.owner && ref.info.Mode() == f.info.Mode() && ref.security == f.security {
				pairs = append(pairs, candidate{action: action{ref, f}, fresh: true})
			} else {
				remaining = append(remaining, ref, f)
			}
		}
	}

	if !o.noCache && len(sampled)+len(pairs) > 0 {
		next.Distinct = sampleKey(sampled, pairs)
		if next.Distinct == o.data.Distinct {
			o.report.Hits += len(sampled) + 2*len(pairs)
			for _, pair := range pairs {
				o.skip(pair.target.path, differentContents)
			}

			return remaining, nil, nil
		}
	}

	if len(sampled) == 0 {
		return remaining, pairs, nil
	}

	matches, err := o.matchPrefixes(root, sampled)
	if len(matches) > 0 {
		next.Distinct = ""
	}

	return append(remaining, matches...), pairs, err
}

// sampleKey returns a hash of the file metadata used to cache non-matching files.
func sampleKey(files []*file, pairs []candidate) string {
	h := sha256.New()
	var buf [40]byte

	add := func(f *file) {
		binary.LittleEndian.PutUint64(buf[:], f.id.Device)
		binary.LittleEndian.PutUint64(buf[8:], f.id.Index)
		binary.LittleEndian.PutUint64(buf[16:], uint64(f.info.Size()))
		binary.LittleEndian.PutUint64(buf[24:], uint64(f.info.ModTime().UnixNano()))
		binary.LittleEndian.PutUint64(buf[32:], uint64(f.changed))
		h.Write(buf[:])
	}

	for _, f := range files {
		add(f)
	}

	for _, pair := range pairs {
		add(pair.ref)
		add(pair.target)
	}

	return hex.EncodeToString(h.Sum(nil))
}

// matchPrefixes keeps only files with a matching size, volume and prefix.
func (o *Optimizer) matchPrefixes(root *os.Root, files []*file) ([]*file, error) {
	type sample struct {
		sizeKey
		prefix [prefixSize]byte
	}

	samples := make([]sample, len(files))
	err := o.forEach(len(files), func(_ context.Context, i int) error {
		f := files[i]
		handle, err := f.open(root)
		if err != nil {
			return err
		}

		defer handle.Close()

		samples[i].sizeKey = sizeKey{f.id.Device, f.info.Size()}
		_, err = io.ReadFull(handle, samples[i].prefix[:min(prefixSize, f.info.Size())])

		return err
	})

	if err != nil {
		return nil, err
	}

	counts := make(map[sample]int, len(files))
	for _, s := range samples {
		counts[s]++
	}

	matches := files[:0]
	for i, f := range files {
		if counts[samples[i]] > 1 {
			matches = append(matches, f)
		}
	}

	return matches, o.ctx.Err()
}
