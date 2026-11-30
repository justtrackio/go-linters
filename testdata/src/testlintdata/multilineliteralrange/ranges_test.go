package multilineliteralrange

import "testing"

func TestRangeSlices(t *testing.T) {
	for _, scenario := range []string{ // want "assign multiline slice literal to a variable before range"
		"clean",
		"manual",
	} {
		t.Run(scenario, func(t *testing.T) {
			t.Log(scenario)
		})
	}
}
