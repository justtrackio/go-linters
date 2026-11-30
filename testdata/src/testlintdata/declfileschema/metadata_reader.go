package declfileschema

func ReadMetadata() *Metadata { return &Metadata{} }

func Accept(input Input) { _ = input }

type Reader struct{}

func (*Reader) Read() Output { return Output{} }

func Read() {
	_ = ReleaseValues{}
	_ = unrelatedValue{}
	_ = splitRoot{}
	_ = plainRoot{}
	_ = schemaConstant
	_ = schemaVariable
	_ = movableRoot{}
	_ = BodyOnly{}
	_ = retainedDetail{}
	_ = Shared{}
	_ = Unrelated{}
	_ = readPrivate()
}

func readPrivate() PrivateResult { return PrivateResult{} }
