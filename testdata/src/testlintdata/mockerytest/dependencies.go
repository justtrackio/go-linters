package mockerytest

type toolClient interface {
	CallTool(string)
	Close() error
}

type server struct{ client toolClient }

type payments interface{ Charge(int) }

type checkout struct{ provider payments }

func newCheckout(provider payments) checkout {
	return checkout{provider: provider}
}

type wallet int

func (w *wallet) Charge(amount int) { *w -= wallet(amount) }

type factory struct{}

func (factory) inject[T payments](provider T) checkout { return newCheckout(provider) }

func register[T payments](handler func(T)) {}

type liveWrapper struct{ payments }

func keep[T any](value T) T { return value }
