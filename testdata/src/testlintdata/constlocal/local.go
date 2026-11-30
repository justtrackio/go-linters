package constlocal

func LocalQuery() string {
	const query = /* want "local constant query is used once; inline its value" */ `SELECT
    name FROM views
`
	const order = " ORDER BY name"
	result := query
	result += order
	return result
}

func LocalRepeated() string {
	const repeated = "repeated"
	return repeated + repeated
}

func LocalClosure() func() string {
	const captured = "captured"
	return func() string {
		const nested = "nested"
		return captured + nested
	}
}

func LocalBoundaries() string {
	const unused = "unused"
	const typed string = "typed"
	const (
		zero = iota
		one
	)
	const (
		explicit = "explicit"
		implicit
	)
	const (
		first, second = "first", "second"
	)
	const Upper = "upper"
	const numeric = 1
	_ = [zero + one + numeric]int{}
	return typed + explicit + implicit + first + second + second + Upper
}

var localFactory = func() string {
	const value = "value"
	return value
}
