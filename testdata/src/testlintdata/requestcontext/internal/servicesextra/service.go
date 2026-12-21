package servicesextra

import "context"

func process(ctx context.Context, send func(context.Context)) {
	send(context.Background())
}
