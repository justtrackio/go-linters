package missingimport

import (
	"testlintdata/iferrinline/widget"
	_ "time"
)

func Blank() (int, error) {
	value, err := widget.Duration() // want "if err can be inlined while keeping value"
	if err != nil {
		return 0, err
	}
	return int(value), nil
}
