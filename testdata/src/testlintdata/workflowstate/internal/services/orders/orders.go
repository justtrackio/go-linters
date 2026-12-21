package orders

type Service struct{ count int }

func (s *Service) Execute() { s.count++ }
