package declfilecontracts

type detachedFactory func() (contextHandler, error) // want "type detachedFactory is used only by client.go"

type remoteHandler interface{ Run() }
