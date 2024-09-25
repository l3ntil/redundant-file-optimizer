package optimizer

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"sync"
	"time"
)

const (
	// DataFileName is the name of the core data file for an optimizer.
	DataFileName = "rfo-data.json"
)

// data is a structure containing the hard link mappings for an
// optimized path.
// This structure is serialized to a
type data struct {
	SharedFiles     SharedFileMap `json:"shared_files"`
	SharedFilesLock *sync.RWMutex `json:"-"`

	FileCache     map[string]fileCacheEntry `json:"file_cache"`
	FileCacheLock *sync.RWMutex             `json:"-"`
}

// fileCacheEntry represents a file's state during the previous optimization.
type fileCacheEntry struct {
	Hash    string    `json:"hash"`
	Size    int64     `json:"size"`
	Updated time.Time `json:"updated"`
}

// SharedFileMap represents a mapping between shared file hashes and their corresponding
// file paths.
// This is necessary because the JSON package doesn't know how to handle slices with a
// fixed size.
type SharedFileMap map[FileHash][]string

// MarshalJSON implements the json.Marshaler.MarshalJSON(...) interface.
func (h SharedFileMap) MarshalJSON() ([]byte, error) {
	translatedMap := make(map[string][]string, len(h))

	for hash, files := range h {
		translatedMap[hash.String()] = files
	}

	return json.Marshal(translatedMap)
}

// UnmarshalJSON implements the json.Marshaler.UnmarshalJSON(...) interface.
func (h *SharedFileMap) UnmarshalJSON(b []byte) error {
	if *h == nil {
		*h = make(SharedFileMap)
	}

	compatibleMap := make(map[string][]string, len(*h))

	if err := json.Unmarshal(b, &compatibleMap); err != nil {
		return fmt.Errorf("failed to unmarshal json: %w", err)
	}

	for hash, files := range compatibleMap {
		rawHash, err := FileHashFromString(hash)
		if err != nil {
			return fmt.Errorf("failed to parse hash: %w", err)
		}

		(*h)[rawHash] = files
	}

	return nil
}

// newData returns a new initialized data object.
func newData() *data {
	return &data{
		SharedFiles:     make(map[FileHash][]string),
		SharedFilesLock: &sync.RWMutex{},
		FileCache:       make(map[string]fileCacheEntry),
		FileCacheLock:   &sync.RWMutex{},
	}
}

// TidySharedFiles purges any unnecessary shared file hashes from the SharedFiles map.
func (d *data) TidySharedFiles() {
	shouldRemove := func(hash FileHash, files []string) bool {
		return len(files) < 2
	}

	toDelete := make([]FileHash, 0)

	// Identify all dead files
	d.SharedFilesLock.RLock()

	for hash, files := range d.SharedFiles {
		if !shouldRemove(hash, files) {
			continue
		}

		toDelete = append(toDelete, hash)
	}

	d.SharedFilesLock.RUnlock()

	// Remove the hashes from the map
	for _, hash := range toDelete {
		d.SharedFilesLock.Lock()
		delete(d.SharedFiles, hash)
		d.SharedFilesLock.Unlock()
	}
}

// WriteToPath serializes and writes the data structure to a file
// in the designated path.
func (d *data) WriteToPath(dataPath string) error {
	outFile, err := os.OpenFile(dataPath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o700)
	if err != nil {
		return fmt.Errorf("failed to open file %s: %w", dataPath, err)
	}

	defer outFile.Close()

	if err := json.NewEncoder(outFile).Encode(d); err != nil {
		return fmt.Errorf("failed to encode data as json: %w", err)
	}

	return nil
}

// LoadFromPath opens and deserializes the data structure from the file
// at the designated path.
func (d *data) LoadFromPath(dataPath string) error {
	dataFile, err := os.Open(dataPath)
	if err != nil {
		return fmt.Errorf("failed to open file %s: %w", dataPath, err)
	}

	defer dataFile.Close()

	if err := json.NewDecoder(dataFile).Decode(d); err != nil {
		return fmt.Errorf("failed to decode data as json: %w", err)
	}

	return nil
}

// RegisterSharedFile registers the given file path with the given
// hash.
func (d *data) RegisterSharedFile(hash FileHash, path string) {
	d.FileCacheLock.Lock()
	defer d.FileCacheLock.Unlock()

	if _, ok := d.SharedFiles[hash]; !ok {
		d.SharedFiles[hash] = make([]string, 0, 1)
	}

	// TODO: Make this more efficient
	if slices.Contains(d.SharedFiles[hash], path) {
		return
	}

	d.SharedFiles[hash] = append(d.SharedFiles[hash], path)
}

// MatchesFileInfo returns whether the fs.FileInfo matches this cache entry.
// i.e. If the cache is still valid for the given file.
func (f fileCacheEntry) MatchesFileInfo(fileInfo fs.FileInfo) bool {
	return f.Size == fileInfo.Size() && f.Updated.Equal(fileInfo.ModTime())
}

// Clone returns a new Optimizer with the same values as this optimizer.
func (d *data) Clone() *data {
	return &data{
		SharedFiles:     maps.Clone(d.SharedFiles),
		SharedFilesLock: &sync.RWMutex{},
		FileCache:       maps.Clone(d.FileCache),
		FileCacheLock:   &sync.RWMutex{},
	}
}
