package billing

type Service[T any] struct{ value T }

func (s Service[T]) Value() T { return s.value }
func (s *Service[T]) Set(v T) { s.value = v }
