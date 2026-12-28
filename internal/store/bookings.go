package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/backbar-dev/circuit/ownership"
)

// Booking is a persisted session choice owned by one signed-in member.
type Booking struct {
	ID        int64
	Day       string
	Session   string
	Purpose   string
	Status    string
	Revision  int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ErrBookingChoice means the submitted date or session is not in the private journey.
var ErrBookingChoice = errors.New("choose one of the listed dates and sessions")

// ErrBookingAttempt means the form did not include a usable attempt key.
var ErrBookingAttempt = errors.New("invalid booking attempt")

// ErrBookingChanged means a prior submission of this form saved different data.
var ErrBookingChanged = errors.New("booking already saved with a different choice")

// ErrBookingMatch means a different form already saved this active plan.
var ErrBookingMatch = errors.New("matching active plan")

// ErrDemoBookingLimit means the shared demonstration cannot save a new plan.
var ErrDemoBookingLimit = errors.New("the shared demonstration has reached its saved plan limit")

var bookingAttempt = regexp.MustCompile(`^[A-Z2-7]{26,64}$`)

// ErrBookingPurpose means the purpose is not a single line of plain text of the required length.
var ErrBookingPurpose = errors.New("give the booking a purpose of up to 120 characters")

const (
	bookingStatusActive    = "active"
	bookingStatusCancelled = "cancelled"
)

// Allow about 16 KiB per plan on SQLite's 4 KiB pages, including both owner
// indexes, their possible overflow pages and B-tree overhead. Leave room in
// the 20 MB dataset budget for fixed tables and page growth.
const demoBookingLimit = 800

var bookingSessionValues = []string{"Morning", "Afternoon"}

// BookingDays returns the four choices for this installation. The public
// demo keeps its two weekends until the next reset, including on restart.
func (s *Store) BookingDays() [4]string {
	if s.demoGeneration != "" {
		return s.demoDays
	}
	return [4]string{"2027-01-16", "2027-01-17", "2027-01-23", "2027-01-24"}
}

// AddBooking records one member's selected session. It makes no assertion
// about shared club availability; the signed-in account owns the plan.
func (s *Store) AddBooking(ctx context.Context, g ownership.Grant, attempt, day, session, purpose string) (Booking, error) {
	return s.addBooking(ctx, g, attempt, day, session, purpose, false)
}

// AddSeparateBooking records an intentional copy. Its own attempt is still
// safe to replay when a response is lost.
func (s *Store) AddSeparateBooking(ctx context.Context, g ownership.Grant, attempt, day, session, purpose string) (Booking, error) {
	return s.addBooking(ctx, g, attempt, day, session, purpose, true)
}

func (s *Store) addBooking(ctx context.Context, g ownership.Grant, attempt, day, session, purpose string, separate bool) (Booking, error) {
	return s.writeBooking(ctx, func(q bookingQueryer) (Booking, error) {
		return s.insertBooking(ctx, q, g, attempt, day, session, purpose, separate)
	})
}

func (s *Store) insertBooking(ctx context.Context, q bookingQueryer, g ownership.Grant, attempt, day, session, purpose string, separate bool) (Booking, error) {
	owner, err := g.Owner("bookings")
	if err != nil {
		return Booking{}, err
	}
	if !bookingAttempt.MatchString(attempt) {
		return Booking{}, ErrBookingAttempt
	}
	days := s.BookingDays()
	if !slices.Contains(days[:], day) || !slices.Contains(bookingSessionValues, session) {
		return Booking{}, ErrBookingChoice
	}
	// Check the submitted text before trimming, including controls at either end.
	if !utf8.ValidString(purpose) || strings.IndexFunc(purpose, unicode.IsControl) >= 0 {
		return Booking{}, ErrBookingPurpose
	}
	purpose = strings.TrimSpace(purpose)
	if purpose == "" || utf8.RuneCountInString(purpose) > 120 {
		return Booking{}, ErrBookingPurpose
	}
	var full bool
	if s.demoGeneration != "" {
		// The demo write transaction keeps this shared check and the insert
		// together. Cancelled rows still occupy space and count towards it.
		err := q.QueryRowContext(ctx, `SELECT EXISTS (
			SELECT 1 FROM bookings LIMIT 1 OFFSET ?
		)`, demoBookingLimit-1).Scan(&full)
		if err != nil {
			return Booking{}, err
		}
	}
	if !full {
		// Check for a matching active plan and insert in one statement,
		// even across two tabs with fresh attempts.
		at := s.now()
		b, err := scanBooking(q.QueryRowContext(ctx, `
			INSERT INTO bookings(owner_email, attempt, day, session, purpose, status, revision, created_at, updated_at)
			SELECT ?, ?, ?, ?, ?, ?, 1, ?, ?
			WHERE ? OR NOT EXISTS (
				SELECT 1 FROM bookings WHERE owner_email = ? AND day = ? AND session = ?
					AND purpose = ? AND status = ?
			)
			ON CONFLICT(owner_email, attempt) DO NOTHING
			RETURNING `+bookingColumns, owner, attempt, day, session, purpose, bookingStatusActive, at, at,
			separate, owner, day, session, purpose, bookingStatusActive))
		if !errors.Is(err, sql.ErrNoRows) {
			return b, err
		}
	}
	// Only the owner from the grant can replay their own submission. An old
	// response may have been lost before the booking was cancelled or the
	// demonstration filled up.
	b, err := scanBooking(q.QueryRowContext(ctx, `SELECT `+bookingColumns+` FROM bookings
		WHERE owner_email = ? AND attempt = ?`, owner, attempt))
	if errors.Is(err, sql.ErrNoRows) {
		if full {
			return Booking{}, ErrDemoBookingLimit
		}
		if !separate {
			return Booking{}, ErrBookingMatch
		}
	}
	if err != nil {
		return Booking{}, err
	}
	if b.Day != day || b.Session != session || b.Purpose != purpose {
		return Booking{}, ErrBookingChanged
	}
	return b, nil
}

// CancelBooking is safe to repeat if the browser missed the first response.
func (s *Store) CancelBooking(ctx context.Context, g ownership.Grant) (Booking, error) {
	where, args, err := g.WhereContext(ctx, "bookings", ownership.Edit)
	if err != nil {
		return Booking{}, err
	}
	return s.writeBooking(ctx, func(q bookingQueryer) (Booking, error) {
		update := append([]any{bookingStatusCancelled, s.now()}, args...)
		b, err := scanBooking(q.QueryRowContext(ctx, `
			UPDATE bookings SET status = ?, revision = revision + 1, updated_at = ?
			WHERE `+where+` AND status = ?
			RETURNING `+bookingColumns, append(update, bookingStatusActive)...))
		if errors.Is(err, sql.ErrNoRows) {
			return scanBooking(q.QueryRowContext(ctx, `SELECT `+bookingColumns+` FROM bookings
				WHERE `+where+` AND status = ?`, append(args, bookingStatusCancelled)...))
		}
		return b, err
	})
}

const bookingColumns = `id, day, session, purpose, status, revision, created_at, updated_at`

func scanBooking(row interface{ Scan(...any) error }) (Booking, error) {
	var b Booking
	var created, updated string
	if err := row.Scan(&b.ID, &b.Day, &b.Session, &b.Purpose, &b.Status, &b.Revision, &created, &updated); err != nil {
		return Booking{}, err
	}
	b.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	b.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return b, nil
}

// Bookings lists the next page in the ownership scope. A zero cursor starts
// at the newest booking. Incoming saves cannot shift an older page.
func (s *Store) Bookings(ctx context.Context, scope ownership.Scope, before int64, limit int) ([]Booking, error) {
	if limit < 1 || limit > 50 {
		return nil, fmt.Errorf("booking list limit %d is outside 1..50", limit)
	}
	cond, args, err := scope.Where("bookings")
	if err != nil {
		return nil, err
	}
	if before > 0 {
		cond = "(" + cond + ") AND id < ?"
		args = append(args, before)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+bookingColumns+` FROM bookings WHERE `+cond+` ORDER BY id DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Booking
	for rows.Next() {
		b, err := scanBooking(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
