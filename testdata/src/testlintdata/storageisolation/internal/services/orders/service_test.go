package orders

func seed(pool *Pool) {
	pool.Exec("INSERT INTO orders (id) VALUES (1)")
}
