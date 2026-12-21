package model

import (
	"database/sql"

	"github.com/gosoline-project/sqlr"
)

type Order struct {
	sqlr.Entity[uint]
	Note sql.NullString
}

func (o Order) load(tx *sql.Tx) error {
	id := o.GetId()
	return tx.QueryRow("SELECT note FROM orders WHERE id = ?", id).Scan(&o.Note) // want "database operations"
}
