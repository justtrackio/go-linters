//go:build integration

package linters

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBundleFileLengthSettings(t *testing.T) {
	binary := os.Getenv("GOLANGCI_LINT_BINARY")
	require.NotEmpty(t, binary)
	workspace, sourceRoot, _, env := inlineBundleWorkspace(t, "package fixture\n"+strings.Repeat("\n", 1000))

	for _, name := range []string{"filelength", "justtrack"} {
		for _, custom := range []bool{false, true} {
			config := "version: \"2\"\nlinters:\n  default: none\n  enable: [" + name + "]\n  settings:\n    custom:\n      " + name + ":\n        type: module\n"
			if custom {
				if name == "justtrack" {
					config += "        settings:\n          filelength:\n            max-lines: 1500\n"
				} else {
					config += "        settings:\n          max-lines: 1500\n"
				}
			}

			path := filepath.Join(workspace, "filelength.yml")
			require.NoError(t, os.WriteFile(path, []byte(config), 0o644))
			result := runBundleCommand(t, binary, inlineBundleArgs(path, false), sourceRoot, env)

			if custom {
				require.Equal(t, 0, result.exitCode, "stdout:\n%s\nstderr:\n%s", result.stdout, result.stderr)
			} else {
				require.Equal(t, 1, result.exitCode, "stdout:\n%s\nstderr:\n%s", result.stdout, result.stderr)
				require.Contains(t, result.stdout, "file has 1001 lines (limit 1000)")
			}
		}
	}
}
