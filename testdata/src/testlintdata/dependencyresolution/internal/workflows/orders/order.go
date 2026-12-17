package orders

import (
	"context"
	"testlintdata/dependencyresolution/internal/model/appctx"
	"testlintdata/dependencyresolution/internal/services/orders"

	registry "github.com/justtrackio/gosoline/pkg/appctx"
)

type Submit struct{ service *orders.Service }

func NewSubmit() Submit { // want NewSubmit:"orders.New"
	service, _ := orders.New()
	return Submit{service: service}
}

func (s *Submit) Execute(ctx context.Context) { // want Execute:"appctx.Get|orders.New|appctx.Provide"
	registry.Get[int](ctx, "order") // want "appctx.Get"
	orders.New()                    // want "orders.New"
	orders.ForRequest()             // want "ForRequest.*orders.NewFromConfig"
	s.load(ctx, 1)                  // want "load.*appctx.Provide"
}

func (s *Submit) load(ctx context.Context, retries int) {
	if retries > 0 {
		s.load(ctx, retries-1)
		return
	}

	s.service.Load(ctx)
}

type Reader interface {
	Load(context.Context)
}

type Fetch struct{ reader Reader }

func (f Fetch) Execute(ctx context.Context) {
	appctx.Get()
	appctx.Provide()
	f.reader.Load(ctx)
	orders.NewID()
	orders.ProvideID()
	generated()
	_ = func() { orders.New() }
}
