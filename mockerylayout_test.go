package linters

import (
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestMockeryLayout(t *testing.T) {
	plugin, err := NewMockeryLayout(nil)
	require.NoError(t, err)
	analyzers, err := plugin.BuildAnalyzers()
	require.NoError(t, err)
	analysistest.Run(t, testdataDir(t), analyzers[0],
		"testlintdata/mockerylayout/canonical/...",
		"testlintdata/mockerylayout/legacy/mocks",
		"testlintdata/mockerylayout/wrongdir",
		"testlintdata/mockerylayout/wrongpackage/mocks",
		"testlintdata/mockerylayout/wrongname/mocks",
		"testlintdata/mockerylayout/testlocal",
		"testlintdata/mockerylayout/unrecognized",
	)
}
