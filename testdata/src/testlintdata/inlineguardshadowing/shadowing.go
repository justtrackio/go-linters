package inlineguardshadowing

import "time"

func dur() (time.Duration, error) { return time.Second, nil }

func f() {
	time := 1
	d, err := dur()
	if err != nil {
		return
	}
	_, _ = d, time
}
