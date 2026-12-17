package orders

import "context"

type Store interface{ Delete() }

type Save struct {
	Store // want "only Execute.*Delete"
}

func NewSave() any                               { return Save{} }
func (Save) Execute(id int, ctx context.Context) {} // want "context.Context"

type Load struct{} // want "load.go"

func NewLoad() Load                      { return Load{} }
func (Load) Execute(ctx context.Context) {}
