package optimizer

import (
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
