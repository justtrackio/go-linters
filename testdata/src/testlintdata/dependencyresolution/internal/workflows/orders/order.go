package orders

import (
	"context"
	"testlintdata/dependencyresolution/internal/clients/catalog"
	"testlintdata/dependencyresolution/internal/model/appctx"
	"testlintdata/dependencyresolution/internal/services/orders"

	registry "github.com/justtrackio/gosoline/pkg/appctx"
)

type Submit struct{ service *orders.Service } // want Submit:"workflow"

func NewSubmit() Submit { // want NewSubmit:"orders.NewSubmit"
	service, _ := orders.New()
	return Submit{service: service}
}

func BuildSubmit() *Submit { return &Submit{} } // want BuildSubmit:"orders.BuildSubmit"

func CreateSubmit() Submit { return Submit{} } // want CreateSubmit:"orders.CreateSubmit"

func (s *Submit) Execute(ctx context.Context) {
	registry.Get[int](ctx, "order") // want "appctx.Get"
	orders.New()                    // want "orders.New"
	orders.ForRequest()             // want "ForRequest.*orders.NewFromConfig"
	s.load(ctx, 1)                  // want "load.*appctx.Provide"
	s.service.Load(ctx)
}

func (s *Submit) load(ctx context.Context, retries int) {
	if retries > 0 {
		s.load(ctx, retries-1)
		return
	}

	catalog.Lookup(ctx)
}

type Reader interface {
	Load(context.Context)
}

type Fetch struct{ reader Reader } // want Fetch:"workflow"

func (f Fetch) Execute(ctx context.Context) {
	appctx.Get()
	appctx.Provide()
	f.reader.Load(ctx)
	orders.NewID()
	orders.ProvideID()
	generated()
	_ = func() { orders.New() }
}

type Executor interface {
	Execute(context.Context)
}

func NewFetch() Executor { return &Fetch{} } // want NewFetch:"orders.NewFetch"

func NewID() int { return 1 }

type Ping struct{}

func (Ping) Execute(context.Context) {}
