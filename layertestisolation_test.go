package linters

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestLayerTestIsolation(t *testing.T) {
	plugin, err := NewLayerTestIsolation(nil)
	require.NoError(t, err)
	analyzers, err := plugin.BuildAnalyzers()
	require.NoError(t, err)
	t.Setenv("GOFLAGS", "-tags=integration")
	dir := filepath.Join(testdataDir(t), "src", "testlintdata", "layertestisolation")
	analysistest.Run(t, dir, analyzers[0], "./internal/...")
}
