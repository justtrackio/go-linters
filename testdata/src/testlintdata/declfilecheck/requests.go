package declfilecheck

type SharedRequest struct{}
type SoleRequest struct{} // want "type SoleRequest is used only by client.go"
