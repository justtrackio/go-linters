package linters

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestLayerImports(t *testing.T) {
	plugin, err := NewLayerImports(nil)
	require.NoError(t, err)
	analyzers, err := plugin.BuildAnalyzers()
	require.NoError(t, err)
	analysistest.Run(t, testdataDir(t), analyzers[0], "testlintdata/layerimports/internal/...")
	analysistest.Run(t, filepath.Join(testdataDir(t), "layerimports"), analyzers[0], "./internal/gateways")
}
