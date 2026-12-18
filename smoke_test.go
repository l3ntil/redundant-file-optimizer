package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/fixtures"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
)

func TestSmoke(t *testing.T) {
	tempPath := t.TempDir()
	targetPath := filepath.Join(tempPath, "old")
	newPath := filepath.Join(tempPath, "new")

	fixtures.CreateBasic(t, targetPath)

	var output bytes.Buffer
	original := app.Writer
	app.Writer = &output

	t.Cleanup(func() {
		app.Writer = original
	})

	run := func(args ...string) optimizer.Report {
		t.Helper()

		output.Reset()

		args = append([]string{app.Name}, args...)
		require.NoError(t, app.Run(t.Context(), append(args, "--json")))

		var report optimizer.Report
		require.NoError(t, json.Unmarshal(output.Bytes(), &report))

		return report
	}

	preview := run(
		"optimize",
		"-d", targetPath,
		"--dry-run",
		"-i", "^fo{2,3}",
		"-i", "^bar",
		"-p", "12",
	)

	require.Equal(t, 1, preview.Planned)
	require.NoFileExists(t, filepath.Join(targetPath, optimizer.DataFileName))

	result := run("optimize", "-d", targetPath, "-e", "^ba{1,2}z", "--full-sync")
	require.Equal(t, 1, result.Completed)
	require.Equal(t, 2, result.Skipped)

	run("cp", "-i", targetPath, "-o", newPath)
	require.Equal(t, 1, run("verify", "-d", newPath).Linked)
	require.Equal(t, 1, run("restore", "-d", targetPath).Completed)

	require.NoFileExists(t, filepath.Join(targetPath, optimizer.DataFileName))
	require.FileExists(t, filepath.Join(newPath, optimizer.DataFileName))

	data, err := os.ReadFile(filepath.Join(newPath, "foo", "blah.txt"))
	require.NoError(t, err)
	require.Equal(t, "sdfsdfsdf", string(data))
}

func TestExitStatus(t *testing.T) {
	targetPath := t.TempDir()

	writer, errWriter := app.Writer, app.ErrWriter
	app.Writer = io.Discard
	app.ErrWriter = io.Discard

	t.Cleanup(func() {
		app.Writer = writer
		app.ErrWriter = errWriter
	})

	run := func(args ...string) int {
		return runCLI(t.Context(), append([]string{app.Name}, args...))
	}

	require.Equal(t, 2, run("optimzie"))
	require.Equal(t, 2, run("optimize"))
	require.Equal(t, 2, run("cp", "-i", targetPath))

	require.Equal(t, 2, run("optimize", "-d", targetPath, "-p", "0"))
	require.Equal(t, 2, run("optimize", "-d", targetPath, "-e", "["))
	require.Equal(t, 2, run("optimize", "-d", targetPath, "--min-size", "-1"))
	require.Equal(t, 2, run("optimize", "-d", targetPath, "--bad"))
	require.Equal(t, 2, run("optimize", "-d", targetPath, "extra"))

	require.NoFileExists(t, filepath.Join(targetPath, optimizer.DataFileName))
	require.Equal(t, 1, run("verify", "-d", filepath.Join(targetPath, "missing")))

	fixtures.CreateBasic(t, targetPath)
	require.Equal(t, 0, run("optimize", "-d", targetPath))
	require.NoError(t, os.Remove(filepath.Join(targetPath, "foo", "blah.txt")))
	require.Equal(t, 3, run("verify", "-d", targetPath))
}
