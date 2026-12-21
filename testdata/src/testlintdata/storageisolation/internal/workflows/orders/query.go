package orders

import (
	"context"

	q "github.com/gosoline-project/sqlc"
	"github.com/gosoline-project/sqlr"
)

type Order struct{ sqlr.Entity[uint] }

func query(ctx context.Context, r sqlr.Repository[uint, Order], builder *sqlr.QueryBuilderSelect) {
	filter := q.Eq{"status": "open"}       // want "database operations"
	q.FromG[Order]("orders").Where(filter) // want "database operations"
	_ = q.FromG[Order]("orders")           // want "database operations"
	builder.Where(filter)                  // want "database operations"
	r.Count(ctx, builder)                  // want "database operations"
	_ = sqlr.NewQueryBuilderSelect()       // want "database operations"
}
