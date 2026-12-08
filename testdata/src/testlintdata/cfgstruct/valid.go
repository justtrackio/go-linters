package cfgstruct

import "github.com/justtrackio/gosoline/pkg/cfg"

type ImportOptions struct {
	Bucket string `cfg:"bucket"`
	Prefix string `cfg:"prefix"`
}

func StructReplacement(config cfg.Config) error {
	var options ImportOptions

	return config.UnmarshalKey("invoice_import", &options)
}

func SameKey(config cfg.Config) {
	const key = "server.host"
	_, _ = config.GetString(key)
	_, _ = config.GetString("server."+"host", "fallback")
	_, _ = config.Get(key)
}

func DifferentReceivers(first, second cfg.Config) {
	_, _ = first.GetString("server.host")
	_, _ = second.GetInt("server.port")
}

func DifferentPrefixes(config cfg.Config) {
	_, _ = config.GetString("server.host")
	_, _ = config.GetString("database.host")
	_, _ = config.GetString("serverless.host")
}

func NoDottedParent(config cfg.Config) {
	_, _ = config.GetString("host")
	_, _ = config.GetInt("port")
	_, _ = config.GetString("server")
	_, _ = config.GetString("server.host")
	_, _ = config.GetString(".hidden")
	_, _ = config.GetString(".other")
	_, _ = config.GetString("trailing.")
	_, _ = config.GetString("trailing.host")
}

func DynamicKeys(config cfg.Config, key string) {
	prefix := "server."
	_, _ = config.GetString(key)
	_, _ = config.GetString(prefix + "port")
	_, _ = config.GetString("server.host")
}

func GenericReaders(config cfg.Config) {
	_, _ = cfg.GetDefaults[ImportOptions](config)
	_, _ = cfg.GetSettings[ImportOptions](config, "invoice_import.bucket")
	_, _ = cfg.GetSettings[ImportOptions](config, "invoice_import.prefix")
}

type Unrelated interface {
	GetString(string, ...string) (string, error)
}

func OtherGetString(config Unrelated) {
	_, _ = config.GetString("server.host")
	_, _ = config.GetString("server.port")
}

func SeparateFirst(config cfg.Config) {
	_, _ = config.GetString("server.host")
}

func SeparateSecond(config cfg.Config) {
	_, _ = config.GetInt("server.port")
}

func ReceiverAliasesRemainSeparate(config cfg.Config) {
	alias := config
	_, _ = config.GetString("server.host")
	_, _ = alias.GetInt("server.port")
}

func BoundMethodValues(config cfg.Config) {
	read := config.GetString
	_, _ = read("server.host")
	_, _ = read("server.port")
}
