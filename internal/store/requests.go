package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Request is a report request made of Apple for an app.
type Request struct {
	ID         string
	AppID      string
	AccessType string
	Stopped    bool
}

// SaveRequests records report requests as Apple listed them. One seen before keeps when it was
// first seen.
func (s *Store) SaveRequests(ctx context.Context, requests []Request) error {
	now := unix(s.Now())
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, r := range requests {
			_, err := tx.ExecContext(ctx,
				`INSERT INTO report_requests (id, app_id, access_type, stopped, since) VALUES (?, ?, ?, ?, ?)
				 ON CONFLICT (id) DO UPDATE SET stopped = excluded.stopped`,
				r.ID, r.AppID, r.AccessType, r.Stopped, now)
			if err != nil {
				return fmt.Errorf("save report request %s: %w", r.ID, err)
			}
		}
		return nil
	})
}

// SaveDelivered records what a request has delivered: how many instances of the reports read
// Apple lists for it now, and the latest processing date of any it has listed, which outlasts
// Apple deleting the instance a month on.
func (s *Store) SaveDelivered(ctx context.Context, requestID string, delivered int, latest string) error {
	_, err := s.writer.ExecContext(ctx,
		`UPDATE report_requests SET delivered = ?, latest = MAX(latest, ?), seen = MAX(seen, ?) WHERE id = ?`,
		delivered, latest, delivered, requestID)
	return err
}

