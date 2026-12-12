//go:build kittest

package planner

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/uppertoe/vps-app-kit/teamstore"
	"github.com/uppertoe/vps-app-kit/testkit"
)

// This fixture can exercise only the constraints in a single team's file.
// No route uses it. A private commit could never guarantee club availability.
func TestSyntheticTeamContention(t *testing.T) {
	testkit.SkipInMutationRun(t)
	testkit.SignedIdentity(t, "bookings")
	dir := t.TempDir()
	first, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	identity := testkit.Identity{Email: "alex@demo.example.invalid", Team: "trial-a", Roles: []string{"user"}}
	for _, st := range []*Store{first, second} {
		if err := st.teams.Ensure(identity.Context(t.Context())); err != nil {
			t.Fatal(err)
		}
	}
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 10, 4, 0, 0, 0, 0, zone)
	room := Resources[2]
	window, _ := room.Session(day, "10:00", "12:00")
	adjacent, _ := room.Session(day, "12:00", "13:00")
	occupied := errors.New("occupied")
	insert := func(ctx context.Context, st *Store, w Window) error {
		grant, err := st.policy.Create(ctx, "reservations")
		if err != nil {
			return err
		}
		owner, err := grant.Owner("reservations")
		if err != nil {
			return err
		}
		return st.teams.Tx(ctx, func(tx *sql.Tx) error {
			a, b := w.Start.Format(time.RFC3339), w.End.Format(time.RFC3339)
			var exists bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM reservations WHERE resource = ? AND starts < ? AND ends > ?)", room.Name, b, a).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return occupied
			}
			_, err := tx.ExecContext(ctx, "INSERT INTO reservations(id,owner_email,resource,starts,ends) VALUES (?,?,?,?,?)", teamstore.NewID(), owner, room.Name, a, b)
			if err != nil && strings.Contains(err.Error(), "occupied") {
				return occupied
			}
			return err
		})
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, st := range []*Store{first, second} {
		ctx := identity.Context(t.Context())
		go func() { <-start; results <- insert(ctx, st, window) }()
	}
	close(start)
	a, b := <-results, <-results
	if !(a == nil && b == occupied || b == nil && a == occupied) {
		t.Fatalf("results: %v, %v", a, b)
	}
	if err := insert(identity.Context(t.Context()), first, adjacent); err != nil {
		t.Fatal(err)
	}
	// A separate team starts with a distinct private file, demonstrating
	// exactly why this cannot back a club-wide booking route.
	identity.Team = "trial-b"
	ctx := identity.Context(t.Context())
	if err := first.teams.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := insert(ctx, first, window); err != nil {
		t.Fatal(err)
	}
}
