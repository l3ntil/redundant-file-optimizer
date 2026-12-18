package fixtures

import (
	"embed"
	"io/fs"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

//go:embed basic
var fixturesFS embed.FS

// CreateBasic copies the embedded test files into the given directory.
func CreateBasic(t *testing.T, targetPath string) {
	t.Helper()

	basic, err := fs.Sub(fixturesFS, "basic")
	require.NoError(t, err)
	require.NoError(t, os.CopyFS(targetPath, basic))
}
