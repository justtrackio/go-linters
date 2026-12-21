package consumers

func NewTestConsumer(deps *resources) *consumer {
	return &consumer{deps: deps}
}
