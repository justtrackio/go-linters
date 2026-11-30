//go:build integration

package linters

import (
	"go/format"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBundleStyleFixes(t *testing.T) {
	binary := os.Getenv("GOLANGCI_LINT_BINARY")
	require.NotEmpty(t, binary)

	for _, test := range styleFixCases {
		t.Run(test.rule, func(t *testing.T) {
			const packageLine = "package fixture\n\n"
			workspace, sourceRoot, filename, env := inlineBundleWorkspace(t, packageLine+test.before)
			selection := []string{test.rule}

			if test.rule == "multilineifinit" {
				selection = append(selection, "multilinecallargs")
			}

			config := writeInlineBundleConfig(t, workspace, selection)
			runInlineBundleFixes(t, binary, config, sourceRoot, env, 1)
			got, err := os.ReadFile(filename)
			require.NoError(t, err)
			got, err = format.Source(got)
			require.NoError(t, err)
			want, err := format.Source([]byte(packageLine + test.after))
			require.NoError(t, err)
			require.Equal(t, string(want), string(got))

			if test.rule == "multilinecallargs" {
				clean := runBundleCommand(t, binary, inlineBundleArgs(config, false), sourceRoot, env)
				require.Equal(t, 0, clean.exitCode, "stdout:\n%s\nstderr:\n%s", clean.stdout, clean.stderr)
			}
		})
	}
}

func TestBundleNestedCallLength(t *testing.T) {
	binary := os.Getenv("GOLANGCI_LINT_BINARY")
	require.NotEmpty(t, binary)
	const before = `	syncErr = errors.Join(syncErr, fmt.Errorf("sync pull request %s#%d (previous snapshot retained): %w", project.Project, number, err /* original error */), store.invalidateGitHubPullRequest(ctx, project.ProjectID, number)) // Keep both errors.
`
	const after = `	syncErr = errors.Join(
		syncErr,
		fmt.Errorf("sync pull request %s#%d (previous snapshot retained): %w", project.Project, number, err /* original error */),
		store.invalidateGitHubPullRequest(ctx, project.ProjectID, number),
	) // Keep both errors.
`
	const head = `package fixture

import (
	"context"
	"errors"
	"fmt"
)

type projectInfo struct {
	Project   string
	ProjectID int
}

type requestStore struct{}

func (requestStore) invalidateGitHubPullRequest(context.Context, int, int) error { return nil }

func sync(syncErr, err error, store requestStore, ctx context.Context, project projectInfo, number int) error {
	// Record the original error and the invalidation result.
`
	const tail = `	return syncErr
}

func shortCall() error {
	return errors.Join(errors.New("first"), errors.New("second"))
}
`

	workspace, sourceRoot, filename, env := inlineBundleWorkspace(t, head+before+tail)
	config := filepath.Join(workspace, "golangci.yml")
	const base = `version: "2"
linters:
  default: none
  enable: [multilinecallargs, multilineifinit]
  settings:
    custom:
      multilineifinit:
        type: module
      multilinecallargs:
        type: module
`
	require.NoError(t, os.WriteFile(config, []byte(base), 0o644))
	defaultRun := runBundleCommand(t, binary, inlineBundleArgs(config, false), sourceRoot, env)
	require.Equal(t, 0, defaultRun.exitCode, "stdout:\n%s\nstderr:\n%s", defaultRun.stdout, defaultRun.stderr)

	require.NoError(t, os.WriteFile(config, []byte(base+"        settings:\n          nested-call-max-length: 180\n"), 0o644))
	runInlineBundleFixes(t, binary, config, sourceRoot, env, 1)
	got, err := os.ReadFile(filename)
	require.NoError(t, err)
	require.Equal(t, head+after+tail, string(got))

	clean := runBundleCommand(t, binary, inlineBundleArgs(config, false), sourceRoot, env)
	require.Equal(t, 0, clean.exitCode, "stdout:\n%s\nstderr:\n%s", clean.stdout, clean.stderr)
}
