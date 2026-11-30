package constlocal

const query = /* want "constant query is used only by function List" */ `SELECT
name FROM views`
const order = " ORDER BY name"
const tasks = /* want "constant tasks is used only by function Tasks" */ `SELECT
* FROM task_runs WHERE ` + "`DATABASE`" + ` = ?`
const repeated = /* want "constant repeated is used only by function Repeat" */ `repeated
value`
const crossFile = /* want "constant crossFile is used only by function CrossFile" */ `other file
value`
const closure = /* want "constant closure is used only by function Closure" */ `closure
value`
const numeric = 100

const (
	first, second = "first", "second"
)

func List() string {
	return query + order
}

type Handler struct{}

func (Handler) Tasks() string {
	return tasks
}

func Repeat() string {
	return repeated + repeated
}

func Closure() func() string {
	return func() string { return closure }
}

func Limit() int {
	return numeric
}

func Pair() string {
	return first + second
}

const shared = `shared
value`
const initializer = `initializer
value`
const dependency = "dependency"
const derived = dependency + "!"
const signature = 2
const Exported = "public"
const typed string = "typed"
const unused = "unused"
const fromGenerated = `generated user
value`

var initialized = initializer

const (
	zero = iota
	one
)

const (
	explicit = "explicit"
	implicit
)

func Boundaries(_ [signature]int) string {
	const local = "local"
	return shared + initializer + derived + Exported + typed + local + fromGenerated + explicit + implicit
}

func Shared() string {
	return shared
}

func Numbers() int {
	return zero + one
}

const shadowed = /* want "constant shadowed is used only by function PackageValue" */ `package
value`

func Shadowed() string {
	const shadowed = "local"
	return shadowed
}

func PackageValue() string {
	return shadowed
}

const literalInitializer = `initializer closure
value`

var factory = func() string { return literalInitializer }
