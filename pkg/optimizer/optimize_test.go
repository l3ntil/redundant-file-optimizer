package optimizer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// RequireSharedFiles validates the paths associated with the given file contents.
func RequireSharedFiles(t *testing.T, o *Optimizer, content, firstPath, secondPath string) {
	t.Helper()

	hash := sha256.Sum256([]byte(content))
	paths := []string{filepath.FromSlash(firstPath), filepath.FromSlash(secondPath)}

	require.ElementsMatch(t, paths, o.data.SharedFiles[hash])
}

func TestOptimizer_Optimize(t *testing.T) {
	targetPath := CreateBasicDirectory(t)
	o := NewTestOptimizer(t, targetPath)

	// Running the optimizer a second time should produce the same results
	for range 2 {
		require.NoError(t, o.Optimize())

		RequireBasicFiles(t, targetPath)

		require.Len(t, o.data.SharedFiles, 2)
		RequireSharedFiles(t, o, "wow cool", "bar/wowcool", "baz/hu")
		RequireSharedFiles(t, o, "sdfsdfsdf", "bar/blah.txt", "foo/blah.txt")
	}
}

func TestOptimizer_OptimizeWithIncludes(t *testing.T) {
	include := WithIncludes(regexp.MustCompile("^bar"), regexp.MustCompile("^baz"))
	o := NewTestOptimizer(t, CreateBasicDirectory(t), include)

	require.NoError(t, o.Optimize())
	require.Len(t, o.data.SharedFiles, 1)
	RequireSharedFiles(t, o, "wow cool", "bar/wowcool", "baz/hu")
}

func TestOptimizer_OptimizeWithExcludes(t *testing.T) {
	o := NewTestOptimizer(t, CreateBasicDirectory(t), WithExcludes(regexp.MustCompile("^baz")))

	require.NoError(t, o.Optimize())
	require.Len(t, o.data.SharedFiles, 1)
	RequireSharedFiles(t, o, "sdfsdfsdf", "bar/blah.txt", "foo/blah.txt")
}

func TestOptimizer_Cache(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b", "c")
	require.NoError(t, os.WriteFile(filepath.Join(targetPath, "unique"), []byte("unique size"), 0600))

	o := NewTestOptimizer(t, targetPath)

	require.NoError(t, o.Optimize())
	require.Equal(t, 3, o.Report().Hashed)

	first := o.data.FileCache["a"]
	require.Equal(t, fmt.Sprintf("%x", sha256.Sum256([]byte("original"))), first.Hash)
	require.Equal(t, int64(8), first.Size)
	require.NotZero(t, first.Updated)

	// Reusing the cache shouldn't modify the data file
	stamp := time.Unix(1234567890, 0)
	require.NoError(t, os.Chtimes(o.GetDataFilePath(), stamp, stamp))

	require.NoError(t, o.Optimize())
	require.Equal(t, 1, o.Report().Hits)
	require.Zero(t, o.Report().Hashed)
	require.Equal(t, first, o.data.FileCache["a"])

	info := GetFileInfo(t, o.GetDataFilePath())
	require.True(t, info.ModTime().Equal(stamp))

	require.NoError(t, o.Verify())
	require.Equal(t, 1, o.Report().Hashed)

	require.NoError(t, os.WriteFile(filepath.Join(targetPath, "a"), []byte("changed"), 0600))
	require.NoError(t, o.Optimize())

	updated := o.data.FileCache["a"]
	require.Equal(t, fmt.Sprintf("%x", sha256.Sum256([]byte("changed"))), updated.Hash)
	require.Equal(t, int64(7), updated.Size)
}

func TestOptimizer_CacheTimeZones(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a")
	f := file{info: GetFileInfo(t, filepath.Join(targetPath, "a"))}
	scanned := newData()
	scanned.FileCache["a"] = f.cache()

	for _, zone := range []*time.Location{time.UTC, time.FixedZone("UTC+5", 5*60*60)} {
		saved := scanned.Clone()
		entry := saved.FileCache["a"]
		entry.Updated = entry.Updated.In(zone)
		saved.FileCache["a"] = entry

		raw, err := json.Marshal(saved)
		require.NoError(t, err)
		loaded, err := decodeData(raw)
		require.NoError(t, err)
		require.True(t, loaded.matches(scanned), "cache timestamp in %s", zone)
	}
}

