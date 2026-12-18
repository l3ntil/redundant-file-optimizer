package commands

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
)

func TestPreviewEscapesControlCharacters(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	var out bytes.Buffer
	printPreview(&out, optimizer.Report{
		Operation: "optimize",
		Planned:   1,
		Changes: []optimizer.Change{
			{Path: "a\nb", Reference: "c\x1b[2J"},
		},
	})

	require.Contains(t, out.String(), `"a\nb"`)
	require.Contains(t, out.String(), `"c\x1b[2J"`)
	require.NotContains(t, out.String(), "\x1b")
}
