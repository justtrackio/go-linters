package missing // want "declare a Repository interface"

type Reader interface{ Load() error }
