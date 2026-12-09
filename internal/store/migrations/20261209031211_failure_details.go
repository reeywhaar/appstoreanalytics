package migrations

// A failed sync part, and an app whose reports could not be read, keep everything known of the
// failure beside the sentence the status page shows: the request and Apple's whole response, for
// whoever has to find out what the sentence's advice did not cover. "" for none, or none more.
var failureDetails = Migration{
	Name: "20261209031211_failure_details",
	Up: exec(`
ALTER TABLE sync_state ADD COLUMN details TEXT NOT NULL DEFAULT '';
ALTER TABLE apps ADD COLUMN problem_details TEXT NOT NULL DEFAULT '';
`),
}
