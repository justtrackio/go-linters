package declfilecheck

type CheckoutRequest struct { // want "type CheckoutRequest is used only by client.go"
	URL string
}
