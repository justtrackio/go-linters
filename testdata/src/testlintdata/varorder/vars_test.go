package varorder

func DeclarationsInTestFile() {
	var value int
	var err error // want "var declarations must put ok first"

	_, _ = value, err
}
