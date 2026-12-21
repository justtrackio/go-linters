package accounts

import (
	"database/sql"
	"database/sql/driver"
)

type Options struct{ Tx *sql.Tx }

type accessor interface {
	Next() accessor
	Tx() *sql.Tx
}

type cursor interface{ Next() cursor }

type Extra interface {
	Update(...*sql.TxOptions)  // want "Update exposes a storage type"
	SaveWith(Options) error    // want "SaveWith exposes a storage type"
	Begin() (driver.Tx, error) // want "Begin exposes a storage type"
	With(accessor)             // want "With exposes a storage type"
	Resume(cursor)
}

type Export interface {
	Stream(func() *sql.Rows) // want "Stream exposes a storage type"
}

type Limited[T interface{ *sql.Tx | *sql.Rows }] interface {
	Bind(T) error // want "Bind exposes a storage type"
}
