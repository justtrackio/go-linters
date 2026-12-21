package checkout

type Service struct{}

func (service *Service) Total(id int) int { return id }
