package testutil

import "testing"

type StateProject struct {
	Id            int
	Path          string
	DefaultBranch string
}

func WriteStateWithProjects(_ *testing.T, _ string, _ string, _ map[string]*StateProject) {}
