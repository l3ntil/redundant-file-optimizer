package optimizer

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer/fixtures"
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
