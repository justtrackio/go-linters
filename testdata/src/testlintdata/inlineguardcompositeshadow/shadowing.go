package inlineguardcompositeshadow

import "testlintdata/inlineguardimports/provider"

type T int

func initial() T { return 1 }

func f() {
	item := initial()
	type T string
	result, err := provider.Composite(item) // want "if err can be inlined while keeping result available after the if"
	if err != nil {
		return
	}
	_ = result
}
