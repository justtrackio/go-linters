package backend

import "database/sql"

type Driver interface{ Begin() (*sql.Tx, error) }
