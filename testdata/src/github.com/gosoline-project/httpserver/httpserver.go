package httpserver

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
)

type (
	Router              struct{}
	RegisterFactoryFunc func()
)

func (*Router) GET(string, ...gin.HandlerFunc)                                      {}
func (*Router) POST(string, ...gin.HandlerFunc)                                     {}
func (*Router) PUT(string, ...gin.HandlerFunc)                                      {}
func (*Router) DELETE(string, ...gin.HandlerFunc)                                   {}
func (*Router) PATCH(string, ...gin.HandlerFunc)                                    {}
func (*Router) OPTIONS(string, ...gin.HandlerFunc)                                  {}
func (*Router) Handle(string, string, ...gin.HandlerFunc)                           {}
func (*Router) HandleWith(RegisterFactoryFunc)                                      {}
func (r *Router) Group(string) *Router                                              { return r }
func (*Router) Use(...gin.HandlerFunc)                                              {}
func With[H any](factory func() *H, register func(*Router, *H)) RegisterFactoryFunc { return nil }
func RunServers(any)                                                                {}
func Bind(any, ...any) gin.HandlerFunc                                              { return nil }

func BindR[I, O any](func(context.Context, *http.Request, *I) (O, error), ...any) gin.HandlerFunc {
	return nil
}

func BindNR[O any](func(context.Context, *http.Request) (O, error)) gin.HandlerFunc { return nil }
func BindN[O any](func(context.Context) (O, error)) gin.HandlerFunc                 { return nil }

type SseWriter struct{}

func BindSseNR(func(context.Context, *http.Request, *SseWriter) error) gin.HandlerFunc { return nil }

type Pretender struct{}

func (Pretender) Bind(any) gin.HandlerFunc { return nil }
