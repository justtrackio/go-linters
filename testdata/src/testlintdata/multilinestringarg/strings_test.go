package multilinestringarg

func testHelper() {
	consume( /* want "multiline string in call argument" */ `SELECT
name FROM views`)
}
