package mocks

import "testlintdata/dependencybundle/internal/workflows"

type Consumer struct {
	flows struct{ Place *workflows.Place }
}

func NewConsumer() *Consumer { return &Consumer{} }
