package multilineliteralrange

func rangeSlices() {
	for _, scenario := range []string{ // want "assign multiline slice literal to a variable before range"
		"clean",
		"manual",
	} {
		_ = scenario
	}

	for range ([]int{ // want "assign multiline slice literal to a variable before range"
		1,
		2,
	}) {
	}

	for range []int{ // want "assign multiline slice literal to a variable before range"
	} {
	}

	for range [][]int{ // want "assign multiline slice literal to a variable before range"
		{1, 2},
	} {
	}
}

func allowedRangeExpressions() {
	for range []string{"clean", "manual"} {
	}

	for range ([]int{1, 2}) {
	}

	for range []int{} {
	}

	scenarios := []string{
		"clean",
		"manual",
	}
	for range scenarios {
	}

	for range [2]int{
		1,
		2,
	} {
	}

	for range [...]int{
		1,
		2,
	} {
	}

	for range map[string]int{
		"clean":  1,
		"manual": 2,
	} {
	}

	for range append([]int{
		1,
		2,
	}, 3) {
	}
}
