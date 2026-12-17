package orders

import (
	"testlintdata/workflowcomposition/internal/services"
	"testlintdata/workflowcomposition/internal/workflows"
)

type Get struct {
	list    *listAlias              // want "workflow Get depends on workflow List"
	steps   map[string][]*listAlias // want "workflow Get depends on workflow List"
	deps    dependencies            // want "workflow Get depends on workflow List"
	reader  Reader
	service services.List
	remote  workflows.List
	helper  helper
}

type (
	Reader       interface{ Execute() }
	List[T any]  struct{}
	listAlias    = List[int]
	dependencies struct {
		parent *dependencies
		other  *listAlias
	}
)

func (List[T]) Execute() {}
func (List[T]) load()    {}

func makeList() (*listAlias, error) { return new(listAlias), nil } // want "workflow Get depends on workflow List"

func NewGet() *Get {
	_, _ = makeList()
	return &Get{}
}

func (g *Get) Execute(other listAlias) {
	g.reader.Execute()
	g.service.Execute()
	g.remote.Execute()
	g.prepare()
	_ = NewGet()
	_ = new(Get)
	other.Execute()      // want "workflow Get depends on workflow List"
	other.load()         // want "workflow Get depends on workflow List"
	run := other.Execute // want "workflow Get depends on workflow List"
	run()
	_ = g.reader.Execute
	_ = g.service.Execute
	_ = &List[string]{} // want "workflow Get depends on workflow List"
	_ = new(listAlias)  // want "workflow Get depends on workflow List"
	var zero listAlias  // want "workflow Get depends on workflow List"
	var optional *listAlias
	var initialized listAlias = listAlias{} // want "workflow Get depends on workflow List"
	g.reader = &zero
	g.reader = optional
	g.reader = initialized
	g.helper.run()
}

func (*Get) prepare() {}

type helper struct{}

func (helper) run() { load(false) }

func load(retry bool) {
	if retry {
		load(false)
	}
	List[int]{}.load() // want "workflow Get depends on workflow List"
}
