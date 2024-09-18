package optimizer

import (
	"path/filepath"
	"testing"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/fixtures"

	"github.com/stretchr/testify/require"
)

func TestOptimizer_Restore(t *testing.T) {
	targetPath := t.TempDir()
	fixtures.CreateBasic(t, targetPath)

	optimizer, err := NewOptimizer(targetPath)
	require.NoError(t, err)

	require.NoError(t, optimizer.Optimize())

	RequireFileExists(t, optimizer.GetDataFilePath())

	require.NoError(t, optimizer.Restore())

	RequireFileContent(t, filepath.Join(targetPath, "foo", "blah.txt"), []byte("sdfsdfsdf"))

	RequireFileNotExists(t, optimizer.GetDataFilePath())
}
