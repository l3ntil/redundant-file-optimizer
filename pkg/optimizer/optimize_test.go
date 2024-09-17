package optimizer

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer/fixtures"
)

func TestOptimizer_Optimize(t *testing.T) {
	targetPath := t.TempDir()

	fixtures.CreateBasic(t, targetPath)

	optimizer, err := NewOptimizer(targetPath)
	require.NoError(t, err)

	require.NoError(t, optimizer.Optimize())

	// Validate that data is populated correctly
	hash1, err := FileHashFromString(
		"e48196ff3e564bc8446c751412b0a3995a2d12fcf0f09a507ec1172efd5b01af",
	)
	require.NoError(t, err)

	hash2, err := FileHashFromString(
		"ed2456914e48c1e17b7bd922177291ef8b7f553edf1b1f66b6fc1a076524b22f",
	)
	require.NoError(t, err)

	expectedSharedFiles := SharedFileMap{
		hash1: []string{
			filepath.Join("baz", "hu"),
			filepath.Join("bar", "wowcool"),
		},
		hash2: []string{
			filepath.Join("foo", "blah.txt"),
			filepath.Join("bar", "blah.txt"),
		},
	}

	require.Len(t, optimizer.data.SharedFiles, 2)
	require.ElementsMatch(t, optimizer.data.SharedFiles[hash1], expectedSharedFiles[hash1])
	require.ElementsMatch(t, optimizer.data.SharedFiles[hash2], expectedSharedFiles[hash2])

	RequireFileContent(t, filepath.Join(targetPath, "bar", "blah.txt"), []byte("sdfsdfsdf"))
	RequireFileContent(t, filepath.Join(targetPath, "bar", "wowcool"), []byte("wow cool"))

	RequireFileContent(t, filepath.Join(targetPath, "baz", "blah.txt"), []byte("asdasdsdfsdfsdf"))
	RequireFileContent(t, filepath.Join(targetPath, "baz", "hu"), []byte("wow cool"))

	RequireFileContent(t, filepath.Join(targetPath, "foo", "asdfasdf"), []byte("asdnjkasnfjks"))
	RequireFileContent(t, filepath.Join(targetPath, "foo", "blah.txt"), []byte("sdfsdfsdf"))
}

func TestOptimizer_Idempotent(t *testing.T) {
	targetPath := t.TempDir()

	fixtures.CreateBasic(t, targetPath)

	optimizer, err := NewOptimizer(targetPath)
	require.NoError(t, err)

	require.NoError(t, optimizer.Optimize())
	require.NoError(t, optimizer.Optimize())

	// Validate that data is populated correctly
	hash1, err := FileHashFromString(
		"e48196ff3e564bc8446c751412b0a3995a2d12fcf0f09a507ec1172efd5b01af",
	)
	require.NoError(t, err)

	hash2, err := FileHashFromString(
		"ed2456914e48c1e17b7bd922177291ef8b7f553edf1b1f66b6fc1a076524b22f",
	)
	require.NoError(t, err)

	expectedSharedFiles := SharedFileMap{
		hash1: []string{
			filepath.Join("baz", "hu"),
			filepath.Join("bar", "wowcool"),
		},
		hash2: []string{
			filepath.Join("foo", "blah.txt"),
			filepath.Join("bar", "blah.txt"),
		},
	}

	require.Len(t, optimizer.data.SharedFiles, 2)
	require.ElementsMatch(t, optimizer.data.SharedFiles[hash1], expectedSharedFiles[hash1])
	require.ElementsMatch(t, optimizer.data.SharedFiles[hash2], expectedSharedFiles[hash2])

	RequireFileContent(t, filepath.Join(targetPath, "bar", "blah.txt"), []byte("sdfsdfsdf"))
	RequireFileContent(t, filepath.Join(targetPath, "bar", "wowcool"), []byte("wow cool"))

	RequireFileContent(t, filepath.Join(targetPath, "baz", "blah.txt"), []byte("asdasdsdfsdfsdf"))
	RequireFileContent(t, filepath.Join(targetPath, "baz", "hu"), []byte("wow cool"))

	RequireFileContent(t, filepath.Join(targetPath, "foo", "asdfasdf"), []byte("asdnjkasnfjks"))
	RequireFileContent(t, filepath.Join(targetPath, "foo", "blah.txt"), []byte("sdfsdfsdf"))
}

