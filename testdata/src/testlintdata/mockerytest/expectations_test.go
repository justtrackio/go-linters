package mockerytest

import (
	"github.com/stretchr/testify/mock"
	"testlintdata/mockerytest/mocks"
)

type TestHelper struct { // want "generate TestHelper with Mockery instead of using a handwritten Testify mock"
	mock.Mock
}

func expectations(raw *mock.Mock, generated *mocks.Repository, handwritten *TestHelper, fake PlainFake, lookalike *Lookalike) {
	raw.On("Lookup", "key") // want "^use Mockery's typed EXPECT[(][)] methods instead of Testify Mock[.]On$"
	generated.On("Lookup", "key") // want "^use Mockery's typed EXPECT[(][)] methods instead of Testify Mock[.]On$"
	generated.Mock.On("Lookup", "key") // want "^use Mockery's typed EXPECT[(][)] methods instead of Testify Mock[.]On$"
	handwritten.On("Lookup", "key") // want "^use Mockery's typed EXPECT[(][)] methods instead of Testify Mock[.]On$"

	methodValue := raw.On // want "^use Mockery's typed EXPECT[(][)] methods instead of Testify Mock[.]On$"
	methodValue("Lookup", "key")
	promotedValue := generated.On // want "^use Mockery's typed EXPECT[(][)] methods instead of Testify Mock[.]On$"
	promotedValue("Lookup", "key")
	methodExpression := (*mock.Mock).On // want "^use Mockery's typed EXPECT[(][)] methods instead of Testify Mock[.]On$"
	methodExpression(raw, "Lookup", "key")
	promotedExpression := (*mocks.Repository).On // want "^use Mockery's typed EXPECT[(][)] methods instead of Testify Mock[.]On$"
	promotedExpression(generated, "Lookup", "key")

	generated.EXPECT().Lookup("key").Return("value")
	generated.AssertExpectations(nil)
	fake.On("Lookup", "key")
	lookalike.On("Lookup", "key")
	fake.AssertExpectations()
}
