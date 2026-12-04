package inlineguardcompositeshadow

import "testlintdata/inlineguardimports/provider"

type T int

func initial() T { return 1 }

func f() {
	item := initial()
	type T string
	result, err := provider.Composite(item)
	if err != nil {
		return
	}
	_ = result
}
