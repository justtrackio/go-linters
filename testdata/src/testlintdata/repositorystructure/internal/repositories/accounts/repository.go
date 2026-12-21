package accounts

import db "database/sql"

type Repository interface {
	Extra
	Save(*db.Tx) error                     // want "Save exposes a storage type"
	Find() (map[int][]*transaction, error) // want "Find exposes a storage type"
	Run(Callback) error                    // want "Run exposes a storage type"
	Watch() <-chan Page[*db.Rows]          // want "Watch exposes a storage type"
	Subscribe(Listener)
}

type transaction = db.Tx
type Callback func(*transaction) error
type Page[T any] struct{ Item T }
type Listener func(Listener)