func TestOptimizer_OptimizeWithIncludes(t *testing.T) {
	targetPath := t.TempDir()

	fixtures.CreateBasic(t, targetPath)

	optimizer, err := NewOptimizer(
		targetPath,
		WithIncludes(
			regexp.MustCompile("^bar"),
			regexp.MustCompile("^baz"),
		),
	)
	require.NoError(t, err)

	require.NoError(t, optimizer.Optimize())

	// Validate that data is populated correctly
	hash, err := FileHashFromString(
		"e48196ff3e564bc8446c751412b0a3995a2d12fcf0f09a507ec1172efd5b01af",
	)
	require.NoError(t, err)

	expectedSharedFiles := SharedFileMap{
		hash: []string{
			filepath.Join("baz", "hu"),
			filepath.Join("bar", "wowcool"),
		},
	}

	require.Len(t, optimizer.data.SharedFiles, 1)
	require.ElementsMatch(t, optimizer.data.SharedFiles[hash], expectedSharedFiles[hash])
}

func TestOptimizer_OptimizeWithExcludes(t *testing.T) {
	targetPath := t.TempDir()

	fixtures.CreateBasic(t, targetPath)
	optimizer, err := NewOptimizer(
		targetPath,
		WithExcludes(
			regexp.MustCompile("^baz"),
		),
	)
	require.NoError(t, err)

	require.NoError(t, optimizer.Optimize())

	// Validate that data is populated correctly
	hash, err := FileHashFromString(
		"ed2456914e48c1e17b7bd922177291ef8b7f553edf1b1f66b6fc1a076524b22f",
	)
	require.NoError(t, err)

	expectedSharedFiles := SharedFileMap{
		hash: []string{
			filepath.Join("foo", "blah.txt"),
			filepath.Join("bar", "blah.txt"),
		},
	}

	require.Len(t, optimizer.data.SharedFiles, 1)
	require.ElementsMatch(t, optimizer.data.SharedFiles[hash], expectedSharedFiles[hash])
}

func TestOptimizer_Cache(t *testing.T) {
	targetPath := t.TempDir()
	targetFilePathRel := filepath.Join("bar", "blah.txt")

	fixtures.CreateBasic(t, targetPath)
	optimizer, err := NewOptimizer(
		targetPath,
	)
	require.NoError(t, err)

	require.NoError(t, optimizer.Optimize())

	// Ensure the file was cached
	cacheUpdated := optimizer.data.FileCache[targetFilePathRel].Updated
	require.NotEmpty(t, cacheUpdated)
	require.Equal(
		t,
		"ed2456914e48c1e17b7bd922177291ef8b7f553edf1b1f66b6fc1a076524b22f",
		optimizer.data.FileCache[filepath.Join("bar", "blah.txt")].Hash,
	)

	require.NoError(t, optimizer.Optimize())

	// Ensure the file cache was unchanged (and by extension used)
	require.Equal(t, cacheUpdated, optimizer.data.FileCache[targetFilePathRel].Updated)
	require.Equal(
		t,
		"ed2456914e48c1e17b7bd922177291ef8b7f553edf1b1f66b6fc1a076524b22f",
		optimizer.data.FileCache[filepath.Join("bar", "blah.txt")].Hash,
	)

	// Wait and update the file

	// Evil hack to artificially delay the Updated timestamp
	time.Sleep(time.Millisecond)

	f, err := os.OpenFile(filepath.Join(targetPath, targetFilePathRel), os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o777)
	require.NoError(t, err)

	_, err = f.WriteString("foobar")
	require.NoError(t, err)
	require.NoError(t, f.Close())

	require.NoError(t, optimizer.Optimize())

	// Ensure the file cache was updated
	require.NotEqual(t, cacheUpdated, optimizer.data.FileCache[targetFilePathRel].Updated)
	require.Equal(
		t,
		"225eadbdc45d0de502c53b081cc9393fd560b48f196906eb10981bd033c5ca6c",
		optimizer.data.FileCache[filepath.Join("bar", "blah.txt")].Hash,
	)
}
