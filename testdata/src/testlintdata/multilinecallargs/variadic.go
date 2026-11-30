package multilinecallargs

import "fmt"

func variadicCalls(values []int) {
	_ = append(values, 1, // want `^group variadic arguments as \[\]int\{\.\.\.\}\.\.\.$`
		2, 3)
	_ = append(values, []int{
		1, 2,
		3,
	}...)
	_ = fmt.Sprintf("%s %d", "item", // want `^group variadic arguments as \[\]any\{\.\.\.\}\.\.\.$`
		3)
	_ = fmt.Sprintf("%s %d", []any{
		"item",
		3,
	}...)
	_ = fmt.Sprintf("%d", // want "fit the call arguments on one line or put each argument on a separate line$"
		[]any{3}...)
	withFixedArguments(1, // want "fit the call arguments on one line or put each argument on a separate line$"
		2)
	_ = min(1, // want "fit the call arguments on one line or put each argument on a separate line$"
		2)
}

func withFixedArguments(_ int, _ int, _ ...int) {}

func appendExpanded(barePath string, args []string) error {
	_ = append([]string{
		"-c", "worktree.useRelativePaths=false", "worktree",
	}, args...)
	_ = append([]string{ // want "fit the call arguments on one line or put each argument on a separate line"
		"-c", "worktree.useRelativePaths=false", "worktree",
	},
		args...)
	_, err := runBareCheckoutGit(barePath, append([]string{
		"-c", "worktree.useRelativePaths=false", "worktree",
	}, args...)...)

	return err
}

func runBareCheckoutGit(_ string, _ ...string) (string, error) { return "", nil }
