//go:build integration

package linters

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBundleMockeryLayout(t *testing.T) {
	binary := os.Getenv("GOLANGCI_LINT_BINARY")
	require.True(t, filepath.IsAbs(binary), "GOLANGCI_LINT_BINARY must name the compiled golangci-lint binary")

	workspace := t.TempDir()
	gopath := filepath.Join(workspace, "gopath")
	sourceRoot := filepath.Join(gopath, "src")
	fixture := "testlintdata/mockerylayout/legacy/mocks"

	for _, dir := range []string{"home", "tmp", "gocache"} {
		require.NoError(t, os.Mkdir(filepath.Join(workspace, dir), 0o755))
	}

	require.NoError(t, copyGoFixtures(filepath.Join(testdataDir(t), "src", fixture), filepath.Join(sourceRoot, fixture)))

	config := filepath.Join(workspace, "golangci.yml")
	require.NoError(t, os.WriteFile(config, []byte(`version: "2"
linters:
  default: none
  enable:
    - justtrack
  settings:
    custom:
      justtrack:
        type: module
        original-url: github.com/justtrackio/go-linters
  exclusions:
    generated: disable
`), 0o644))
	args := lintArgs("", false, []string{"./" + fixture})
	args[1] = "--config=" + config
	result := runBundleCommand(t, binary, args, sourceRoot, bundleTestEnv(workspace, gopath))
	require.Equal(t, 1, result.exitCode, "stdout:\n%s\nstderr:\n%s", result.stdout, result.stderr)
	issues := decodeBundleIssues(t, result)
	require.Len(t, issues, 1)
	require.Contains(t, filepath.ToSlash(issues[0].Pos.Filename), fixture+"/mock_Repository.go")
	require.Contains(t, issues[0].Text, "generate mock for Repository in mocks/Repository.go")
}
