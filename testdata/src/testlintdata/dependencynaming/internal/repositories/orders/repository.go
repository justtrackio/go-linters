package orders

type Repository interface{ Save(int) error }
