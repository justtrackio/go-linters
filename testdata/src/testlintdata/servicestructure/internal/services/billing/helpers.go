package billing

type Options struct{}

func New[T any]() *Service[T] { return &Service[T]{} }
func Defaults() Options       { return Options{} }
