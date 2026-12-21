package orders

type Repository interface{ Save(int) error }

type MySQL struct{}

func (*MySQL) Save(int) error { return nil }
