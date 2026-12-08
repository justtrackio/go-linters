package cfg

import "time"

// Only the option-reading API is needed by these fixtures.
type Config interface {
	Get(key string, optionalDefault ...any) (any, error)
	GetBool(key string, optionalDefault ...bool) (bool, error)
	GetDuration(key string, optionalDefault ...time.Duration) (time.Duration, error)
	GetInt(key string, optionalDefault ...int) (int, error)
	GetIntSlice(key string, optionalDefault ...[]int) ([]int, error)
	GetFloat64(key string, optionalDefault ...float64) (float64, error)
	GetMsiSlice(key string, optionalDefault ...[]map[string]any) ([]map[string]any, error)
	GetString(key string, optionalDefault ...string) (string, error)
	GetStringMap(key string, optionalDefault ...map[string]any) (map[string]any, error)
	GetStringMapString(key string, optionalDefault ...map[string]string) (map[string]string, error)
	GetStringSlice(key string, optionalDefault ...[]string) ([]string, error)
	GetTime(key string, optionalDefault ...time.Time) (time.Time, error)
	UnmarshalKey(key string, output any, defaults ...UnmarshalDefaults) error
}

// The defaults callback internals are not used by the fixtures.
type UnmarshalDefaults func()

type GosoConf interface {
	Config
}

func GetDefaults[T any](Config, ...UnmarshalDefaults) (T, error) {
	var result T

	return result, nil
}

func GetSettings[T any](Config, string, ...UnmarshalDefaults) (T, error) {
	var result T

	return result, nil
}
