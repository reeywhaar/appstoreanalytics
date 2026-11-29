package migrations

// A report request keeps when one of its reports was last received: Apple dates a report by its
// day alone, and when it was received here is the time there is. Null until one is.
var requestReceivedAt = Migration{
	Name: "20261129193447_request_received_at",
	Up: exec(`
ALTER TABLE report_requests ADD COLUMN received_at INTEGER;
`),
}
