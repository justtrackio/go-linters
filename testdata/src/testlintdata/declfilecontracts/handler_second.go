package declfilecontracts

type secondHandler struct{}

func (*secondHandler) Run() {}

func newConcreteSecond() *concrete { return &concrete{} }

func newContextHandlerSecond() (contextHandler, error) { return &secondHandler{}, nil }
func contextHandlerSecond() (contextHandler, error)    { return &secondHandler{}, nil }
func newScalarSecond() int                             { return 2 }
func newRemoteSecond() (remoteHandler, error)          { return &secondHandler{}, nil }
