package optimizer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/fixtures"
)

func TestOptimizer_Copy(t *testing.T) {
	tempPath := t.TempDir()
	oldPath := filepath.Join(tempPath, "old")
	newPath := filepath.Join(tempPath, "new")

	fixtures.CreateBasic(t, oldPath)

	o, err := NewOptimizer(oldPath)
	require.NoError(t, err)

	require.NoError(t, o.Optimize())
	RequireBasicFiles(t, oldPath)

	newOptimizer, err := o.Copy(newPath)
	require.NoError(t, err)

	RequireBasicFiles(t, oldPath)
	RequireBasicFiles(t, newPath)

	require.NotEqual(t, newOptimizer.data.FileCache, o.data.FileCache)
	require.NoError(t, o.Verify())
	require.NoError(t, newOptimizer.Verify())
}

func TestOptimizer_CopyToSubdirectory(t *testing.T) {
	targetPath := t.TempDir()
	nested := filepath.Join(targetPath, "inside")

	_, err := NewTestOptimizer(t, targetPath).Copy(nested)
	require.Error(t, err)
	require.NoDirExists(t, nested)
}

func TestOptimizer_CopyWithSymlink(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b")
	require.NoError(t, os.Mkdir(filepath.Join(targetPath, "empty"), 0700))

	if err := os.Symlink("a", filepath.Join(targetPath, "alias")); err != nil {
		t.Skip(err)
	}

	o := NewTestOptimizer(t, targetPath)

	require.NoError(t, o.Optimize())

	newPath := filepath.Join(t.TempDir(), "copy")
	preview := NewTestOptimizer(t, targetPath, WithDryRun())
	_, err := preview.Copy(newPath)
	require.NoError(t, err)

	var paths []string
	for _, change := range preview.Report().Changes {
		paths = append(paths, change.Path)
	}

	require.ElementsMatch(t, []string{"a", "b", "empty", "alias"}, paths)

	copied, err := o.Copy(newPath)
	require.NoError(t, err)
	require.DirExists(t, filepath.Join(newPath, "empty"))

	target, err := os.Readlink(filepath.Join(newPath, "alias"))
	require.NoError(t, err)
	require.Equal(t, "a", target)

	require.NoError(t, copied.Verify())
	require.NoError(t, copied.Restore())
	RequireMutualFileID(t, targetPath, "a", "b")
	RequireDifferentFileIDs(t, newPath, "a", "b")
}

func TestOptimizer_CancelCopy(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b")
	newPath := filepath.Join(t.TempDir(), "new")
	o := CancelAfterFirstFile(t, targetPath)

	_, err := o.Copy(newPath)
	require.ErrorIs(t, err, context.Canceled)
	require.Zero(t, o.Report().Completed)

	entries, err := os.ReadDir(filepath.Dir(newPath))
	require.NoError(t, err)
	require.Empty(t, entries)

	// An existing destination keeps any files copied before cancellation
	require.NoError(t, os.Mkdir(newPath, 0700))

	o = CancelAfterFirstFile(t, targetPath, WithParallelLimit(1))
	_, err = o.Copy(newPath)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 1, o.Report().Completed)
	RequireFileContent(t, filepath.Join(newPath, "a"), "original")
}
