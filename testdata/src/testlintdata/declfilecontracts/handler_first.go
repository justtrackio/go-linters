package declfilecontracts

type firstHandler struct{}

func (*firstHandler) Run() {}

func newConcreteFirst() *concrete { return &concrete{} }

func newContextHandlerFirst() (contextHandler, error) { return &firstHandler{}, nil }
func contextHandlerFirst() (contextHandler, error)    { return &firstHandler{}, nil }
func newScalarFirst() int                             { return 1 }
func newRemoteFirst() (remoteHandler, error)          { return &firstHandler{}, nil }
