package orders

import (
	"context"
	db "database/sql"
	"database/sql/driver"
	"errors"

	"github.com/gosoline-project/sqlc"
	"github.com/gosoline-project/sqlr"
)

type (
	Pool  = db.DB
	Store struct{ *Pool }
)

type Repository interface {
	ExecContext(context.Context, string) error
	Count(context.Context) (int, error)
}

func Provide(ctx context.Context) (sqlc.Client, error) {
	return sqlc.ProvideClient(ctx, nil, nil, "orders")
}

func update(ctx context.Context, store Store, client sqlc.Client, repo Repository) {
	store.SetMaxOpenConns(2)
	store.ExecContext(ctx, "DELETE FROM orders") // want "database operations"
	(*db.DB).BeginTx(store.Pool, ctx, nil)       // want "database operations"
	client.Exec(ctx, "DELETE FROM orders")       // want "database operations"
	client.Q()                                   // want "database operations"
	repo.ExecContext(ctx, "cancel")
	_, err := repo.Count(ctx)
	_ = errors.Is(err, sqlr.ErrNotFound)
}

func commit(tx driver.Tx, filter sqlc.JsonFilter) {
	filter.ToExpression() // want "database operations"
	tx.Commit()           // want "database operations"
}
