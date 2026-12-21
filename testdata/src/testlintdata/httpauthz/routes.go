package httpauthz

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/gosoline-project/authz"
	auth "github.com/gosoline-project/authz/httpserver"
	hs "github.com/gosoline-project/httpserver"
)

var shadowAuthorizer any

func raw(*gin.Context)                     {}
func makeHandler() *int                    { return nil }
func otherFactory() hs.RegisterFactoryFunc { return nil }
func register(*hs.Router, *int)            {}
func GET(string, ...gin.HandlerFunc)       {}

type fakeAuthz struct{}

func (fakeAuthz) Decorate(a, p, h any) any { return h }

type fakeHTTPServer struct{}

func (fakeHTTPServer) Bind(any) gin.HandlerFunc               { return nil }
func (fakeHTTPServer) Exempt(gin.HandlerFunc) gin.HandlerFunc { return nil }

func wrap(h gin.HandlerFunc) gin.HandlerFunc { return h }

func routes(r *hs.Router) {
	hs.RunServers(nil)
	// authz:exempt Public deferred route.
	defer r.GET("/deferred", auth.Exempt(raw))

	group := r.Group("/v1").Group("")
	group.Use(raw)
	group.GET("/a", hs.Bind(authz.Decorate[any](nil, nil, nil)))
	group.POST("/shadow", hs.Bind(authz.Decorate[any](shadowAuthorizer, nil, nil), nil))
	group.Handle("GET", "/c", hs.Bind(authz.Decorate[any](nil, nil, nil)))
	// authz:exempt Public with an explicit type.
	group.GET("/typed-exempt", auth.Exempt[gin.HandlerFunc](raw))
	// authz:exempt Public health check.
	group.DELETE("/public", auth.Exempt(raw))
	// authz:exempt Public parenthesized route.
	( /* Preserve the parentheses through gofmt. */ group.GET("/public-parens", auth.Exempt(raw)))
	group.GET("/call-comment",
		// authz:exempt Public endpoint.
		auth.Exempt(raw),
	)
	group.GET("/parens", hs.Bind(authz.Decorate[any](nil, nil, nil)))
	group.HandleWith(hs.With[int](makeHandler, func(r *hs.Router, h *int) {
		// authz:exempt Public nested endpoint.
		r.GET("/nested", auth.Exempt(raw))
	}))
	GET("unrelated", raw)

	r.GET("/raw", raw)                                                                           // want "exactly one direct"
	r.GET("/unbound", authz.Decorate[any](nil, nil, raw).(gin.HandlerFunc))                      // want "exactly one direct"
	r.GET("/undecorated", hs.Bind(raw))                                                          // want "exactly one direct"
	r.GET("/wrong-nesting", wrap(hs.Bind(authz.Decorate[any](nil, nil, nil))))                   // want "exactly one direct"
	r.GET("/fake-bind", (fakeHTTPServer{}).Bind(authz.Decorate[any](nil, nil, nil)))             // want "exactly one direct"
	r.GET("/fake-decorate", hs.Bind((fakeAuthz{}).Decorate(nil, nil, nil)))                      // want "exactly one direct"
	r.GET("/fake-exempt", (fakeHTTPServer{}).Exempt(raw))                                        // want "exactly one direct"
	r.GET("/same-package-bind-method", (hs.Pretender{}).Bind(authz.Decorate[any](nil, nil, nil))) // want "exactly one direct"
	r.GET("/same-package-decorate-method", hs.Bind((authz.Pretender{}).Decorate(nil, nil, nil))) // want "exactly one direct"
	r.GET("/same-package-exempt-method", (auth.Pretender{}).Exempt(raw))                         // want "exactly one direct"
	r.GET("/missing", auth.Exempt(raw))                                                          // want "authz:exempt <reason>"
	// authz:exempt
	r.GET("/empty", auth.Exempt(raw)) // want "authz:exempt <reason>"
	// authz:exempt
	r.GET("/whitespace", auth.Exempt(raw)) // want "authz:exempt <reason>"
	// authz:exempt Detached.

	r.GET("/detached", auth.Exempt(raw)) // want "authz:exempt <reason>"
	// authz:exempt Applies to another statement.
	GET("unrelated", raw)
	r.GET("/unrelated-comment", auth.Exempt(raw)) // want "authz:exempt <reason>"
	GET("unrelated", raw)                         // authz:exempt Not a standalone comment.
	r.GET("/trailing-comment", auth.Exempt(raw))  // want "authz:exempt <reason>"
	//nolint:httpauthz
	r.GET("/nolint", auth.Exempt(raw)) // want "authz:exempt <reason>"
	// authz:exempt Does not authorize multiple handlers.
	r.GET("/multiple", raw, auth.Exempt(raw)) // want "exactly one direct" "authz:exempt <reason>"
	// authz:exempt Neither exemption inherits this.
	r.GET("/two", auth.Exempt(raw), auth.Exempt(raw)) // want "exactly one direct" "authz:exempt <reason>" "authz:exempt <reason>"
	_ = auth.Exempt[gin.HandlerFunc]                  // want "call authzhttp.Exempt directly"
	// authz:exempt Does not authorize an indirect value.
	_ = auth.Exempt[gin.HandlerFunc] // want "call authzhttp.Exempt directly"
	pair := []gin.HandlerFunc{
		// authz:exempt One exemption only.
		auth.Exempt(raw), auth.Exempt(raw), // want "authz:exempt <reason>"
	}
	_ = pair
	documented := []gin.HandlerFunc{
		// authz:exempt A public non-route use.
		auth.Exempt(raw),
	}
	_ = documented
	v := auth.Exempt(raw)                           // want "authz:exempt <reason>"
	r.GET("/indirect", v)                           // want "exactly one direct"
	handlers := []gin.HandlerFunc{auth.Exempt(raw)} // want "authz:exempt <reason>"
	r.GET("/spread", handlers...)                   // want "exactly one direct"
	r.Handle("GET", "/raw", raw)                    // want "exactly one direct"
	r.HandleWith(otherFactory())                    // want "HandleWith requires"
	r.HandleWith(hs.With(makeHandler, register))    // want "HandleWith requires"
	_ = r.GET                                       // want "opaque HTTP registration"
	_ = (*hs.Router).GET                            // want "opaque HTTP registration"
	(*hs.Router).GET(r, "/method-expression", raw)  // want "opaque HTTP registration"
	fmt.Sprint(r)                                   // want "external or unresolved registration helper"
	externalHelper := fmt.Sprint
	externalHelper(r) // want "external or unresolved registration helper"
	externalHelper("not a router")
	// Middleware is not a route registration.
	r.Use(hs.Bind(raw))
}
