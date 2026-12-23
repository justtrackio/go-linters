package mockerytest

import (
	"github.com/stretchr/testify/mock"
	"testlintdata/mockerytest/mocks"
)

type TestHelper struct { // want "handwritten Testify mock"
	mock.Mock
}

func (m *TestHelper) Charge(amount int) { m.Called(amount) }

func (m *GeneratedHelper) Charge(amount int) { m.Called(amount) }

func checkouts() {
	account := new(ledger)
	newCheckout(account)
	newCheckout(new(ledger))

	newCheckout(new(wallet))
	newCheckout(new(GeneratedHelper))
	newCheckout(new(TestHelper)) // Already reported as a handwritten Testify mock.
}

func expectations(raw *mock.Mock, generated *mocks.Repository, fake PlainFake, lookalike *Lookalike) {
	raw.On("Lookup", "key") // want "typed EXPECT"
	generated.On("Lookup", "key") // want "typed EXPECT"
	generated.Mock.On("Lookup", "key") // want "typed EXPECT"

	methodExpression := (*mock.Mock).On // want "typed EXPECT"
	methodExpression(raw, "Lookup", "key")

	generated.EXPECT().Lookup("key").Return("value")
	fake.On("Lookup", "key")
	lookalike.On("Lookup", "key")
}
