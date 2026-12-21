package orders

type Create struct {
	store *store
	count int
}

type store struct{ count int }

func (s *store) save() { s.count++ }

func NewCreate(s *store) *Create {
	w := &Create{}
	w.store = s
	w.initialize()

	return w
}

func (w *Create) initialize() { w.count = 0 }

func (w *Create) Execute(n int) {
	w.count = n             // want "workflow Create writes receiver field count"
	w.count, n = n, 0       // want "workflow Create writes receiver field count"
	(*w).count += n         // want "workflow Create writes receiver field count"
	for w.count = range n { // want "workflow Create writes receiver field count"
	}

	alias := w
	alias.count++ // want "workflow Create writes receiver field count"
	alias.prepare()
	(*Create).prepare(w)

	var current *Create
	alias, current = NewCreate(w.store), alias
	current.count++ // want "workflow Create writes receiver field count"
	alias.count++
	alias.initialize()

	for _, current = range current.replacements() {
		current.count++
	}

	key := w
	for key = range map[*Create]bool{new(Create): true} {
		key.count++
	}

	target := &Create{}
	if n > 0 {
		target = w
		target.count++ // want "workflow Create writes receiver field count"
	} else {
		target.count++
	}

	w.store.save()
	w.store.count++
	result := struct{ count int }{}
	result.count = w.count
	copy := *w
	copy.count++
	copy.initialize()
	_ = w.initialize
	_ = func() { w.count++ }
	func() { w.count++ }() // want "workflow Create writes receiver field count"
}

func (w *Create) replacements() []*Create {
	w.count++ // want "workflow Create writes receiver field count"
	return []*Create{new(Create)}
}

func (w *Create) prepare() {
	w.count-- // want "workflow Create writes receiver field count"
	current := w
	update(1, current, NewCreate(w.store))
}

func update(n int, current, other *Create) {
	current.count += n // want "workflow Create writes receiver field count"
	other.count += n
	if n > 0 {
		update(n-1, current, other)
	}
}

type Update[T any] struct{ value T }

func (w *Update[T]) Execute(value T) { w.set(value) }

func (w *Update[T]) set(value T) {
	w.value = value // want "workflow Update writes receiver field value"
}

type (
	state      struct{ count int }
	dependency struct{ calls int }
)

type Cancel struct {
	state
	*dependency
	values [2]int
	batch  [2]state
	refs   [2]*dependency
	buffer []int
}

func (w *Cancel) Execute() {
	w.count++         // want "workflow Cancel writes receiver field count"
	w.state.count = 1 // want "workflow Cancel writes receiver field count"
	w.calls++
	w.dependency.calls++
	w.values[0] = 2    // want "workflow Cancel writes receiver field values"
	w.values[1]++      // want "workflow Cancel writes receiver field values"
	w.batch[1].count++ // want "workflow Cancel writes receiver field count"
	w.refs[0].calls++
	w.buffer[0]++
	*w.dependency = dependency{}
	alias := w
	*alias = Cancel{} // want "workflow Cancel overwrites its receiver"
	*w = Cancel{}     // want "workflow Cancel overwrites its receiver"
}
