package services

import "context"

func send(context.Context) {}
func log(...any)           {}

func Background() context.Context { return context.Background() }

func process(ctx context.Context, reset bool) {
	send(ctx)
	send(context.WithoutCancel(ctx))
	child, cancel := context.WithTimeout(ctx, 1)
	defer cancel()
	child, stop := context.WithCancel(child)
	defer stop()
	send(child)
	send(Background())
	log(context.Background())

	send(context.Background()) // want "context.Background"
	root := context.TODO()
	alias := root
	send(alias) // want "context.TODO"
	root = ctx
	send(root)
	if reset {
		root = context.Background()
		send(root) // want "context.Background"
	}
	send(root)
}

func derive(ctx context.Context) {
	ctx = context.Background()
	ctx, cancel := context.WithCancel(ctx) // want "context.Background"
	defer cancel()
	send(ctx)
}

func start() {
	send(context.Background())
}

func shadowed(ctx context.Context) {
	if ctx := true; ctx {
		send(context.Background())
	}
}
