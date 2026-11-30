package mockerytest

import "github.com/stretchr/testify/mock"

type MockPointerAlias = *mock.Mock

type Embedded struct { // want "handwritten Testify mock"
	mock.Mock
}

type NamedPointerAlias struct { // want "handwritten Testify mock"
	state MockPointerAlias
}

type (
	Grouped struct { // want "handwritten Testify mock"
		mock.Mock
	}
	PlainFake struct{}
)

// A defined type is not the Testify mock type, even if its underlying type is identical.
type DefinedMock mock.Mock

type NotTestify struct {
	state DefinedMock
}

// Matching type and method names alone do not make this a Testify mock.
type Mock struct{}

func (*Mock) On(string, ...interface{}) {}

type Lookalike struct {
	Mock
}

func (PlainFake) On(string, ...interface{}) {}

func productionExpectations(m *mock.Mock) {
	m.On("Lookup", "key")
}
