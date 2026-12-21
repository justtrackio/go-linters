package catalog

type Client interface{ List() []string }
type Response struct{ Products []string }
