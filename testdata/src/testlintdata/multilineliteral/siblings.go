package multilineliteral

var mixed = []record{
	{A: 1, B: 2}, // want "put dense composite literal elements on separate lines"
	{
		A: 3,
		B: 4,
	},
	{},
}

var pointers = []*record{
	&record{A: 1}, // want "put dense composite literal elements on separate lines"
	&record{
		B: 2,
	},
}

var keyed = map[string]record{
	"short": {A: 1}, // want "put dense composite literal elements on separate lines"
	"expanded": {
		B: 2,
	},
}

var allCompact = []record{{A: 1}, {B: 2}, {}}

var allMultiline = []record{
	{
		A: 1,
	},
	{
		B: 2,
	},
}

type scalar string

type scalarRow []scalar

var scalarRows = []scalarRow{
	{"one", "two"}, // want "wrap dense basic slice literal across lines"
	{
		"id", "platform_id", "package_id", "api_token", "store_id", "name", "business_unit_id", "attribution_provider_id",
		"attribution_config_minimum_inactivity_period", "attribution_config_reattribution_window", "attribution_config_inactive_users_become_organic",
	},
}

var adjacent = []record{{A: 1}, { // want "put dense composite literal elements on separate lines" "put dense composite literal elements on separate lines"
	B: 2,
}}

var fromLength = [][]string{{"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"}, {"short"}} // want "put dense composite literal elements on separate lines" "wrap dense basic slice literal across lines" "wrap dense basic slice literal across lines"

var callbacks = []map[string]func(){
	{"run": func() { call(1, 2, 3) }}, // want "put dense composite literal elements on separate lines" "put function literal body statements on separate lines"
	{"skip": nil}, // want "put dense composite literal elements on separate lines"
}
