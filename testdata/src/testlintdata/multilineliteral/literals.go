package multilineliteral

import "path/filepath"

type record struct {
 A, B, C int
}

func call(a int, b int, c int) int { return a + b + c }

var compact = record{A: 1, B: 2, C: 3}

var empty = record{}

var scalars = []string{"one", "two", "three", "four"}

var columns = []string{"id", "platform_id", "package_id", "api_token", "store_id", "name", "business_unit_id", "attribution_provider_id", "attribution_config_minimum_inactivity_period", "attribution_config_reattribution_window", "attribution_config_inactive_users_become_organic"} // want "wrap dense basic slice literal across lines"

var length119 = []string{"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"}

var length120 = []string{"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"}

var length121 = []string{"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"} // want "wrap dense basic slice literal across lines"

var unicodeBoundary = []string{"éééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééé"}

var unicodeLong = []string{"ééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééé"} // want "wrap dense basic slice literal across lines"

var mapping = map[string]int{"long-key-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx": 1, "b": 2} // want "put dense composite literal elements on separate lines"

var calls = []int{call(1, 2, 3)}

var nestedCompact = []*record{{A: 1, B: 2, C: 3}}

var nested = [][]string{[]string{"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx", "b"}} // want "put dense composite literal elements on separate lines" "wrap dense basic slice literal across lines"

var expanded = record{
A: 1,
B: 2,
C: 3,
}

func buildRecord() (*record, error) {
	return &record{ // want "put struct literal fields on separate lines"
		A: call(1, 2, 3), B: 2,
		C: 3,
	}, nil
}

// want +1 "keep the braces of a single-element slice and its element together"
var elidedPointer = []*record{
	{ // want "put struct literal fields on separate lines"
		1, 2,
		3,
	},
}

var partial = []string{
"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx", "b",
}

var closing = []string{
"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"}

var comments = []string{"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" /* first */, /* second */ "b" /* comma, here */} // want "wrap dense basic slice literal across lines"

var trailingComma = []string{"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",} // want "wrap dense basic slice literal across lines"

var commentedComma = []string{"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" /* last */,} // want "wrap dense basic slice literal across lines"

var noBody = func() {}

var inline = func() int { return 1 } // want "put function literal body statements on separate lines"

var partialBody = func() { // want "put function literal body statements on separate lines"
call(1, 2, 3); call(4, 5, 6)
}

var closingBody = func() { // want "put function literal closing brace on a separate line"
call(1, 2, 3) }

var commentBody = func() int { /* explanation */ return 1 /* result */ } // want "put function literal body statements on separate lines"

var combined = []int{call(
	func() int { return 1 }(), // want "put function literal body statements on separate lines"
	2,
	3,
)}

var paths = []string{filepath.Join("root", ".bare", ".beads"), filepath.Join("root", ".beads")}

var longCall = []string{filepath.Join("root", "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx", ".beads")} // want "wrap dense basic slice literal across lines"
