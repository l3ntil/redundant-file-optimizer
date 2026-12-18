package optimizer

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOptimizer_ReplacedFile(t *testing.T) {
	create := func(options ...Option) *Optimizer {
		t.Helper()

		targetPath := CreateDuplicateFiles(t, "a", "b")
		require.NoError(t, NewTestOptimizer(t, targetPath).Optimize())

		// Replace one of the hard links with a different file
		tempPath := filepath.Join(targetPath, "save")
		require.NoError(t, os.WriteFile(tempPath, []byte("new text"), 0600))
		require.NoError(t, os.Rename(tempPath, filepath.Join(targetPath, "b")))

		o := NewTestOptimizer(t, targetPath, options...)
		require.ErrorIs(t, o.Verify(), ErrVerification)

		return o
	}

	validate := func(targetPath string) {
		t.Helper()

		RequireFileContent(t, filepath.Join(targetPath, "a"), "original")
		RequireFileContent(t, filepath.Join(targetPath, "b"), "new text")
	}

	o := create()
	require.NoError(t, o.Optimize())
	validate(o.targetPath)

	o = create(WithCacheDisabled())
	require.NoError(t, o.Optimize())
	validate(o.targetPath)

	o = create()
	require.NoError(t, o.Restore())
	validate(o.targetPath)

	o = create()
	newOptimizer, err := o.Copy(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, newOptimizer.Verify())

	validate(o.targetPath)
	validate(newOptimizer.targetPath)
}

func TestOptimizer_DryRun(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b")
	preview := NewTestOptimizer(t, targetPath, WithDryRun())

	require.NoError(t, preview.Optimize())
	require.Equal(t, 1, preview.Report().Planned)
	RequireDifferentFileIDs(t, targetPath, "a", "b")
	require.NoFileExists(t, preview.GetDataFilePath())

	require.NoError(t, NewTestOptimizer(t, targetPath).Optimize())

	require.NoError(t, preview.Restore())
	RequireMutualFileID(t, targetPath, "a", "b")
	require.Equal(t, int64(8), preview.Report().Bytes)

	newPath := filepath.Join(t.TempDir(), "copy")
	_, err := preview.Copy(newPath)
	require.NoError(t, err)
	require.NoDirExists(t, newPath)
}

func TestOptimizer_LockedDirectory(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b")
	root, err := os.OpenRoot(targetPath)
	require.NoError(t, err)

	defer root.Close()

	unlock, err := lockRoot(root)
	require.NoError(t, err)

	defer unlock()

	o := NewTestOptimizer(t, targetPath)

	require.Error(t, o.Optimize())
	RequireDifferentFileIDs(t, targetPath, "a", "b")
}

var legacyData = fmt.Sprintf(`{"shared_files":{"%x":["a","b"]},"file_cache":{}}`, sha256.Sum256([]byte("original")))

func TestOptimizer_LegacyDataFile(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a")
	require.NoError(t, os.Link(filepath.Join(targetPath, "a"), filepath.Join(targetPath, "b")))

	require.NoError(t, os.WriteFile(filepath.Join(targetPath, DataFileName), []byte(legacyData), 0600))

	o := NewTestOptimizer(t, targetPath)

	require.NoError(t, o.Verify())
	require.NotEmpty(t, o.Report().Warnings)
	require.NoError(t, o.Optimize())
	require.NoError(t, NewTestOptimizer(t, targetPath).Restore())
	RequireDifferentFileIDs(t, targetPath, "a", "b")
}

func TestNewOptimizer_InvalidDataFile(t *testing.T) {
	for _, raw := range []string{
		"{}",
		"null",
		`{"version":99}`,
		`{"shared_files":{},"file_cache":{"../outside":{}}}`,
	} {
		targetPath := t.TempDir()
		path := filepath.Join(targetPath, DataFileName)
		require.NoError(t, os.WriteFile(path, []byte(raw), 0600))

		_, err := NewOptimizer(targetPath)
		require.Error(t, err)
		RequireFileContent(t, path, raw)
	}
}

func TestNewOptimizer_SymlinkedDataFile(t *testing.T) {
	targetPath := CreateDuplicateFiles(t, "a", "b")
	other := filepath.Join(t.TempDir(), "data")
	require.NoError(t, os.WriteFile(other, []byte("untouched"), 0600))

	if err := os.Symlink(other, filepath.Join(targetPath, DataFileName)); err != nil {
		t.Skip(err)
	}

	_, err := NewOptimizer(targetPath)
	require.Error(t, err)
	RequireFileContent(t, other, "untouched")
}

func FuzzManifest(f *testing.F) {
	f.Add([]byte(`{"shared_files":{},"file_cache":{}}`))
	f.Add([]byte(`{"shared_files":null}`))
	f.Add([]byte(legacyData))

	f.Fuzz(func(t *testing.T, raw []byte) {
		d, err := decodeData(raw)
		if err != nil {
			return
		}

		for _, paths := range d.SharedFiles {
			for _, path := range paths {
				require.True(t, filepath.IsLocal(path), "non-local path %q", path)
			}
		}
	})
}
