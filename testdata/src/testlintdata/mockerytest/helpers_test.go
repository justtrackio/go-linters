package mockerytest

import "io"

type recordingClient struct { // want "replace handwritten test double recordingClient for .*toolClient with Mockery; .*nolint.*is ok if there is an explicit justified reason for the handwritten mock"
	toolClient
	calls []string
}

func (c *recordingClient) CallTool(name string) {
	c.calls = append(c.calls, name)
	c.toolClient.CallTool(name)
}

func recordingServer(client toolClient) server {
	return server{client: &recordingClient{toolClient: client}}
}

type ledger []int // want "replace handwritten test double ledger for .*payments with Mockery"

func (l *ledger) Charge(amount int) { *l = append(*l, amount) }

type closeFunc func() error // want "replace handwritten test double closeFunc for .*Closer with Mockery"

func (f closeFunc) Close() error { return f() }

var _ io.Closer = closeFunc(nil)

// Matching payments is not enough: this helper only serves a test interface.
type testAccount interface{ Charge(int) }

type chargeCount int

func (c *chargeCount) Charge(int) { *c++ }

var _ testAccount = new(chargeCount)

type toolFixture struct{ toolClient }

var _ any = toolFixture{}

// A stub can rely entirely on promoted interface methods.
type unusedPayments struct{ payments } // want "replace handwritten test double unusedPayments for payments with Mockery"

var _ payments = unusedPayments{}

// The label is test-specific, but all payments behavior comes from wallet.
type walletFixture struct {
	*wallet
	label string
}

func (f walletFixture) Label() string { return f.label }

var _ payments = walletFixture{}

type batch []payments

func (b batch) Len() int { return len(b) }

type switchProvider struct{} // want "replace handwritten test double switchProvider for payments with Mockery"

func (switchProvider) Charge(int) {}

func checkoutCases(pair func() (map[string]int, string), consume func(...payments)) {
	delete(pair())
	switch {
	case newCheckout(switchProvider{}).provider != nil:
		consume(batch{}...)
	}
}

type returnedProvider struct{} // want "replace handwritten test double returnedProvider for payments with Mockery"

func (returnedProvider) Charge(int) {}

func providerResult(load func() (returnedProvider, error)) (payments, error) {
	return load()
}

type genericProvider struct{ payments } // want "replace handwritten test double genericProvider for payments with Mockery"

type explicitProvider struct{ payments } // want "replace handwritten test double explicitProvider for payments with Mockery"

type wrappedFixture struct{ liveWrapper }

func (wrappedFixture) Label() string { return "fixture" }

func genericCalls[Y ~func(int) bool](seq func(Y)) {
	var amount int
	for amount = range seq {
		factory.inject(factory{}, genericProvider{}).provider.Charge(amount)
	}

	newCheckout(keep[payments](explicitProvider{}))
	newCheckout(wrappedFixture{})
	register(func(*chargeCount) {})
}
