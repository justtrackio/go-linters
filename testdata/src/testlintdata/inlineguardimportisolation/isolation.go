package inlineguardimportisolation

import "testlintdata/inlineguardimports/provider"

type T int

func named() (T, error) { return 1, nil }

func safe() {
	value, err := provider.Pair() // want "if err can be inlined while keeping value available after the if"
	if err != nil {
		return
	}
	_ = value
}

func unsafe(convErr error) {
	var T int
	value, convErr := named() // want "if convErr can be inlined while keeping value available after the if by changing := to =; manual fix required"
	if convErr != nil {
		return
	}
	_ = value
	_ = T
}
