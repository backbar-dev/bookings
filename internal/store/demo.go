package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/sqlitex"
)

// The reset operator prepares this row in the demo database.
const readGeneration = `SELECT value, first_saturday FROM demo_generation
	WHERE id = 1 AND typeof(value) = 'text'
	AND (SELECT count(*) FROM demo_generation) = 1`

var ErrVisitEnded = errors.New("the demonstration has been reset")

// ForDemo binds this serving copy to the prepared dataset.
func (s *Store) ForDemo(ctx context.Context) (*Store, error) {
	var value, first string
	if s == nil || s.db.QueryRowContext(ctx, readGeneration).Scan(&value, &first) != nil ||
		len(value) != 32 || strings.Trim(value, "0123456789abcdef") != "" {
		return nil, errors.New("prepare a fresh demo generation in the demonstration database before starting Bookings")
	}
	saturday, err := time.Parse(time.DateOnly, first)
	if err != nil || saturday.Weekday() != time.Saturday {
		return nil, errors.New("the demonstration needs a valid first Saturday")
	}
	demo := *s
	for i, days := range [...]int{0, 1, 7, 8} {
		demo.demoDays[i] = saturday.AddDate(0, 0, days).Format(time.DateOnly)
	}
	demo.demoGeneration = value
	return &demo, nil
}

// DemoGeneration is empty for ordinary installations and route generation.
func (s *Store) DemoGeneration() string {
	if s == nil {
		return ""
	}
	return s.demoGeneration
}

// DemoGenerationCurrent checks the marker before redisplaying a refused draft.
func (s *Store) DemoGenerationCurrent(ctx context.Context) bool {
	return s.DemoGeneration() == "" || s.matchesGeneration(ctx, s.db)
}

type bookingQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *Store) matchesGeneration(ctx context.Context, q bookingQueryer) bool {
	var current, first string
	return q.QueryRowContext(ctx, readGeneration).Scan(&current, &first) == nil &&
		current == s.demoGeneration && first == s.demoDays[0]
}

func (s *Store) writeBooking(ctx context.Context, write func(bookingQueryer) (Booking, error)) (Booking, error) {
	if s.demoGeneration == "" {
		return write(s.db)
	}
	var booking Booking
	err := sqlitex.RetryBusy(ctx, func() error {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if !s.matchesGeneration(ctx, tx) {
			return ErrVisitEnded
		}
		booking, err = write(tx)
		if err != nil {
			return err
		}
		return tx.Commit()
	})
	return booking, err
}
