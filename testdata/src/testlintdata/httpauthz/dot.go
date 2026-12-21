package httpauthz

import (
	"github.com/gosoline-project/authz"
	. "github.com/gosoline-project/authz/httpserver"
	"github.com/gosoline-project/httpserver"
)

func dot(r *httpserver.Router) {
	r.GET("/dot", httpserver.Bind(authz.Decorate[any](nil, nil, nil)))
	// authz:exempt Public endpoint.
	r.GET("/dot-exempt", Exempt(raw))
}

type unrelated struct{}

func (unrelated) GET(string)     {}
func unrelatedRoute(u unrelated) { u.GET("not a route") }
