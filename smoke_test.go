package main

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/fixtures"
)

func TestSmoke(t *testing.T) {
	tempPath := t.TempDir()
	targetPath := filepath.Join(tempPath, "old")
	fixtures.CreateBasic(t, targetPath)

	require.NoError(
		t,
		app.Run(
			[]string{
				"redundant-file-optimizer",
				"-l",
				"debug",
				"optimize",
				"-p", "12",
				"-i", ".*foo.*",
				"-i", ".*bar.*",
				"-d", targetPath,
			},
		),
	)

	require.NoError(
		t,
		app.Run(
			[]string{
				"redundant-file-optimizer",
				"-l",
				"debug",
				"restore",
				"-d", targetPath,
			},
		),
	)

	require.NoError(
		t,
		app.Run(
			[]string{
				"redundant-file-optimizer",
				"-l",
				"debug",
				"copy",
				"-i", targetPath,
				"-o", filepath.Join(tempPath, "new"),
			},
		),
	)
}
