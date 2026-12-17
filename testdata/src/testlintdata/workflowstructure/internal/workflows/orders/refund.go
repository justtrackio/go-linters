package orders

import "context"

type Refund struct{} // want "declare NewRefund" "declare Execute"

func NewCancel() *Cancel                    { return &Cancel{} } // want "move NewCancel"
func (*Cancel) Execute(ctx context.Context) {}                   // want "move Execute"
