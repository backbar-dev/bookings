package store

import (
	"context"
	"time"

	"github.com/backbar-dev/circuit/ownership"
)

type ClubLetterEvent struct {
	Account string
	Kind    string
	PlanID  int64
	Day     string
	Session string
	At      time.Time
}

// ClubLetterEvents reads the public demo's two fictional accounts. It returns
// only the fields needed to describe saved or cancelled plans.
func (s *Store) ClubLetterEvents(ctx context.Context, scope ownership.Scope) ([]ClubLetterEvent, error) {
	if s.DemoGeneration() == "" {
		return nil, ErrVisitEnded
	}
	where, args, err := scope.WhereContext(ctx, "bookings")
	if err != nil {
		return nil, err
	}

	// UTC timestamps are stored as RFC3339Nano. Sort the fractional part
	// separately because trailing Z would otherwise put a whole second first.
	parameters := []any{s.demoGeneration, s.demoDays[0], "member@example.com", "admin@example.com"}
	rows, err := s.db.QueryContext(ctx, `
		WITH current_visit AS (
			SELECT EXISTS(SELECT 1 FROM (`+readGeneration+`) WHERE value = ? AND first_saturday = ?) AS valid
		), accounts(address, account) AS (
			VALUES (?, 'member'), (?, 'admin')
		), plans AS (
			SELECT bookings.id, accounts.account, bookings.day, bookings.session,
				bookings.status, bookings.created_at, bookings.updated_at
			FROM bookings JOIN accounts ON bookings.owner_email = accounts.address
			WHERE (`+where+`) AND bookings.id > 0 AND (SELECT valid FROM current_visit)
		), events AS (
			SELECT id, account, day, session, 'saved' AS kind, created_at AS occurred FROM plans
			UNION ALL
			SELECT id, account, day, session, 'cancelled', updated_at FROM plans WHERE status = 'cancelled'
		), ordered AS (
			SELECT *, ROW_NUMBER() OVER (
				ORDER BY substr(occurred, 1, 19) DESC, rtrim(substr(occurred, 21), 'Z') DESC, id DESC, kind
			) AS recency FROM events
		), ranked AS (
			SELECT *, ROW_NUMBER() OVER (PARTITION BY account ORDER BY recency) AS account_rank
			FROM ordered
		), chosen AS (
			SELECT id, account, day, session, kind, occurred, recency FROM ranked
			ORDER BY (account_rank <> 1), recency LIMIT 20
		)
		SELECT current_visit.valid, COALESCE(chosen.id, 0), COALESCE(chosen.account, ''),
			COALESCE(chosen.day, ''), COALESCE(chosen.session, ''), COALESCE(chosen.kind, ''),
			COALESCE(chosen.occurred, '')
		FROM current_visit LEFT JOIN chosen ON current_visit.valid
		ORDER BY chosen.recency`, append(parameters, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []ClubLetterEvent
	for rows.Next() {
		var active bool
		var event ClubLetterEvent
		var occurred string
		if err := rows.Scan(&active, &event.PlanID, &event.Account, &event.Day, &event.Session, &event.Kind, &occurred); err != nil {
			return nil, err
		}
		if !active {
			return nil, ErrVisitEnded
		}
		if event.PlanID == 0 {
			continue
		}
		event.At, err = time.Parse(time.RFC3339Nano, occurred)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}
