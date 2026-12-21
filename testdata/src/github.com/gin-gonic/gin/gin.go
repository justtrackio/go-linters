package gin

import (
	"context"
	"net/http"
)

type Context struct {
	context.Context
	Request *http.Request
}

type HandlerFunc func(*Context)

type IRoutes interface {
	GET(string, ...HandlerFunc) IRoutes
}

type RouterGroup struct{}

func (g *RouterGroup) GET(string, ...HandlerFunc) IRoutes { return g }

type Engine struct{ RouterGroup }
