package inlineguardtopimportisolation

import "testlintdata/inlineguardimports/provider"

type T int

func pair() (int, error) { return 1, nil }

func safeTop() {
	item, err := pair() // want "if err can be inlined while keeping item available after the if"
	if err != nil {
		return
	}
	_ = item
}

func unsafeImportTop() {
	var T int
	item := initial()
	bad, imported, err := provider.Triple(item) // want "manual fix required"
	if err != nil {
		return
	}
	_, _, _ = bad, imported, T
}

func initial() T { return 1 }
