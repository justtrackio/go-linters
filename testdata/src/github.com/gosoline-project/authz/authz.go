package authz

func Decorate(authorizer, policy, handler any) any { return handler }

type Pretender struct{}

func (Pretender) Decorate(authorizer, policy, handler any) any { return handler }
