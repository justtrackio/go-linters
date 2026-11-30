package mock

// Mock and Call provide the subset of Testify's API used by the fixtures.
type Mock struct{}

type Call struct{}

func (m *Mock) On(methodName string, arguments ...interface{}) *Call {
	return &Call{}
}

func (m *Mock) Called(arguments ...interface{}) Arguments {
	return nil
}

func (m *Mock) AssertExpectations(t TestingT) bool {
	return true
}

type TestingT interface {
	Logf(format string, args ...interface{})
	Errorf(format string, args ...interface{})
	FailNow()
}

type Arguments []interface{}

func (args Arguments) Get(index int) interface{} {
	return args[index]
}

func (c *Call) Return(returnArguments ...interface{}) *Call {
	return c
}
