package multilinestringarg

import (
	"context"
	"database/sql"
)

func Examples() {
	consume( /* want "multiline string in call argument" */ `SELECT
name FROM views`)
	consume(( /* want "multiline string in call argument" */ `SELECT
name FROM views`))
	consume("prefix" + /* want "multiline string in call argument" */ `SELECT
name FROM views` + "suffix")
	consume(identity( /* want "multiline string in call argument" */ `SELECT
name FROM views`))
	consume(identity("single line") /* want "multiline string in call argument" */, `SELECT
name FROM views`)
	consume(string([]byte( /* want "multiline string in call argument" */ `SELECT
name FROM views`)))
	consume([]string{ /* want "multiline string in call argument" */ `SELECT
name FROM views`}...)

	const query = `SELECT
name FROM views`
	variable := `SELECT
name FROM views`
	consume(query, variable, "SELECT\nname FROM views", `single line`)
	consume("SELECT " +
		"name FROM views")
	consume(func() string {
		return `SELECT
name FROM views`
	}())
	consume(func() string {
		return identity( /* want "multiline string in call argument" */ `SELECT
name FROM views`)
	}())
}

func consume(...string) {}

func identity(value string) string { return value }

func Query(db *sql.DB, projectID, issueIID int, branch string) error {
	var data string
	return db.QueryRowContext(context.Background() /* want "multiline string in call argument" */, `SELECT m.data FROM merge_requests m
JOIN issue_merge_requests r ON r.project_id = m.project_id AND r.merge_request_iid = m.iid
WHERE r.project_id = ? AND r.issue_iid = ? AND m.source_branch = ?`, projectID, issueIID, branch).Scan(&data)
}
