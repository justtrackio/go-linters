package services

type Get struct{ List }
type List struct{}

func (List) Execute() {}
