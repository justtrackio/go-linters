package inlineguardbuiltinshadow

import "testlintdata/inlineguardimports/provider"

func f() {
	var item error
	type error string
	result, err := provider.Composite(item) // want "if err can be inlined while keeping result available after the if"
	if err != nil {
		return
	}
	_ = result
}
