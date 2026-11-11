//go:build integration

package linters

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBundleNoGroupedParams(t *testing.T) {
	binary := os.Getenv("GOLANGCI_LINT_BINARY")
	require.NotEmpty(t, binary)

	for _, plugin := range []string{"nogroupedparams", "justtrack"} {
		t.Run(plugin, func(t *testing.T) {
			workspace, sourceRoot, _, env := inlineBundleWorkspace(t, "package fixture\n\nfunc Open(editor, path string) {}\n")
			config := filepath.Join(workspace, "golangci.yml")
			contents := "version: \"2\"\nlinters:\n  default: none\n  enable:\n    - " + plugin + "\n  settings:\n    custom:\n      " + plugin + ":\n        type: module\n        description: grouped parameter check\n        original-url: github.com/justtrackio/go-linters\n"
			require.NoError(t, os.WriteFile(config, []byte(contents), 0o644))
			result := runBundleCommand(t, binary, inlineBundleArgs(config, false), sourceRoot, env)
			require.Equal(t, 1, result.exitCode, "stdout:\n%s\nstderr:\n%s", result.stdout, result.stderr)
			issues := decodeBundleIssues(t, result)
			require.Len(t, issues, 1)
			require.Equal(t, plugin, issues[0].FromLinter)
			require.Contains(t, issues[0].Text, "grouped parameters: declare a separate type for each parameter")
			require.Equal(t, 3, issues[0].Pos.Line)
		})
	}
}
