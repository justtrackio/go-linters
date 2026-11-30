package multilineliteral

import (
	"testing"

	"testlintdata/multilineliteral/gin"
	"testlintdata/multilineliteral/testutil"
)

func refreshError() gin.H {
	const errorKey = "error"

	return jsonResponse(
		// want +1 "put single-entry map literal on one line"
		gin.H{
			errorKey: "Cannot sync workspace details. Check server logs. Previous snapshots are retained for failed updates.",
		},
		500,
	)
}

func jsonResponse(body gin.H, _ int) gin.H { return body }

func writeState(t *testing.T, root string) {
	testutil.WriteStateWithProjects(t, root, "test", map[string]*testutil.StateProject{
		"service": {Id: 1, Path: "service", DefaultBranch: "main"},
	})
}

var explicitNestedValue = gin.H{
	"service": &testutil.StateProject{Id: 1},
}

var overLength = gin.H{
	"error": "Cannot sync workspace details. Check server logs. Previous snapshots are retained for failed updates only.",
}

var commentedMap = map[string]int{
	// Keep this explanation with the entry.
	"key": 1,
}

var multilineValue = map[string]string{
	"key": `first line
second line`,
}

var compactMapSiblings = []*map[string]int{
	// want +1 "put single-entry map literal on one line"
	{
		"first": 1,
	},
	{"second": 2},
}

var multilineMapSiblings = []map[string]string{
	{
		"first": "one",
	},
	{
		"second": `first line
second line`,
	},
}
