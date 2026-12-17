package lookup

type Service interface{ Lookup() string }
type ID string
type entry struct{}
type Alias = entry
