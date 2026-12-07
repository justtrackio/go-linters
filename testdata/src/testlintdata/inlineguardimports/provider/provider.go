package provider

import "testlintdata/inlineguardimports/value"

func Pair() (*value.Value, error) { return &value.Value{}, nil }

func Triple[T any](item T) (T, *value.Value, error) {
	return item, &value.Value{}, nil
}

func Composite[T any](item T) (struct {
	Key   T
	Value *value.Value
}, error) {
	return struct {
		Key   T
		Value *value.Value
	}{
		Key:   item,
		Value: &value.Value{},
	}, nil
}

type Duration int
