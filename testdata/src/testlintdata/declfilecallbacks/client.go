package declfilecallbacks

type Purger struct {
	factories []ResourcePurgerFactory
}

func NewPurger() *Purger {
	return &Purger{factories: []ResourcePurgerFactory{blobPurgerFactory, dbPurgerFactory}}
}

func Use() {
	_ = map[string]MapHandler{"first": first, "second": second}
	_ = [...]ArrayHandler{0: first, 2: second}
	_ = []MixedHandler{first, second, elsewhere}
	_ = []SingleHandler{first}
	_ = []DuplicateHandler{first, first}
	_ = []ForeignHandler{first, elsewhere}
	_ = []SplitHandler{first}
	_ = []SplitHandler{second}
	_ = UnregisteredHandler(first)
	_ = []WrappedHandler{func() int { return first() }, func() int { return second() }}
	firstVariable := first
	secondVariable := second
	_ = []VariableHandler{firstVariable, secondVariable}
	_ = []TestOnlyHandler{first}
	_ = Unrelated{}
}
