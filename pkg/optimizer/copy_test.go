package optimizer

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/fixtures"
)

func TestOptimizer_Copy(t *testing.T) {
	validate := func(path string) {
		RequireFileContent(t, filepath.Join(path, "bar", "blah.txt"), []byte("sdfsdfsdf"))
		RequireFileContent(t, filepath.Join(path, "bar", "wowcool"), []byte("wow cool"))
		RequireFileContent(t, filepath.Join(path, "baz", "blah.txt"), []byte("asdasdsdfsdfsdf"))
		RequireFileContent(t, filepath.Join(path, "baz", "hu"), []byte("wow cool"))
		RequireFileContent(t, filepath.Join(path, "foo", "asdfasdf"), []byte("asdnjkasnfjks"))
		RequireFileContent(t, filepath.Join(path, "foo", "blah.txt"), []byte("sdfsdfsdf"))

		RequireMutualFileID(
			t,
			filepath.Join(path, "bar", "blah.txt"),
			filepath.Join(path, "foo", "blah.txt"),
		)

		RequireMutualFileID(
			t,
			filepath.Join(path, "bar", "wowcool"),
			filepath.Join(path, "baz", "hu"),
		)

		RequireFileExists(t, filepath.Join(path, DataFileName))
	}

	tempPath := t.TempDir()
	oldPath := filepath.Join(tempPath, "old")
	newPath := filepath.Join(tempPath, "new")

	fixtures.CreateBasic(t, oldPath)

	o, err := NewOptimizer(oldPath)
	require.NoError(t, err)

	// First, optimize the old directory and validate
	require.NoError(t, o.Optimize())

	validate(oldPath)

	// Second, copy the optimized file to the new directory and validate

	// Evil hack to artificially delay the update timestamp
	time.Sleep(time.Millisecond * 100)

	newOptimizer, err := o.Copy(newPath)
	require.NoError(t, err)

	validate(oldPath)
	validate(newPath)

	require.NotEqual(t, newOptimizer.data.FileCache, o.data.FileCache)
}
