package optimizer

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

const (
	DataFileName = "rfo-data.json"
)

// data is a structure containing the hard link mappings for an
// optimized path.
// This structure is serialized to a
type data struct {
	SharedFiles     SharedFileMap `json:"shared_files"`
	SharedFilesLock *sync.RWMutex `json:"-"`
}

// SharedFileMap represents a mapping between shared file hashes and their corresponding
// file paths.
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
	outFile, err := os.OpenFile(dataPath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o777)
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
