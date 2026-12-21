package sqlr

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("entity not found")

type Entity[K any] struct{ Id K }

func (e Entity[K]) GetId() K { return e.Id }

type Repository[K, E any] interface {
	Count(context.Context, *QueryBuilderSelect) (int, error)
}

type QueryBuilderSelect struct{}

func NewQueryBuilderSelect() *QueryBuilderSelect                    { return &QueryBuilderSelect{} }
func (q *QueryBuilderSelect) Where(any, ...any) *QueryBuilderSelect { return q }
