package multilineliteral

type reviewFixture struct {
	mr          *mergeRequest
	discussions []*discussion
}

type mergeRequest struct{ ProjectID int }

type discussion struct {
	ID    string
	Notes []*discussionNote
}

type discussionNote struct {
	ID         int
	Body       string
	Resolvable bool
}

var separatedDiscussion = reviewFixture{
	mr: &mergeRequest{
		ProjectID: 99,
	},
	// want +1 "keep the braces of a single-element slice and its element together"
	discussions: []*discussion{
		{
			ID: "thread",
			Notes: []*discussionNote{{
				ID: 1,
				// Keep this comment with the note.
				Body:       "Initial request",
				Resolvable: true,
			}},
		},
	},
}

var joinedDiscussion = reviewFixture{
	mr: &mergeRequest{
		ProjectID: 99,
	},
	discussions: []*discussion{{
		ID: "thread",
	}},
}

var beforeElementComment = []*record{
	// Keep this comment before the element.
	{
		A: 1,
	},
}

var afterElementComment = []*record{
	{
		A: 1,
	}, // Keep this comment after the element.
}
