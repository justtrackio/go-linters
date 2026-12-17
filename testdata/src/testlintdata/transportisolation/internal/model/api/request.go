package api

import "net/http"

type Request struct {
	URL     string
	Headers http.Header
}

type Writer = http.ResponseWriter // want "http.ResponseWriter"
