package multilineifinit

func check(value string) bool { return value != "" }

func calls() {
	if ok := check( // want "function call in if initializer must fit on one line"
		"ready",
	); ok {
		return
	}

	if ok := !check( // want "function call in if initializer must fit on one line"
		"ready",
	); ok {
		return
	}

	if ok := check("ready"); ok {
		return
	}

	ok := check(
		"ready",
	)
	if ok {
		return
	}

	if check(
		"ready",
	) {
		return
	}

	if bytes := []byte(
		"ready",
	); len(bytes) > 0 {
		return
	}

	if later := func() bool {
		return check(
			"ready",
		)
	}; later() {
		return
	}
}
