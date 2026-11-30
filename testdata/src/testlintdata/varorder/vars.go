package varorder

var value int
var err error
var ok bool

func Repositories() {
	var managerRepository any
	var businessUnitRepository any
	var err error // want "var declarations must put ok first"

	_, _, _ = managerRepository, businessUnitRepository, err
}

func Reversed() {
	var err error
	var ok bool // want "var declarations must put ok first"

	_, _ = err, ok
}

func BothLate() {
	var value int

	// Comments and blank lines do not start a new declaration sequence.
	var err error // want "var declarations must put ok first"
	var ok bool   // want "var declarations must put ok first"

	_, _, _ = value, err, ok
}

func Valid() {
	var ok bool
	var err error
	var z, a int

	_, _, _, _ = ok, err, z, a

	{
		var err error
		var value int
		_, _ = err, value
	}

	{
		var ok bool
		var value int
		_, _ = ok, value
	}

	{
		var z, a int
		_, _ = z, a
	}
}

func Grouped() {
	var (
		value int
		ok    bool  // want "var declarations must put ok first"
		err   error // want "var declarations must put ok first"
	)

	_, _, _ = value, ok, err
}

func Mixed() {
	var err error
	var (
		ok    bool // want "var declarations must put ok first"
		value int
	)

	_, _, _ = err, ok, value
}

func MultipleNames() {
	var value, err, ok any // want "var declarations must put ok first" "var declarations must put ok first"

	_, _, _ = value, err, ok
}

func Initialized() {
	var value = 1
	var err = any(value) // want "var declarations must put ok first"

	_, _ = value, err
}

func SeparateRuns() {
	var value int

	_ = value
	var err error
	var ok bool // want "var declarations must put ok first"
	_, _ = err, ok

	var other int
	const boundary = 1
	{
		var value int
		const boundary = 1
		var ok bool
		_, _ = value, ok
	}
	_ = other
}

func ValidGrouped() {
	var (
		ok   bool
		err  error
		z, a int
	)

	_, _, _, _ = ok, err, z, a
}

func Nested() {
	if true {
		var value int
		var err error // want "var declarations must put ok first"
		_, _ = value, err
	}
	closure := func() {
		var value int
		var ok bool // want "var declarations must put ok first"

		_, _ = value, ok
	}
	closure()
}

func Clauses(ch chan int) {
	switch {
	default:
		var value int
		var err error // want "var declarations must put ok first"
		_, _ = value, err
	}
	select {
	case <-ch:
		var value int
		var ok bool // want "var declarations must put ok first"
		_, _ = value, ok
	}
}

func ShortDeclarations() {
	value := 1
	err := any(value)
	ok := true
	_, _, _ = value, err, ok
}

func DeclarationsOnly() {
	var _ int
}
