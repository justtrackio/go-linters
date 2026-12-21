package appctx

import "context"

func Get[T any](ctx context.Context, key any) (T, error) {
	value, _ := ctx.Value(key).(T)
	return value, nil
}

func Provide[T any](ctx context.Context, key any, factory func() (T, error)) (T, error) {
	if value, ok := ctx.Value(key).(T); ok {
		return value, nil
	}

	return factory()
}
