package optimizer

import (
	"errors"
	"os"
	"testing"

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
