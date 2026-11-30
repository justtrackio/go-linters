package declfileregistry

type Builder interface {
	Build() string
}

type Local struct{}

func NewLocal() Builder      { return &Local{} }
func (*Local) Build() string { return "local" }

type Remote struct{}

func NewRemote() Builder      { return &Remote{} }
func (*Remote) Build() string { return "remote" }

type Factory func() Builder

var factories = map[string]Factory{
	"local":  NewLocal,
	"remote": NewRemote,
}

var inlineFactories = map[string]func() Builder{
	"local":  NewLocal,
	"remote": NewRemote,
}

type SingleFactory func() Builder // want "type SingleFactory is used only by client.go"

var singleFactory = map[string]SingleFactory{ // want "var singleFactory is used only by client.go"
	"local": NewLocal,
}

var repeatedFactory = map[string]func() Builder{ // want "var repeatedFactory is used only by client.go"
	"one": NewLocal,
	"two": NewLocal,
}

type MixedFactory func() Builder

var mixedFactories = map[string]MixedFactory{
	"local":  NewLocal,
	"remote": NewElsewhere,
}

func localBuilder() Builder  { return &Local{} }
func remoteBuilder() Builder { return &Remote{} }

var helpers = map[string]func() Builder{ // want "var helpers is used only by client.go"
	"local":  localBuilder,
	"remote": remoteBuilder,
}

var instances = map[string]Builder{ // want "var instances is used only by client.go"
	"local":  NewLocal(),
	"remote": NewRemote(),
}

var factorySlice = []func() Builder{NewLocal, NewRemote} // want "var factorySlice is used only by client.go"

var wrappedFactories = map[string]func() Builder{ // want "var wrappedFactories is used only by client.go"
	"local":  NewLocal,
	"remote": func() Builder { return NewRemote() },
}

type Unrelated struct{} // want "type Unrelated is used only by client.go"

var unrelated = 1 // want "var unrelated is used only by client.go"
