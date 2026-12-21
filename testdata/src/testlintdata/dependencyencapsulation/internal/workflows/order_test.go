package workflows

import "testlintdata/dependencyencapsulation/internal/services/checkout"

type TestHelper struct{ Exported *checkout.Service }

func (p *Place) useTestService(s *checkout.Service) { p.Other = s }

func (p Retry) Execute() *checkout.Service { return p.Orders }
