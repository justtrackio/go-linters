package mockerytest

import "github.com/stretchr/testify/mock"

type MockAlias = mock.Mock
type MockPointerAlias = *mock.Mock

type Embedded struct { // want "generate Embedded with Mockery instead of using a handwritten Testify mock"
	mock.Mock
}

type EmbeddedPointer struct { // want "generate EmbeddedPointer with Mockery instead of using a handwritten Testify mock"
	*mock.Mock
}

type EmbeddedAlias struct { // want "generate EmbeddedAlias with Mockery instead of using a handwritten Testify mock"
	MockAlias
}

type EmbeddedPointerAlias struct { // want "generate EmbeddedPointerAlias with Mockery instead of using a handwritten Testify mock"
	MockPointerAlias
}

type Named struct { // want "generate Named with Mockery instead of using a handwritten Testify mock"
	state mock.Mock
}

type NamedPointer struct { // want "generate NamedPointer with Mockery instead of using a handwritten Testify mock"
	state *mock.Mock
}

type NamedAliases struct { // want "generate NamedAliases with Mockery instead of using a handwritten Testify mock"
	value MockAlias
	pointer MockPointerAlias
}

type (
	Grouped struct { // want "generate Grouped with Mockery instead of using a handwritten Testify mock"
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
func (PlainFake) AssertExpectations() bool { return true }

func productionExpectations(m *mock.Mock) {
	m.On("Lookup", "key")
}
