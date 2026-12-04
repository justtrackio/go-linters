package inlineguardbuiltinshadow

import "testlintdata/inlineguardimports/provider"

func f() {
	var item error
	type error string
	result, err := provider.Composite(item)
	if err != nil {
		return
	}
	_ = result
}
