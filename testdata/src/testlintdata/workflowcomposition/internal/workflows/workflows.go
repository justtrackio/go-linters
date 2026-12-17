package workflows

type Get struct {
	*List // want "workflow Get depends on workflow List; extract the shared operation into a service"
}

type List struct{}

func NewList() interface{ Execute() } { return List{} }

func (Get) Execute() {
	NewList().Execute() // want "workflow Get depends on workflow List"
}

func (List) Execute() {}
