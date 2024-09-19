package optimizer

import (
	"errors"
	"os"
	"testing"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer/sysfile"

	"github.com/stretchr/testify/require"
)

// RequireFileContent requires that the file at the given path contains the given contents.
func RequireFileContent(t *testing.T, path string, expectedContent []byte) {
	file, err := os.Open(path)
	require.NoError(t, err)

	defer file.Close()

	content, err := os.ReadFile(path)
	require.NoError(t, err)

	require.Equal(t, expectedContent, content)
}

// RequireFileExists requires that the file at the given path exist
func RequireFileExists(t *testing.T, path string) {
	_, err := os.Stat(path)
	require.Falsef(t, errors.Is(err, os.ErrNotExist), "file %s does not exist", path)
}

// RequireFileNotExists requires that the file at the given path doesn't exist.
func RequireFileNotExists(t *testing.T, path string) {
	_, err := os.Stat(path)
	require.Truef(t, errors.Is(err, os.ErrNotExist), "file %s exists", path)
}

// RequireMutualFileID requires that all files at the given paths share the same
// underlying file object.
func RequireMutualFileID(t *testing.T, files ...string) {
	var uniqueID *sysfile.UniqueID

	for _, file := range files {
		fileUniqueID, err := sysfile.GetUniqueID(file)
		require.NoError(t, err)

		if uniqueID == nil {
			uniqueID = &fileUniqueID
		}

		require.Equal(t, *uniqueID, fileUniqueID)
	}
}
