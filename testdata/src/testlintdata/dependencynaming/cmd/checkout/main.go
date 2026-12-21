package main

import "testlintdata/dependencynaming/internal/services/checkout"

func main() {
	service := &checkout.Service{} // want "name service after"
	_ = service.Total(1)
}
