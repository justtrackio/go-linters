package multilinecallargs

func calls() {
	call(1, 2)
	call(1, 2, // want `^group variadic arguments as \[\]any\{\.\.\.\}\.\.\.$`
		3)
	call( // want `^group variadic arguments as \[\]any\{\.\.\.\}\.\.\.$`
		1, 2,
	)
	call( // want `^group variadic arguments as \[\]any\{\.\.\.\}\.\.\.$`
		1,
		2)
	call(1, // want `^group variadic arguments as \[\]any\{\.\.\.\}\.\.\.$`
		2,
	)
	call(
		1,
		2,
	)
}

func nestedCalls() {
	call([]int{
		1, 2,
	})
	call(
		[]int{
			1, 2,
		},
		3,
	)
	call( // want `^group variadic arguments as \[\]any\{\.\.\.\}\.\.\.$`
		[]int{
			1, 2,
		}, 3,
	)
	call(
		caller{}.
			value(1, 2),
		3,
	)
	call(1, inner([]int{
		2, 3,
	}))
	call(1, inner(2, []int{
		3, 4,
	}))
	call(1, inner([]int{ // want "group variadic arguments"
		2, 3,
	}, 4))
	call(1, inner(inner([]int{ // want "group variadic arguments"
		2, 3,
	})))
	call(1, inner( // want "group variadic arguments"
		[]int{
			2, 3,
		}))
	call(1, inner([]int{ // want "group variadic arguments"
		2, 3,
	},
	))
	call(1, inner(func() int {
		return 2
	}))
	call(1, inner(2, func() int {
		return 2
	}))
}

func wrappedCalls() {
	withFixedArguments(1, inner( // want `^group variadic arguments as \[\]any\{\.\.\.\}\.\.\.$`
		2, 3,
		4,
	))
	withFixedArguments(1, inner(
		2,
		3,
		4,
	))
	withFixedArguments(
		1,
		inner(
			2,
			3,
			4,
		),
	)
}

func callbacks() {
	call(1, 2, func() int {
		return 3
	})
	call( // want `^group variadic arguments as \[\]any\{\.\.\.\}\.\.\.$`
		1, func() int {
			return 2
		})
	call(1, func() int { // want `^group variadic arguments as \[\]any\{\.\.\.\}\.\.\.$`
		return 2
	}, 3)
	call(1, func() int { // want `^group variadic arguments as \[\]any\{\.\.\.\}\.\.\.$`
		return 2
	},
	)
}

func appendProject(projects []project) []project {
	return append(projects, project{
		name: "project",
	})
}

type project struct {
	name string
}

type caller struct{}

func (caller) value(...int) int { return 0 }

func call(...any) {}

func inner(...any) int { return 0 }
