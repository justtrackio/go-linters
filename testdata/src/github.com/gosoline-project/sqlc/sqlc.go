package sqlc

import (
	"context"
	"database/sql"
)

type Querier interface {
	Exec(context.Context, string, ...any) (sql.Result, error)
}

type Client interface {
	Querier
	Q() *QueryBuilder
}

type client struct{ Client }

func ProvideClient(context.Context, any, any, string) (*client, error) { return nil, nil }

type (
	Eq                         map[string]any
	QueryBuilder               struct{}
	SelectQueryBuilderG[T any] struct{}
)

func FromG[T any](string) *SelectQueryBuilderG[T]                           { return nil }
func (q *SelectQueryBuilderG[T]) Where(any, ...any) *SelectQueryBuilderG[T] { return q }

type (
	Expression struct{}
	JsonFilter struct{}
)

func (JsonFilter) ToExpression() Expression { return Expression{} }
