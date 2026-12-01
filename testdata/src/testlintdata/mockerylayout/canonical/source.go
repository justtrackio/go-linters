package canonical

type Repository interface { Save() }
type billingApplication interface { Bill() }
type MockService interface { Run() }
