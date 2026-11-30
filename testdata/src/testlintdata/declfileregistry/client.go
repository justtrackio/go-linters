package declfileregistry

func NewElsewhere() Builder { return &Remote{} }

func Use() {
	_ = factories["local"]()
	_ = inlineFactories["remote"]()
	_ = singleFactory
	_ = repeatedFactory
	_ = mixedFactories
	_ = helpers
	_ = instances
	_ = factorySlice
	_ = wrappedFactories
	_ = Unrelated{}
	_ = unrelated
}
