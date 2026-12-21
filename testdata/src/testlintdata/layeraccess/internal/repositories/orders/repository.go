package orders

import "io"

type Repository interface {
	io.Closer
	Save() error
}
