package inlineguardshadowing

import "time"

func dur() (time.Duration, error) { return time.Second, nil }

func f() {
	time := 1
	d, err := dur() // want "if err can be inlined while keeping d available after the if"
	if err != nil {
		return
	}
	_, _ = d, time
}
