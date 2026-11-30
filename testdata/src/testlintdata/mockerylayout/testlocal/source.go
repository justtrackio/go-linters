package testlocal

type Repository interface { Save() }
type Alias = interface { Run() }
type NonInterface struct{}
