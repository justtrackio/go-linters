//go:build integration

package linters

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBundleMultilineLiteralSettings(t *testing.T) {
	binary := os.Getenv("GOLANGCI_LINT_BINARY")
	require.NotEmpty(t, binary)
	source := "package fixture\nvar value = []string{\"" + strings.Repeat("x", 121) + "\"}\n"
	workspace, sourceRoot, _, env := inlineBundleWorkspace(t, source)

	for _, name := range []string{"multilineliteral", "justtrack"} {
		for _, custom := range []bool{false, true} {
			config := "version: \"2\"\nlinters:\n  default: none\n  enable: [" + name + "]\n  settings:\n    custom:\n      " + name + ":\n        type: module\n"
			if custom {
				if name == "justtrack" {
					config += "        settings:\n          multilineliteral:\n            max-length: 200\n"
				} else {
					config += "        settings:\n          max-length: 200\n"
				}
			}

			path := filepath.Join(workspace, "multilineliteral.yml")
			require.NoError(t, os.WriteFile(path, []byte(config), 0o644))
			result := runBundleCommand(t, binary, inlineBundleArgs(path, false), sourceRoot, env)

			if custom {
				require.Equal(t, 0, result.exitCode, "stdout:\n%s\nstderr:\n%s", result.stdout, result.stderr)
			} else {
				require.Equal(t, 1, result.exitCode, "stdout:\n%s\nstderr:\n%s", result.stdout, result.stderr)
				require.Contains(t, result.stdout, "wrap dense basic slice literal across lines")
			}
		}
	}
}
