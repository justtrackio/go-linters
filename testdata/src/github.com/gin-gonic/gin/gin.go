package gin

type Context struct{}

type HandlerFunc func(*Context)

type IRoutes interface {
	GET(string, ...HandlerFunc) IRoutes
}

type RouterGroup struct{}

func (g *RouterGroup) GET(string, ...HandlerFunc) IRoutes { return g }

type Engine struct{ RouterGroup }
