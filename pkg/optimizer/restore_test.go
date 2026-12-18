package optimizer

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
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
	require.FileExists(t, optimizer.GetDataFilePath())

	require.NoError(t, optimizer.Restore())

	require.NoFileExists(t, optimizer.GetDataFilePath())
	RequireDifferentFileIDs(t, targetPath, "bar/blah.txt", "foo/blah.txt")
	RequireFileContent(t, filepath.Join(targetPath, "foo", "blah.txt"), "sdfsdfsdf")
}

func TestOptimizer_RestoreWithMissingReference(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b", "c")
	require.NoError(t, NewTestOptimizer(t, targetPath).Optimize())
	require.NoError(t, os.Remove(filepath.Join(targetPath, "a")))

	require.NoError(t, NewTestOptimizer(t, targetPath).Restore())
	require.NoFileExists(t, filepath.Join(targetPath, "a"))
	RequireDifferentFileIDs(t, targetPath, "b", "c")

	for _, name := range []string{"b", "c"} {
		RequireFileContent(t, filepath.Join(targetPath, name), "original")
	}
}

func TestOptimizer_RestoreWithExistingLinks(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "c", "d")
	require.NoError(t, os.Link(filepath.Join(targetPath, "a"), filepath.Join(targetPath, "b")))

	require.NoError(t, NewTestOptimizer(t, targetPath).Optimize())
	RequireMutualFileID(t, targetPath, "c", "d")

	filtered := NewTestOptimizer(t, targetPath, WithExcludes(regexp.MustCompile("^d$")))

	require.NoError(t, filtered.Optimize())
	require.NoError(t, filtered.Restore())

	RequireMutualFileID(t, targetPath, "a", "b")
	RequireDifferentFileIDs(t, targetPath, "c", "d")
}

func TestOptimizer_RestoreAfterCancellation(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b", "c")
	require.NoError(t, NewTestOptimizer(t, targetPath).Optimize())

	o := CancelAfterFirstFile(t, targetPath, WithParallelLimit(1))

	require.ErrorIs(t, o.Restore(), context.Canceled)
	require.FileExists(t, o.GetDataFilePath())

	require.NoError(t, NewTestOptimizer(t, targetPath).Restore())
	RequireDifferentFileIDs(t, targetPath, "a", "b")
	RequireDifferentFileIDs(t, targetPath, "a", "c")

	for _, name := range []string{"a", "b", "c"} {
		RequireFileContent(t, filepath.Join(targetPath, name), "original")
	}
}

func TestOptimizer_RestoreWithModifiedDataFile(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b")
	require.NoError(t, NewTestOptimizer(t, targetPath).Optimize())

	o := NewTestOptimizer(t, targetPath)

	require.NoError(t, os.WriteFile(o.GetDataFilePath(), []byte("{}"), 0600))
	require.Error(t, o.Restore())
	RequireMutualFileID(t, targetPath, "a", "b")
}
