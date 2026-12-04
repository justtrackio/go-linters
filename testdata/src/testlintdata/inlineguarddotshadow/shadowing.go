package inlineguarddotshadow

import . "testlintdata/inlineguardimports/provider"

func f() {
	item := Duration(1)
	type Duration string
	result, err := Composite(item)
	if err != nil {
		return
	}
	_ = result
}
