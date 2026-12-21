package authz

func Decorate[H any](authorizer, policy any, handler H, options ...any) H { return handler }

type Pretender struct{}

func (Pretender) Decorate(authorizer, policy, handler any) any { return handler }
