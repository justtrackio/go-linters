package constlocal

import "testing"

const testOnly = /* want "constant testOnly is used only by function TestConstant" */ `test
value`

func TestConstant(t *testing.T) {
	t.Log(testOnly)
}
