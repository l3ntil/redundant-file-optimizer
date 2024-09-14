package optimizer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
)

const (
	// SharedPathSegmentCount is the number of segments to use when creating a shared path.
	SharedPathSegmentCount = 4

	// SharedPathSegmentLength is the length of each path segment to use when creating a shared path.
	SharedPathSegmentLength = 2
)

// FileHash represents the hash of a single file.
type FileHash [sha256.Size]byte

// GetSharedFilePath returns the shared path for this file hash.
func (h FileHash) GetSharedFilePath() string {
	result := make([]string, SharedPathSegmentCount)

	hashString := h.String()
	segmentLength := len(hashString) / SharedPathSegmentCount

	// This is necessary to better support filesystems with small directory
	// file limits (e.g FAT32).
	for i := 0; i < SharedPathSegmentCount; i++ {
		startIndex := i * segmentLength
		result[i] = hashString[startIndex : startIndex+SharedPathSegmentLength]
	}

	return filepath.Join(filepath.Join(result...), h.String())
}

// String returns the ASCII representation of this hash.
func (h FileHash) String() string {
	return fmt.Sprintf("%x", h[:])
}

// FileHashFromString returns the FileHash for a given string.
func FileHashFromString(hash string) (FileHash, error) {
	if len(hash) != sha256.Size*2 {
		return FileHash{}, fmt.Errorf("shared file name %s is not a valid sha256 hash", hash)
	}

	result, err := hex.DecodeString(hash)
	if err != nil {
		return FileHash{}, fmt.Errorf("failed to decode hash: %w", err)
	}

	return FileHash(result), nil
}
