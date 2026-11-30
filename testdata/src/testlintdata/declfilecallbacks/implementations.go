package declfilecallbacks

type ResourcePurgerFactory func(map[string]int) error

func blobPurgerFactory(values map[string]int) error { values["blob"] = 1; return nil }
func dbPurgerFactory(values map[string]int) error   { values["db"] = 1; return nil }

type MapHandler func() int
type ArrayHandler func() int
type MixedHandler func() int

func first() int  { return 1 }
func second() int { return 2 }

type SingleHandler func() int       // want "type SingleHandler is used only by client.go"
type DuplicateHandler func() int    // want "type DuplicateHandler is used only by client.go"
type ForeignHandler func() int      // want "type ForeignHandler is used only by client.go"
type SplitHandler func() int        // want "type SplitHandler is used only by client.go"
type UnregisteredHandler func() int // want "type UnregisteredHandler is used only by client.go"
type WrappedHandler func() int      // want "type WrappedHandler is used only by client.go"
type VariableHandler func() int     // want "type VariableHandler is used only by client.go"
type TestOnlyHandler func() int     // want "type TestOnlyHandler is used only by client.go"

type Unrelated struct{} // want "type Unrelated is used only by client.go"
