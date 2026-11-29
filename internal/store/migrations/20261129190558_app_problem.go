package migrations

// An app keeps why the last sync could not read its analytics reports, "" once one could, so the
// status page says which app went wrong rather than only that something did.
var appProblem = Migration{
	Name: "20261129190558_app_problem",
	Up: exec(`
ALTER TABLE apps ADD COLUMN problem TEXT NOT NULL DEFAULT '';
`),
}
