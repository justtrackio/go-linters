package cfgstruct

import "github.com/justtrackio/gosoline/pkg/cfg"

var GlobalConfig cfg.Config

func ClosureBoundary(config cfg.Config) {
	_, _ = config.GetString("server.host")
	read := func() {
		_, _ = config.GetInt("server.port")
	}
	read()
}

func SeparateClosures(config cfg.Config) {
	first := func() { _, _ = config.GetString("server.host") }
	second := func() { _, _ = config.GetInt("server.port") }
	first()
	second()
}

func NestedClosureGroups(config cfg.Config) {
	_, _ = config.GetString("server.host")
	read := func() {
		_, _ = config.GetString("server.host")
		_, _ = config.GetInt("server.port") // want `UnmarshalKey\("server", &options\)`
	}
	_, _ = config.GetInt("server.port") // want `UnmarshalKey\("server", &options\)`
	read()
}

var Initializer = func() int {
	_, _ = GlobalConfig.GetString("server.host")
	_, _ = GlobalConfig.GetInt("server.port") // want `UnmarshalKey\("server", &options\)`

	return 0
}()

func SeparateGlobalFirst() {
	_, _ = GlobalConfig.GetString("server.host")
}

func SeparateGlobalSecond() {
	_, _ = GlobalConfig.GetInt("server.port")
}
