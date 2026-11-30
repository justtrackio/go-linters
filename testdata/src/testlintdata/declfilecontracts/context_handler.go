package declfilecontracts

type (
	contextHandlerFactory func() (contextHandler, error)
	contextHandler        interface{ Run() }
)

var contextHandlerFactories = map[string]contextHandlerFactory{
	"first":  newContextHandlerFirst,
	"second": newContextHandlerSecond,
}

type singleFactory func() (contextHandler, error) // want "type singleFactory is used only by client.go"

var single = map[string]singleFactory{ // want "var single is used only by client.go"
	"first": newContextHandlerFirst,
}

type duplicateFactory func() (contextHandler, error) // want "type duplicateFactory is used only by client.go"

var duplicate = map[string]duplicateFactory{ // want "var duplicate is used only by client.go"
	"first": newContextHandlerFirst,
	"again": newContextHandlerFirst,
}

type helperFactory func() (contextHandler, error) // want "type helperFactory is used only by client.go"

var helpers = map[string]helperFactory{ // want "var helpers is used only by client.go"
	"first":  contextHandlerFirst,
	"second": contextHandlerSecond,
}

type wrappedFactory func() (contextHandler, error) // want "type wrappedFactory is used only by client.go"

var wrapped = map[string]wrappedFactory{ // want "var wrapped is used only by client.go"
	"first":  newContextHandlerFirst,
	"second": func() (contextHandler, error) { return newContextHandlerSecond() },
}

var unnamed = map[string]func() (contextHandler, error){ // want "var unnamed is used only by client.go"
	"first":  newContextHandlerFirst,
	"second": newContextHandlerSecond,
}

type scalarFactory func() int // want "type scalarFactory is used only by client.go"

var scalars = map[string]scalarFactory{ // want "var scalars is used only by client.go"
	"first":  newScalarFirst,
	"second": newScalarSecond,
}

type concrete struct{}

type concreteFactory func() *concrete // want "type concreteFactory is used only by client.go"

var concretes = map[string]concreteFactory{ // want "var concretes is used only by client.go"
	"first":  newConcreteFirst,
	"second": newConcreteSecond,
}

var detachedFactories = map[string]detachedFactory{ // want "var detachedFactories is used only by client.go"
	"first":  newContextHandlerFirst,
	"second": newContextHandlerSecond,
}

type remoteFactory func() (remoteHandler, error) // want "type remoteFactory is used only by client.go"

var remoteFactories = map[string]remoteFactory{ // want "var remoteFactories is used only by client.go"
	"first":  newRemoteFirst,
	"second": newRemoteSecond,
}

type unrelated struct{} // want "type unrelated is used only by client.go"

var unrelatedValue = 1 // want "var unrelatedValue is used only by client.go"