// Requested is how many apps have an ongoing request running, and since when the first of them
// has; the zero time when none has.
func (s *Store) Requested(ctx context.Context) (int, time.Time, error) {
	var (
		apps  int
		since sql.NullInt64
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT app_id), MIN(since) FROM report_requests
		  WHERE access_type = 'ONGOING' AND stopped = 0`).Scan(&apps, &since)
	if err != nil || !since.Valid {
		return apps, time.Time{}, err
	}
	return apps, fromUnix(since.Int64), nil
}

// AppRequests is where an app's analytics reports stand: how many have been read, its ongoing
// request and its snapshot apart, and why the last sync could not read them. What there is none
// of is nil, null to the page, rather than a zero that reads as a value.
type AppRequests struct {
	AppID string `json:"app_id"`
	Name  string `json:"name"`
	// Read is how many of its reports have been read.
	Read int `json:"read"`
	// Ongoing is "running", or "stopped" when Apple stopped every ongoing request; OngoingSince
	// when it was first seen, in Unix seconds, and OngoingLatest the processing date of the
	// newest report it delivered. Each nil for none.
	Ongoing       *string `json:"ongoing"`
	OngoingSince  *int64  `json:"ongoing_since"`
	OngoingLatest *string `json:"ongoing_latest"`
	// OngoingReceivedAt is when its newest report was received here, in Unix seconds: Apple
	// dates a report by its day alone.
	OngoingReceivedAt *int64 `json:"ongoing_received_at"`
	// SnapshotSince is when its snapshot was first seen, nil for no snapshot, and SnapshotLatest
	// the processing date of its report, nil for none yet.
	SnapshotSince  *int64  `json:"snapshot_since"`
	SnapshotLatest *string `json:"snapshot_latest"`
	// SnapshotReceivedAt is when its report was received here.
	SnapshotReceivedAt *int64 `json:"snapshot_received_at"`
	// Problem is why the last sync could not read its reports, nil when it could.
	Problem *string `json:"problem"`
	// ProblemDetails is everything else known of that, Apple's whole response among it, nil when
	// the sentence is all there is.
	ProblemDetails *string `json:"problem_details"`
}

// RequestsByApp is where each app's analytics reports stand, by app name: every app App Store
// Connect listed last time with a request, and one without that the last sync could not read. An
// app it no longer lists, transferred to another account or deleted, is not read any more, and is
// not one whose reports stand anywhere; what was read of it stays on the dashboard. Those listed
// last are the ones saved last, which a listing saves all at once.
func (s *Store) RequestsByApp(ctx context.Context) ([]AppRequests, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT a.id, a.name, NULLIF(a.problem, ''), NULLIF(a.problem_details, ''),
		   (SELECT COUNT(*) FROM analytics_instances i WHERE i.app_id = a.id),
		   CASE WHEN MAX(r.access_type = 'ONGOING' AND r.stopped = 0) THEN 'running'
		        WHEN MAX(r.access_type = 'ONGOING') THEN 'stopped' END,
		   MIN(CASE WHEN r.access_type = 'ONGOING' THEN r.since END),
		   NULLIF(MAX(CASE WHEN r.access_type = 'ONGOING' THEN r.latest END), ''),
		   MAX(CASE WHEN r.access_type = 'ONGOING' THEN `+receivedAt+` END),
		   MIN(CASE WHEN r.access_type = 'ONE_TIME_SNAPSHOT' THEN r.since END),
		   NULLIF(MAX(CASE WHEN r.access_type = 'ONE_TIME_SNAPSHOT' THEN r.latest END), ''),
		   MAX(CASE WHEN r.access_type = 'ONE_TIME_SNAPSHOT' THEN `+receivedAt+` END)
		 FROM apps a
		 LEFT JOIN report_requests r ON r.app_id = a.id
		 WHERE a.updated_at = (SELECT MAX(updated_at) FROM apps)
		 GROUP BY a.id
		 HAVING COUNT(r.id) > 0 OR a.problem != ''
		 ORDER BY a.name COLLATE NOCASE, a.id`)
	if err != nil {
		return nil, fmt.Errorf("requests by app: %w", err)
	}
	defer rows.Close()
	out := []AppRequests{}
	for rows.Next() {
		var (
			a                                                AppRequests
			problem, details, ongoing, ongoingLatest, latest sql.NullString
			ongoingSince, since                              sql.NullInt64
			ongoingReceived, snapshotReceived                sql.NullInt64
		)
		if err := rows.Scan(&a.AppID, &a.Name, &problem, &details, &a.Read,
			&ongoing, &ongoingSince, &ongoingLatest, &ongoingReceived, &since, &latest, &snapshotReceived); err != nil {
			return nil, err
		}
		a.OngoingReceivedAt, a.SnapshotReceivedAt = orNilInt(ongoingReceived), orNilInt(snapshotReceived)
		a.Problem, a.ProblemDetails, a.Ongoing, a.OngoingLatest, a.SnapshotLatest =
			orNil(problem), orNil(details), orNil(ongoing), orNil(ongoingLatest), orNil(latest)
		if ongoingSince.Valid {
			a.OngoingSince = &ongoingSince.Int64
		}
		if since.Valid {
			a.SnapshotSince = &since.Int64
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// receivedAt is when a request's newest report was received: as kept, or for one received
// before that was kept, when the reports of its day were, which every report read has kept.
const receivedAt = `COALESCE(r.received_at,
		     (SELECT MAX(i.read_at) FROM analytics_instances i
		       WHERE i.app_id = r.app_id AND i.processing_date = r.latest))`

func orNilInt(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	return &n.Int64
}

func orNil(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

// MarkRequestReceived records that one of a request's reports was received now.
func (s *Store) MarkRequestReceived(ctx context.Context, requestID string) error {
	_, err := s.writer.ExecContext(ctx, `UPDATE report_requests SET received_at = ? WHERE id = ?`, unix(s.Now()), requestID)
	return err
}

// SetAppProblem keeps why the last sync could not read an app's analytics reports, "" once it
// could, and what more there is to read of it.
func (s *Store) SetAppProblem(ctx context.Context, appID, problem, details string) error {
	_, err := s.writer.ExecContext(ctx,
		`UPDATE apps SET problem = ?, problem_details = ?
		 WHERE id = ? AND (problem != ? OR problem_details != ?)`,
		problem, details, appID, problem, details)
	return err
}