func TestOptimizer_OptimizeWithStaleCache(t *testing.T) {
	targetPath := t.TempDir()
	path := filepath.Join(targetPath, "b")
	original := bytes.Repeat([]byte("original"), 512)
	modified := bytes.Repeat([]byte("modified"), 512)

	require.NoError(t, os.WriteFile(filepath.Join(targetPath, "a"), original, 0600))
	require.NoError(t, os.WriteFile(path, modified, 0600))
	require.NoError(t, os.WriteFile(filepath.Join(targetPath, "c"), bytes.Repeat([]byte("c"), len(original)), 0600))

	o := NewTestOptimizer(t, targetPath)

	require.NoError(t, o.Optimize())

	// Give two different files the same cached hash
	cached := o.data.FileCache["b"]
	cached.Hash = o.data.FileCache["a"].Hash
	o.data.FileCache["b"] = cached

	root, err := os.OpenRoot(targetPath)
	require.NoError(t, err)

	defer root.Close()

	require.NoError(t, o.data.save(root, true))

	require.NoError(t, o.Optimize())
	require.Equal(t, 3, o.Report().Hits)
	RequireDifferentFileIDs(t, targetPath, "a", "b")
	RequireFileContent(t, path, string(modified))
}

func TestOptimizer_OptimizeLargeFiles(t *testing.T) {
	targetPath := t.TempDir()
	content := bytes.Repeat([]byte("a"), 128*1024)

	write := func(name string, data []byte) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(targetPath, name), data, 0600))
	}

	write("a", content)
	write("b", content)
	write("c", append(content, 'a'))
	write("d", append(content, 'b'))

	o := NewTestOptimizer(t, targetPath)

	require.NoError(t, o.Optimize())
	require.Equal(t, 1, o.Report().Hashed)
	RequireMutualFileID(t, targetPath, "a", "b")
	RequireDifferentFileIDs(t, targetPath, "c", "d")
	require.NoError(t, o.Verify())

	write("e", append(content, 'a'))
	write("f", bytes.Repeat([]byte("b"), len(content)+1))

	require.NoError(t, o.Optimize())
	RequireMutualFileID(t, targetPath, "c", "e")
	RequireDifferentFileIDs(t, targetPath, "c", "d")
	RequireDifferentFileIDs(t, targetPath, "c", "f")
	require.NoError(t, o.Verify())
}

func TestOptimizer_CacheWithDistinctFiles(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "x", "y")
	require.NoError(t, os.WriteFile(filepath.Join(targetPath, "x"), []byte("modified"), 0600))

	for _, name := range []string{"a", "b", "c"} {
		require.NoError(t, os.WriteFile(filepath.Join(targetPath, name+".txt"), []byte(name), 0600))

		content := bytes.Repeat([]byte(name), 64*1024)
		require.NoError(t, os.WriteFile(filepath.Join(targetPath, name), content, 0600))
	}

	require.NoError(t, NewTestOptimizer(t, targetPath).Optimize())

	o := NewTestOptimizer(t, targetPath)

	require.NoError(t, o.Optimize())
	require.Equal(t, 8, o.Report().Hits)

	uncached := NewTestOptimizer(t, targetPath, WithCacheDisabled(), WithDryRun())

	require.NoError(t, uncached.Optimize())
	require.Zero(t, uncached.Report().Hits)

	path := filepath.Join(targetPath, "b")
	info := GetFileInfo(t, path)

	require.NoError(t, os.WriteFile(path, bytes.Repeat([]byte("a"), 64*1024), 0600))
	require.NoError(t, os.Chtimes(path, info.ModTime(), info.ModTime()))

	require.NoError(t, o.Optimize())
	require.Zero(t, o.Report().Hits)
	RequireMutualFileID(t, targetPath, "a", "b")
	RequireDifferentFileIDs(t, targetPath, "a", "c")
	require.NoError(t, o.Verify())
}

