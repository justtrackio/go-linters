package orders_test

import "database/sql"

type Fixture interface{ Connection() *sql.DB }
