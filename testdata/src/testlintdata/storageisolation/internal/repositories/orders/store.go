package orders

import "database/sql"

func count(db *sql.DB) *sql.Row {
	return db.QueryRow("SELECT COUNT(*) FROM orders")
}
