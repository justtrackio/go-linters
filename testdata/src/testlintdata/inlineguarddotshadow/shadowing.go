package inlineguarddotshadow

import . "testlintdata/inlineguardimports/provider"

func f() {
	item := Duration(1)
	type Duration string
	result, err := Composite(item) // want "if err can be inlined while keeping result available after the if"
	if err != nil {
		return
	}
	_ = result
}
