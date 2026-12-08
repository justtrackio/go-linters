package cfgstruct

import goso "github.com/justtrackio/gosoline/pkg/cfg"

func AliasedAndParenthesized(config goso.Config) {
	_, _ = config.GetString("invoice_import.bucket")
	_, _ = config.GetString("invoice_import.prefix") // want `UnmarshalKey\("invoice_import", &options\)`
}

func MethodExpressions(config goso.Config) {
	_, _ = goso.Config.GetString(config, "server.host", "localhost")
	_, _ = goso.Config.GetInt(config, "server.port", 8080) // want `UnmarshalKey\("server", &options\)`
	_, _ = config.GetBool("server.enabled")
}

func EmbeddedConfigInterface(config goso.GosoConf) {
	_, _ = config.GetString("server.host")
	_, _ = goso.GosoConf.GetInt(config, "server.port") // want `UnmarshalKey\("server", &options\)`
}

type Service struct {
	Primary   goso.Config
	Secondary goso.Config
}

func DistinctFields(service Service) {
	_, _ = service.Primary.GetString("server.host")
	_, _ = service.Secondary.GetString("server.port")
}

func DistinctFieldOwners(first, second Service) {
	_, _ = first.Primary.GetString("server.host")
	_, _ = second.Primary.GetString("server.port")
}

func SameField(service *Service) {
	_, _ = service.Primary.GetString("server.host")
	_, _ = (*service).Primary.GetInt("server.port") // want `UnmarshalKey\("server", &options\)`
	_, _ = goso.Config.GetBool(service.Primary, "server.enabled")
}

type Nested struct {
	First  Service
	Second Service
}

func NestedFields(service Nested) {
	_, _ = service.First.Primary.GetString("server.host")
	_, _ = service.Second.Primary.GetString("server.port")
	_, _ = service.First.Secondary.GetString("server.region")
	_, _ = service.First.Primary.GetInt("server.port") // want `UnmarshalKey\("server", &options\)`
}

type Embedded struct {
	Service
}

func PromotedField(service Embedded) {
	_, _ = service.Primary.GetString("server.host")
	_, _ = service.Service.Primary.GetInt("server.port") // want `UnmarshalKey\("server", &options\)`
}

func Shadowed(config goso.Config, other goso.Config) {
	_, _ = config.GetString("server.host")
	{
		config := other
		_, _ = config.GetString("server.port")
	}
}

func ShadowedFields(service Service, other Service) {
	_, _ = service.Primary.GetString("server.host")
	{
		service := other
		_, _ = service.Primary.GetString("server.port")
	}
}

func ShadowedGroups(config goso.Config, other goso.Config) {
	_, _ = config.GetString("server.host")
	{
		config := other
		_, _ = config.GetString("server.host")
		_, _ = config.GetInt("server.port") // want `UnmarshalKey\("server", &options\)`
	}
	_, _ = config.GetInt("server.port") // want `UnmarshalKey\("server", &options\)`
}

type EmbeddedConfig struct {
	goso.Config
	Other goso.Config
}

func PromotedConfig(config EmbeddedConfig) {
	_, _ = config.GetString("server.host")
	_, _ = config.Other.GetString("server.host")
	_, _ = config.Config.GetInt("server.port") // want `UnmarshalKey\("server", &options\)`
	_, _ = EmbeddedConfig.GetBool(config, "server.enabled")
}

func DistinctPromotedConfigs(first, second EmbeddedConfig) {
	_, _ = first.GetString("server.host")
	_, _ = second.GetString("server.port")
}

func InterfaceMethodExpression(config EmbeddedConfig) {
	_, _ = goso.Config.GetString(config, "server.host")
	_, _ = config.Other.GetInt("server.port")
	_, _ = config.GetInt("server.port") // want `UnmarshalKey\("server", &options\)`
	_, _ = config.Config.GetBool("server.enabled")
}

func ConfigAndKey(config goso.Config) (goso.Config, string) {
	return config, "server.host"
}

func ConfigKeyAndDefault(config goso.Config) (goso.Config, string, string) {
	return config, "server.host", "localhost"
}

func TupleMethodArguments(config goso.Config) {
	_, _ = goso.Config.GetString(ConfigAndKey(config))
	_, _ = goso.Config.GetString(ConfigKeyAndDefault(config))
	_, _ = config.GetString("server.host")
	_, _ = config.GetInt("server.port") // want `UnmarshalKey\("server", &options\)`
}

type PointerToEmbedded *EmbeddedConfig

func ConcreteMethodExpression(config PointerToEmbedded) {
	_, _ = (*EmbeddedConfig).GetString(config, "server.host")
	_, _ = (*EmbeddedConfig).GetInt(config, "server.port") // want `UnmarshalKey\("server", &options\)`
}