func TestOptimizer_OptimizeAfterCancellation(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b", "c")
	o := CancelAfterFirstFile(t, targetPath)

	require.ErrorIs(t, o.Optimize(), context.Canceled)

	RequireMutualFileID(t, targetPath, "a", "b")
	RequireDifferentFileIDs(t, targetPath, "a", "c")

	retry := NewTestOptimizer(t, targetPath)

	require.ErrorIs(t, retry.Verify(), ErrVerification)
	require.NoError(t, retry.Optimize())
	require.NoError(t, retry.Verify())
	RequireMutualFileID(t, targetPath, "a", "c")

	require.NoError(t, retry.Restore())
	RequireDifferentFileIDs(t, targetPath, "a", "c")
}

func TestOptimizer_OptimizeInParallel(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b", "c", "d", "e", "f")
	for _, name := range []string{"b", "d", "f"} {
		require.NoError(t, os.WriteFile(filepath.Join(targetPath, name), []byte("separate"), 0600))
	}

	var progress []int
	o := NewTestOptimizer(t, targetPath, WithParallelLimit(2), WithProgress(func(done, total int) {
		progress = append(progress, done)
	}))

	require.NoError(t, o.Optimize())
	require.Equal(t, []int{1, 2, 3, 4}, progress)
	RequireMutualFileID(t, targetPath, "a", "e")
	RequireMutualFileID(t, targetPath, "b", "f")
	RequireDifferentFileIDs(t, targetPath, "a", "b")
	require.NoError(t, o.Verify())
}

func TestOptimizer_OptimizeAfterSyncFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not sync directories")
	}

	targetPath := t.TempDir()
	parent := filepath.Join(targetPath, "files")
	require.NoError(t, os.Mkdir(parent, 0700))

	for _, name := range []string{"a", "b", "c"} {
		require.NoError(t, os.WriteFile(filepath.Join(parent, name), []byte("original"), 0600))
	}

	var moveErr error
	o := NewTestOptimizer(t, targetPath, WithProgress(func(done, total int) {
		if done == total {
			moveErr = os.Rename(parent, parent+".moved")
		}
	}))

	require.ErrorIs(t, o.Optimize(), os.ErrNotExist)
	require.NoError(t, moveErr)
	require.NoError(t, os.Rename(parent+".moved", parent))

	retry := NewTestOptimizer(t, targetPath)

	require.ErrorIs(t, retry.Verify(), ErrVerification)
	require.NoError(t, retry.Optimize())
	require.Zero(t, retry.Report().Planned)
	require.NoError(t, retry.Verify())
}

func TestOptimizer_OptimizeWithModifiedFile(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b", "c")
	filePath := filepath.Join(targetPath, "c")
	modified := GetFileInfo(t, filePath).ModTime()

	// Change the remaining file without changing its size or modification time
	var writeErr error
	o := NewTestOptimizer(t, targetPath, WithProgress(func(done, total int) {
		if done != 1 {
			return
		}

		writeErr = os.WriteFile(filePath, []byte("modified"), 0600)
		if writeErr == nil {
			writeErr = os.Chtimes(filePath, modified, modified)
		}
	}))

	require.Error(t, o.Optimize())
	require.NoError(t, writeErr)
	RequireFileContent(t, filePath, "modified")

	require.NoError(t, NewTestOptimizer(t, targetPath).Restore())
	RequireFileContent(t, filePath, "modified")
}

func TestOptimizer_OptimizeWithDifferentPermissions(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b")
	path := filepath.Join(targetPath, "a")
	require.NoError(t, os.Chmod(path, 0400))

	t.Cleanup(func() {
		os.Chmod(path, 0600)
	})

	require.NoError(t, NewTestOptimizer(t, targetPath).Optimize())
	RequireDifferentFileIDs(t, targetPath, "a", "b")
}

func BenchmarkOptimizer_Candidates(b *testing.B) {
	for _, count := range []int{1024, 16384} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			info, err := os.Stat(b.TempDir())
			require.NoError(b, err)

			files := make([]*file, count)
			for i := range files {
				files[i] = &file{info: info}
			}

			input := &tree{files: files}
			o := &Optimizer{}

			b.ReportAllocs()

			for b.Loop() {
				o.candidates(input, nil)
			}
		})
	}
}
