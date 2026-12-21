package consumers

import (
	"context"
	"testlintdata/dependencynaming/internal/repositories/orders"
	"testlintdata/dependencynaming/internal/services/checkout"
	"testlintdata/dependencynaming/internal/workflows"
)

type executor interface {
	Execute(context.Context, workflows.Request) error
}

type consumer struct {
	placeWorkflow   *workflows.Place  // want "name placeWorkflow after"
	checkoutService *checkout.Service // want "name checkoutService after"
	orderRepository orders.Repository // want "name orderRepository after"
	useCase         executor          // want "name useCase after"
	submitWorkflow  executor          // want "name submitWorkflow after"
	workflow        executor
}

func newConsumer(
	wf *workflows.Place, // want "name wf after"
	svc *checkout.Service, // want "name svc after"
	repo orders.Repository, // want "name repo after"
) *consumer {
	return &consumer{placeWorkflow: wf, checkoutService: svc, orderRepository: repo, useCase: wf}
}

func (c *consumer) wire(newPlace func() (*workflows.Place, error)) error {
	var err error
	c.submitWorkflow, err = newPlace()
	return err
}

func (c *consumer) handle(ctx context.Context, req workflows.Request) error {
	workflow := c.placeWorkflow     // want "name workflow after"
	operation := workflow.Execute   // want "name operation after"
	service := c.checkoutService    // want "name service after"
	repository := c.orderRepository // want "name repository after"
	if err := repository.Save(service.Total(req.ID)); err != nil {
		return err
	}
	return operation(ctx, req)
}

func save(store orders.Repository, id int) error { // want "name store after"
	var orderRepo orders.Repository = store // want "name orderRepo after"
	return orderRepo.Save(id)
}

type dependencies struct {
	place         *workflows.Place
	pricing       *checkout.Service
	purchases     orders.Repository
	updateService *workflows.Place
}

type Service struct{ Name string }

type event struct {
	workflow workflows.Request
	service  *Service
	repo     string
}
