package inlineguardimportisolation

import "testlintdata/inlineguardimports/provider"

type T int

func named() (T, error) { return 1, nil }

func safe() {
	value, err := provider.Pair()
	if err != nil {
		return
	}
	_ = value
}

func unsafe(convErr error) {
	var T int
	value, convErr := named()
	if convErr != nil {
		return
	}
	_ = value
	_ = T
}
