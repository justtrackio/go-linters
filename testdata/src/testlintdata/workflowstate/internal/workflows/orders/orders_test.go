package orders

type Fake struct{ count int }

func (w *Fake) Execute() { w.count++ }
