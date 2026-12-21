package consumers

import "testlintdata/dependencynaming/internal/workflows"

func testConsumer(workflow *workflows.Place) *consumer { return &consumer{workflow: workflow} }
