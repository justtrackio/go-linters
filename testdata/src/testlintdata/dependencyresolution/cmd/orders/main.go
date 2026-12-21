package main

import (
	"testlintdata/dependencyresolution/internal/model"
	service "testlintdata/dependencyresolution/internal/services/orders"
	"testlintdata/dependencyresolution/internal/workflows/orders"
)

type fetch = orders.Fetch

var empty orders.Submit // want "do not construct workflow orders.Submit directly"

func main() {
	_ = service.Service{} // want "do not construct service orders.Service directly"
	_ = new(fetch)        // want "do not construct workflow orders.Fetch directly"

	var optional *service.Service
	var submit orders.Submit = orders.NewSubmit()
	_, _ = optional, submit
	_ = orders.Ping{}
	_ = model.Order{ID: 1}
}
