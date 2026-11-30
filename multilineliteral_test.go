package linters

import (
	"fmt"
	"strings"
	"testing"

	"github.com/golangci/plugin-module-register/register"
	"github.com/stretchr/testify/require"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestMultilineLiteral(t *testing.T) {
	constructor, err := register.GetPlugin("multilineliteral")
	require.NoError(t, err)
	plugin, err := constructor(nil)
	require.NoError(t, err)
	analyzers, err := plugin.BuildAnalyzers()
	require.NoError(t, err)
	analysistest.RunWithSuggestedFixes(t, testdataDir(t), analyzers[0], "testlintdata/multilineliteral", "testlintdata/multilineliteralrange")
}

func TestMultilineLiteralSettings(t *testing.T) {
	tests := []struct {
		name     string
		plugin   string
		settings any
		limit    int
	}{
		{"default", "multilineliteral", nil, 120},
		{"empty", "multilineliteral", map[string]any{}, 120},
		{"custom", "multilineliteral", map[string]any{"max-length": 40}, 40},
		{"bundle-default", "justtrack", nil, 120},
		{"bundle-custom", "justtrack", map[string]any{"multilineliteral": map[string]any{"max-length": 40}}, 40},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			constructor, err := register.GetPlugin(test.plugin)
			require.NoError(t, err)
			plugin, err := constructor(test.settings)
			require.NoError(t, err)
			analyzers, err := plugin.BuildAnalyzers()
			require.NoError(t, err)
			value := strings.Repeat("x", test.limit-len(`[]string{""}`))
			source := fmt.Sprintf("package sample\nvar boundary = []string{%q}\nvar over = []string{%q} // want `wrap dense basic slice literal across lines`\n", value, value+"x")
			dir, cleanup, err := analysistest.WriteFiles(map[string]string{"sample/sample.go": source})
			require.NoError(t, err)
			t.Cleanup(cleanup)

			for _, analyzer := range analyzers {
				if analyzer.Name == "multilineliteral" {
					analysistest.Run(t, dir, analyzer, "sample")

					return
				}
			}

			t.Fatal("multilineliteral analyzer missing")
		})
	}
}

func TestMultilineLiteralInvalidSettings(t *testing.T) {
	invalidSettings := []map[string]any{
		{"max-length": 0},
		{"max-length": -1},
		{"max-length": "120"},
		{"max-length": 1.5},
		{"max-lengths": 120},
	}

	for _, settings := range invalidSettings {
		_, err := NewMultilineLiteral(settings)
		require.Error(t, err)
		_, err = NewJustTrack(map[string]any{"multilineliteral": settings})
		require.Error(t, err)
	}
}
