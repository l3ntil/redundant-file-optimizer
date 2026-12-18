package optimizer

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// DataFileName is the name of the core data file for an optimizer.
	DataFileName = "rfo-data.json"
)

type fileID struct {
	Device uint64 `json:"device"`
	Index  uint64 `json:"index"`
}

type origin struct {
	ID       fileID    `json:"linked_id"`
	Modified time.Time `json:"modified"`
}

// data contains the hard link mappings and file cache for an optimized directory.
type data struct {
	Version     int                       `json:"version"`
	Distinct    string                    `json:"distinct,omitempty"`
	Pending     string                    `json:"pending,omitempty"`
	SharedFiles SharedFileMap             `json:"shared_files"`
	Origins     map[string]origin         `json:"origins"`
	FileCache   map[string]fileCacheEntry `json:"file_cache"`
}

// fileCacheEntry represents a file's state during the previous optimization.
type fileCacheEntry struct {
	Hash    string    `json:"hash"`
	Size    int64     `json:"size"`
	Updated time.Time `json:"updated"`
	ID      fileID    `json:"id"`
	Changed int64     `json:"changed"`
}

// SharedFileMap represents a mapping between shared file hashes and their corresponding
// file paths.
type SharedFileMap map[FileHash][]string

// MarshalText encodes the file hash as hexadecimal text.
func (h FileHash) MarshalText() ([]byte, error) {
	return []byte(h.String()), nil
}

// UnmarshalText decodes a hexadecimal SHA-256 hash into h.
func (h *FileHash) UnmarshalText(b []byte) error {
	value, err := FileHashFromString(string(b))
	if err != nil {
		return err
	}

	*h = value

	return nil
}

// newData returns a new initialized data object.
func newData() *data {
	return &data{
		Version:     1,
		SharedFiles: make(SharedFileMap),
		Origins:     make(map[string]origin),
		FileCache:   make(map[string]fileCacheEntry),
	}
}

// MatchesFileInfo returns whether the fs.FileInfo matches this cache entry.
func (f fileCacheEntry) MatchesFileInfo(fileInfo fs.FileInfo) bool {
	return f.Size == fileInfo.Size() && f.Updated.Equal(fileInfo.ModTime())
}

// Clone returns a copy of this data object.
func (d *data) Clone() *data {
	result := *d
	result.SharedFiles = maps.Clone(d.SharedFiles)
	result.Origins = maps.Clone(d.Origins)
	result.FileCache = maps.Clone(d.FileCache)

	for hash, paths := range result.SharedFiles {
		result.SharedFiles[hash] = slices.Clone(paths)
	}

	return &result
}

// matches returns whether the given data would produce the same data file.
func (d *data) matches(other *data) bool {
	return d.Version == other.Version &&
		d.Pending == other.Pending &&
		d.Distinct == other.Distinct &&
		maps.Equal(d.Origins, other.Origins) &&
		maps.Equal(d.FileCache, other.FileCache) &&
		maps.EqualFunc(d.SharedFiles, other.SharedFiles, slices.Equal[[]string])
}

// validPath returns whether the given path can be stored in the data file.
func validPath(path string) bool {
	return utf8.ValidString(path) && filepath.IsLocal(path) && filepath.Clean(path) == path &&
		path != "." && !strings.EqualFold(path, DataFileName) && !strings.ContainsRune(path, 0)
}

// decodeData deserializes and validates the contents of the data file.
func decodeData(raw []byte) (*data, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("invalid manifest encoding")
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()

	var d data
	if err := dec.Decode(&d); err != nil {
		return nil, err
	}

	if len(bytes.TrimSpace(raw[dec.InputOffset():])) > 0 {
		return nil, errors.New("unexpected trailing data")
	}

	if d.Version < 0 || d.Version > 1 || d.SharedFiles == nil || d.FileCache == nil {
		return nil, errors.New("unrecognized manifest")
	}

	seen := make(map[string]bool)
	for _, paths := range d.SharedFiles {
		if len(paths) < 2 {
			return nil, errors.New("incomplete link group")
		}

		for _, path := range paths {
			if !validPath(path) || seen[path] {
				return nil, fmt.Errorf("invalid or repeated path %q", path)
			}

			if _, ok := d.Origins[path]; d.Version == 1 && !ok {
				return nil, fmt.Errorf("missing link identity for %q", path)
			}

			seen[path] = true
		}
	}

	for path := range d.Origins {
		if !seen[path] || d.Version == 0 {
			return nil, fmt.Errorf("unexpected origin %q", path)
		}
	}

	for path, entry := range d.FileCache {
		if !validPath(path) {
			return nil, fmt.Errorf("invalid cache path %q", path)
		}

		// Older manifests use local offsets. maps.Equal also compares time locations.
		if entry.Updated.Location() != time.UTC {
			entry.Updated = entry.Updated.UTC()
			d.FileCache[path] = entry
		}
	}

	return &d, nil
}

// readDataFile returns the contents of the data file if it exists.
func readDataFile(root *os.Root) ([]byte, error) {
	info, err := root.Lstat(DataFileName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	if !info.Mode().IsRegular() {
		return nil, errors.New("manifest must be a regular file")
	}

	meta, err := identify(root, DataFileName, info)
	if err != nil {
		return nil, err
	}

	if meta.links != 1 {
		return nil, errors.New("manifest must have a single link")
	}

	return root.ReadFile(DataFileName)
}

// tempName returns a random temporary path in the same directory as the given file.
func tempName(path string) string {
	return filepath.Join(filepath.Dir(path), ".rfo-"+rand.Text()+".tmp")
}

// save writes the data object to a temporary file and replaces the existing data file.
func (d *data) save(root *os.Root, fullSync bool) error {
	tmp := tempName(DataFileName)
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}

	defer root.Remove(tmp)

	err = json.NewEncoder(f).Encode(d)
	if err == nil {
		err = syncFile(f, fullSync)
	}

	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}

	if err := root.Rename(tmp, DataFileName); err != nil {
		return err
	}

	return syncDir(root, ".", fullSync)
}
