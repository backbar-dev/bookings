package store

import (
	"context"
	"crypto/rand"
	"errors"
	"path/filepath"
	"testing"

	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/testkit"
)

func TestBookingCreateCancelAndReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "bookings.db")
	owner := testkit.Identity{Email: "member@example.org", Roles: []string{"user"}}
	other := testkit.Identity{Email: "other@example.org", Roles: []string{"user"}}
	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	g, err := st.Records().Create(owner.Context(ctx), "bookings")
	if err != nil {
		t.Fatal(err)
	}
	attempt := rand.Text()
	for _, purpose := range []string{" ", "Tr\x00aining", "Foil\x7fing", "Team\u0085sail", "Training\n", "\tTraining", "\xff"} {
		if _, err := st.AddBooking(owner.Context(ctx), g, attempt, "2027-01-16", "Morning", purpose); !errors.Is(err, ErrBookingPurpose) {
			t.Errorf("purpose %q returned %v, want ErrBookingPurpose", purpose, err)
		}
		if _, err := st.AddSeparateBooking(owner.Context(ctx), g, attempt, "2027-01-16", "Morning", purpose); !errors.Is(err, ErrBookingPurpose) {
			t.Errorf("separate purpose %q returned %v, want ErrBookingPurpose", purpose, err)
		}
	}
	b, err := st.AddBooking(owner.Context(ctx), g, attempt, "2027-01-16", "Morning", "  Régate – Training  ")
	if err != nil || b.Status != "active" || b.Revision != 1 {
		t.Fatalf("add = %+v, %v", b, err)
	}
	ownerScope, err := st.Records().Visible(owner.Context(ctx), "bookings")
	if err != nil {
		t.Fatal(err)
	}
	otherScope, err := st.Records().Visible(other.Context(ctx), "bookings")
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.Bookings(owner.Context(ctx), ownerScope, 0, 20)
	if err != nil || len(got) != 1 || got[0].Purpose != "Régate – Training" {
		t.Fatalf("owner list = %+v, %v", got, err)
	}
	got, err = st.Bookings(other.Context(ctx), otherScope, 0, 20)
	if err != nil || len(got) != 0 {
		t.Fatalf("other person's list = %+v, %v", got, err)
	}
	if _, err := st.Records().Check(other.Context(ctx), "bookings", "1", ownership.Edit); !errors.Is(err, ownership.ErrNotFound) {
		t.Fatalf("other person check = %v, want not found", err)
	}
	cancelGrant, err := st.Records().Check(owner.Context(ctx), "bookings", "1", ownership.Edit)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := st.CancelBooking(owner.Context(ctx), cancelGrant)
	if err != nil || cancelled.Status != "cancelled" || cancelled.Revision != 2 {
		t.Fatalf("cancel = %+v, %v", cancelled, err)
	}
	if next, err := st.CancelBooking(owner.Context(ctx), cancelGrant); err != nil || next != cancelled {
		t.Fatalf("second cancel = %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ownerScope, err = st.Records().Visible(owner.Context(ctx), "bookings")
	if err != nil {
		t.Fatal(err)
	}
	got, err = st.Bookings(owner.Context(ctx), ownerScope, 0, 20)
	if err != nil || len(got) != 1 || got[0].Status != "cancelled" || got[0].Revision != 2 {
		t.Fatalf("reopened booking = %+v, %v", got, err)
	}
}
