package optimizer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/fixtures"
)

// NewTestOptimizer returns a new Optimizer initialized with the given options.
func NewTestOptimizer(t *testing.T, targetPath string, options ...Option) *Optimizer {
	t.Helper()

	o, err := NewOptimizer(targetPath, options...)
	require.NoError(t, err)

	return o
}

// CancelAfterFirstFile returns an Optimizer that cancels the operation after the first file.
func CancelAfterFirstFile(t *testing.T, targetPath string, options ...Option) *Optimizer {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	options = append(options, WithContext(ctx), WithProgress(func(int, int) {
		cancel()
	}))

	return NewTestOptimizer(t, targetPath, options...)
}

// CreateDuplicateFiles creates a temporary directory containing identical files with the given names.
func CreateDuplicateFiles(t *testing.T, names ...string) string {
	t.Helper()

	targetPath := t.TempDir()

	for _, name := range names {
		require.NoError(t, os.WriteFile(filepath.Join(targetPath, name), []byte("original"), 0600))
	}

	return targetPath
}

// GetFileInfo returns the file info for the given path.
func GetFileInfo(t *testing.T, path string) os.FileInfo {
	t.Helper()

	info, err := os.Stat(path)
	require.NoError(t, err)

	return info
}

// RequireMutualFileID requires that both paths refer to the same file.
func RequireMutualFileID(t *testing.T, targetPath, firstPath, secondPath string) {
	t.Helper()

	first := GetFileInfo(t, filepath.Join(targetPath, firstPath))
	second := GetFileInfo(t, filepath.Join(targetPath, secondPath))

	require.True(t, os.SameFile(first, second), "%s and %s are not linked", firstPath, secondPath)
}

// RequireDifferentFileIDs requires that the given paths refer to different files.
func RequireDifferentFileIDs(t *testing.T, targetPath, firstPath, secondPath string) {
	t.Helper()

	first := GetFileInfo(t, filepath.Join(targetPath, firstPath))
	second := GetFileInfo(t, filepath.Join(targetPath, secondPath))

	require.False(t, os.SameFile(first, second), "%s and %s are linked", firstPath, secondPath)
}

// RequireFileContent requires that the file at the given path contains the given contents.
func RequireFileContent(t *testing.T, path, expectedContent string) {
	t.Helper()

	content, err := os.ReadFile(path)
	require.NoError(t, err)

	require.Equal(t, expectedContent, string(content), path)
}

// CreateBasicDirectory returns a temporary directory populated with the basic test files.
func CreateBasicDirectory(t *testing.T) string {
	t.Helper()

	targetPath := t.TempDir()
	fixtures.CreateBasic(t, targetPath)

	return targetPath
}

// RequireBasicFiles validates the file contents and hard links in the optimized test directory.
func RequireBasicFiles(t *testing.T, targetPath string) {
	t.Helper()

	RequireFileContent(t, filepath.Join(targetPath, "bar", "blah.txt"), "sdfsdfsdf")
	RequireFileContent(t, filepath.Join(targetPath, "bar", "wowcool"), "wow cool")

	RequireFileContent(t, filepath.Join(targetPath, "baz", "blah.txt"), "asdasdsdfsdfsdf")
	RequireFileContent(t, filepath.Join(targetPath, "baz", "hu"), "wow cool")

	RequireFileContent(t, filepath.Join(targetPath, "foo", "asdfasdf"), "asdnjkasnfjks")
	RequireFileContent(t, filepath.Join(targetPath, "foo", "blah.txt"), "sdfsdfsdf")

	RequireMutualFileID(t, targetPath, "bar/blah.txt", "foo/blah.txt")
	RequireMutualFileID(t, targetPath, "bar/wowcool", "baz/hu")
	require.FileExists(t, filepath.Join(targetPath, DataFileName))
}
