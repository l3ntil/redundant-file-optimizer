package fixtures

import (
	"embed"
	_ "embed"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

//go:embed all:**
var fixturesFS embed.FS

func CreateBasic(t *testing.T, targetPath string) {
	createTempDirFromFixtures(t, "basic", targetPath)
}

func CreateBasicModified(t *testing.T, targetPath string) {
	createTempDirFromFixtures(t, "basic_modified", targetPath)
}

// createTempDirFromFixtures replicates the fixtures directory with the given relative path to a new
// TempDir on the host.
func createTempDirFromFixtures(t *testing.T, path, targetPath string) {
	replicateEmbeddedPath(t, targetPath, path, path)
}

// replicateEmbeddedPath replicates the embedded path to the host filesystem's target path
// at the given path.
func replicateEmbeddedPath(t *testing.T, targetPathRoot string, fixturesPathRoot string, path string) {
	children, err := fixturesFS.ReadDir(path)
	require.NoError(t, err)

	for _, entry := range children {
		entryPath := path + "/" + entry.Name()
		entryPathTarget := targetPathRoot + "/" + strings.TrimPrefix(entryPath, fixturesPathRoot)

		if entry.IsDir() {
			require.NoError(t, os.MkdirAll(entryPathTarget, 0o777))
			replicateEmbeddedPath(t, targetPathRoot, fixturesPathRoot, entryPath)
			continue
		}

		oldFile, err := fixturesFS.Open(entryPath)
		require.NoError(t, err)

		newFile, err := os.Create(entryPathTarget)
		require.NoError(t, err)

		_, err = io.Copy(newFile, oldFile)
		require.NoError(t, err)

		oldFile.Close()
		newFile.Close()
	}
}
