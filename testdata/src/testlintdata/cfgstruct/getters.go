package cfgstruct

import (
	"time"

	"github.com/justtrackio/gosoline/pkg/cfg"
)

func PaymentPattern(config cfg.Config) {
	_, _ = config.GetString("invoice_import.bucket", "invoices")
	_, _ = config.GetString("invoice_import.prefix", "incoming") // want `config struct.*config.UnmarshalKey\("invoice_import", &options\)`
	_, _ = config.GetString("invoice_import.region", "eu-central-1")
	_, _ = config.GetString("invoice_import.bucket", "other-default")
}

func MixedGetters(config cfg.Config) {
	_, _ = config.GetString("server.host", "localhost")
	_, _ = config.GetInt("server.port", 8080) // want `config struct.*UnmarshalKey\("server", &options\)`
	_, _ = config.GetBool("server.enabled", true)
	_, _ = config.GetDuration("server.timeout", time.Second)
	_, _ = config.GetFloat64("server.ratio", 0.5)
	_, _ = config.GetTime("server.start", time.Time{})
	_, _ = config.Get("server.anything", nil)
	_, _ = config.GetIntSlice("server.ports", []int{8080})
	_, _ = config.GetMsiSlice("server.backends", []map[string]any{})
	_, _ = config.GetStringMap("server.labels", map[string]any{})
	_, _ = config.GetStringMapString("server.headers", map[string]string{})
	_, _ = config.GetStringSlice("server.names", []string{})
}

func EveryGetter(config cfg.Config) {
	_, _ = config.Get("any.first")
	_, _ = config.Get("any.second") // want `UnmarshalKey\("any", &options\)`
	_, _ = config.GetBool("bool.first")
	_, _ = config.GetBool("bool.second") // want `UnmarshalKey\("bool", &options\)`
	_, _ = config.GetDuration("duration.first")
	_, _ = config.GetDuration("duration.second") // want `UnmarshalKey\("duration", &options\)`
	_, _ = config.GetInt("int.first")
	_, _ = config.GetInt("int.second") // want `UnmarshalKey\("int", &options\)`
	_, _ = config.GetIntSlice("ints.first")
	_, _ = config.GetIntSlice("ints.second") // want `UnmarshalKey\("ints", &options\)`
	_, _ = config.GetFloat64("float.first")
	_, _ = config.GetFloat64("float.second") // want `UnmarshalKey\("float", &options\)`
	_, _ = config.GetMsiSlice("maps.first")
	_, _ = config.GetMsiSlice("maps.second") // want `UnmarshalKey\("maps", &options\)`
	_, _ = config.GetStringMap("map.first")
	_, _ = config.GetStringMap("map.second") // want `UnmarshalKey\("map", &options\)`
	_, _ = config.GetStringMapString("strings.first")
	_, _ = config.GetStringMapString("strings.second") // want `UnmarshalKey\("strings", &options\)`
	_, _ = config.GetStringSlice("slice.first")
	_, _ = config.GetStringSlice("slice.second") // want `UnmarshalKey\("slice", &options\)`
	_, _ = config.GetTime("time.first")
	_, _ = config.GetTime("time.second") // want `UnmarshalKey\("time", &options\)`
}

func Constants(config cfg.Config) {
	const prefix = "service" + ".pool."
	const first = prefix + "size"
	_, _ = config.GetInt(first)
	_, _ = config.GetDuration(prefix + "timeout") // want `UnmarshalKey\("service.pool", &options\)`
}

func SharedAncestor(config cfg.Config) {
	_, _ = config.GetString("service.host")
	_, _ = config.GetInt("service.pool.size") // want `UnmarshalKey\("service", &options\)`
}

func WholeGroupPrefix(config cfg.Config) {
	_, _ = config.GetInt("service.pool.min")
	_, _ = config.GetInt("service.pool.max") // want `UnmarshalKey\("service", &options\)`
	_, _ = config.GetString("service.host")
	_, _ = config.GetBool("service.tls.enabled")
}

func OptionIsAlsoParent(config cfg.Config) {
	_, _ = config.Get("service.pool")
	_, _ = config.GetInt("service.pool.size") // want `UnmarshalKey\("service", &options\)`
}

func SegmentBoundary(config cfg.Config) {
	_, _ = config.GetString("service.pooling.name")
	_, _ = config.GetInt("service.pool.size") // want `UnmarshalKey\("service", &options\)`
}

func DistinctRoots(config cfg.Config) {
	_, _ = config.GetString("http.host")
	_, _ = config.GetString("db.host")
	_, _ = config.GetInt("db.port")   // want `UnmarshalKey\("db", &options\)`
	_, _ = config.GetInt("http.port") // want `UnmarshalKey\("http", &options\)`
}
