package main

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/fixtures"
)

func TestSmoke(t *testing.T) {
	targetPath := t.TempDir()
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
}
