package structliteral

type Pair struct {
	A, B int
}

type Alias = Pair
type Nested struct {
	Child Pair
	Other int
}

type Generic[T any] struct {
	A, B T
}

var Empty = Pair{}
var Single = Pair{A: 1}
var Packed = Pair{A: 1, B: 2} // want "struct literal: put each initialized field"
var Positional = Pair{1, 2}  // want "struct literal: put each initialized field"
var Aliased = Alias{A: 1, B: 2} // want "struct literal: put each initialized field"
var Instantiated = Generic[int]{A: 1, B: 2} // want "struct literal: put each initialized field"
var Vertical = Pair{
	A: 1,
	B: 2,
}
var PackedInside = Pair{ // want "struct literal: put each initialized field"
	A: 1, B: 2,
}
var Opening = Pair{A: 1, // want "struct literal: put each initialized field"
	B: 2,
}
var Closing = Pair{ // want "struct literal: put each initialized field"
	A: 1,
	B: 2}
var Child = Nested{Child: Pair{A: 1, B: 2}} // want "struct literal: put each initialized field"
var Elements = []Pair{
	{A: 1, B: 2}, // want "struct literal: put each initialized field"
}
var Pointers = []*Pair{
	{A: 1, B: 2}, // want "struct literal: put each initialized field"
}
var MapOfPairs = map[string]Pair{
	"one": {A: 1, B: 2}, // want "struct literal: put each initialized field"
}
var Slice = []int{1, 2}
var Array = [2]int{1, 2}
var Map = map[string]int{"one": 1, "two": 2}
var Set = map[string]struct{}{"one": {}, "two": {}}

func Constrained[T interface{ ~struct{ A, B int } }]() T {
	return T{A: 1, B: 2} // want "struct literal: put each initialized field"
}

func MapConstraint[T ~map[string]int]() T {
	return T{"one": 1, "two": 2}
}

//line virtual.go:1
var Directive = Pair{A: 1, B: 2} // want "struct literal: put each initialized field"

type PairConstraint interface {
    comparable
    ~struct{ A, B int }
}

func NamedConstraint[T PairConstraint]() T {
    return T{A: 1, B: 2} // want "struct literal: put each initialized field"
}

func SliceConstraint[T ~[]int]() T {
    return T{1, 2}
}
