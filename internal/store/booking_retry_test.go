package store

import (
	"context"
	"crypto/rand"
	"errors"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/testkit"
)

func TestBookingRetryAcrossStoresDoesNotDuplicateOrResurrect(t *testing.T) {
	ctx := context.Background()
	db := filepath.Join(t.TempDir(), "bookings.db")
	member := testkit.Identity{Email: "member@example.org", Roles: []string{"user"}}
	other := testkit.Identity{Email: "other@example.org", Roles: []string{"user"}}

	first, err := Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	firstGrant, err := first.Records().Create(member.Context(ctx), "bookings")
	if err != nil {
		t.Fatal(err)
	}
	attempt := rand.Text()

	// The first store commits, then disappears before its reply reaches the caller.
	original, err := first.AddBooking(member.Context(ctx), firstGrant, attempt, "2027-01-16", "Morning", "Training")
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	memberGrant, err := second.Records().Create(member.Context(ctx), "bookings")
	if err != nil {
		t.Fatal(err)
	}
	otherGrant, err := second.Records().Create(other.Context(ctx), "bookings")
	if err != nil {
		t.Fatal(err)
	}
	retried, err := second.AddBooking(member.Context(ctx), memberGrant, attempt, "2027-01-16", "Morning", "Training")
	if err != nil || retried.ID != original.ID || retried.Revision != original.Revision {
		t.Fatalf("retry = %+v, %v; original = %+v", retried, err, original)
	}
	if _, err := second.AddBooking(member.Context(ctx), memberGrant, attempt, "2027-01-17", "Afternoon", "Changed plan"); !errors.Is(err, ErrBookingChanged) {
		t.Fatalf("changed retry = %v, want ErrBookingChanged", err)
	}

	// The attempt key is namespaced by owner, so another authorised member can use it.
	otherBooking, err := second.AddBooking(other.Context(ctx), otherGrant, attempt, "2027-01-17", "Afternoon", "Other member")
	if err != nil || otherBooking.ID == original.ID {
		t.Fatalf("other member save = %+v, %v", otherBooking, err)
	}

	cancelGrant, err := second.Records().Check(member.Context(ctx), "bookings", strconv.FormatInt(original.ID, 10), ownership.Edit)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := second.CancelBooking(member.Context(ctx), cancelGrant)
	if err != nil || cancelled.Status != "cancelled" || cancelled.Revision != original.Revision+1 {
		t.Fatalf("cancel = %+v, %v", cancelled, err)
	}
	lateRetry, err := second.AddBooking(member.Context(ctx), memberGrant, attempt, "2027-01-16", "Morning", "Training")
	if err != nil || lateRetry.ID != cancelled.ID || lateRetry.Status != "cancelled" || lateRetry.Revision != cancelled.Revision {
		t.Fatalf("retry after cancellation = %+v, %v; cancelled = %+v", lateRetry, err, cancelled)
	}
}

func TestDemoBookingLimitAcrossStores(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "bookings.db")
	first, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if _, err := first.db.ExecContext(ctx, `CREATE TABLE demo_generation (id INTEGER PRIMARY KEY, value TEXT NOT NULL, first_saturday TEXT NOT NULL DEFAULT '2027-01-16')`); err != nil {
		t.Fatal(err)
	}
	if _, err := first.db.ExecContext(ctx, `INSERT INTO demo_generation (id,value) VALUES (1, '348e3fc4806df2a233ab07d41caae1da')`); err != nil {
		t.Fatal(err)
	}
	// Seed retained plans with gaps in their IDs and no attempt keys.
	if _, err := first.db.ExecContext(ctx, `
		WITH RECURSIVE rows(n) AS (VALUES (1) UNION ALL SELECT n+1 FROM rows WHERE n < ?)
		INSERT INTO bookings(id, owner_email, day, session, purpose, status, revision, created_at, updated_at)
		SELECT 2*n, 'past@example.org', '2027-01-16', 'Morning', 'Earlier plan', 'cancelled', 2,
			'2026-12-27T00:00:00Z', '2026-12-27T00:00:00Z' FROM rows`, demoBookingLimit-2); err != nil {
		t.Fatal(err)
	}
	second, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	firstDemo, err := first.ForDemo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	secondDemo, err := second.ForDemo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	member := testkit.Identity{Email: "member@example.org", Roles: []string{"user"}}
	other := testkit.Identity{Email: "other@example.org", Roles: []string{"user"}}
	memberCtx, otherCtx := member.Context(ctx), other.Context(ctx)
	memberGrant, err := first.Records().Create(memberCtx, "bookings")
	if err != nil {
		t.Fatal(err)
	}
	otherGrant, err := second.Records().Create(otherCtx, "bookings")
	if err != nil {
		t.Fatal(err)
	}
	const day, session, purpose = "2027-01-16", "Morning", "Training"
	attempt := rand.Text()
	original, err := firstDemo.AddBooking(memberCtx, memberGrant, attempt, day, session, purpose)
	if err != nil {
		t.Fatal(err)
	}

	// Two different accounts contend for the sole remaining slot.
	start := make(chan struct{})
	results := make(chan error, 2)
	go func() {
		<-start
		_, err := firstDemo.AddSeparateBooking(memberCtx, memberGrant, rand.Text(), day, session, purpose)
		results <- err
	}()
	go func() {
		<-start
		_, err := secondDemo.AddBooking(otherCtx, otherGrant, rand.Text(), day, session, purpose)
		results <- err
	}()
	close(start)
	saved := 0
	for range 2 {
		switch err := <-results; {
		case err == nil:
			saved++
		case !errors.Is(err, ErrDemoBookingLimit):
			t.Errorf("final slot returned %v, want a saved plan or ErrDemoBookingLimit", err)
		}
	}
	var count int
	if err := first.db.QueryRowContext(ctx, `SELECT count(*) FROM bookings`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if saved != 1 || count != demoBookingLimit {
		t.Fatalf("saved %d plans in the final slot and reached %d rows, want 1 and %d", saved, count, demoBookingLimit)
	}

	if replay, err := secondDemo.AddBooking(memberCtx, memberGrant, attempt, day, session, purpose); err != nil || replay != original {
		t.Fatalf("retry at capacity = %+v, %v; original = %+v", replay, err, original)
	}
	if _, err := secondDemo.AddBooking(memberCtx, memberGrant, attempt, day, session, "Changed details"); !errors.Is(err, ErrBookingChanged) {
		t.Fatalf("changed retry at capacity = %v, want ErrBookingChanged", err)
	}
	cancelGrant, err := second.Records().Check(memberCtx, "bookings", strconv.FormatInt(original.ID, 10), ownership.Edit)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := secondDemo.CancelBooking(memberCtx, cancelGrant)
	if err != nil || cancelled.Status != "cancelled" || cancelled.Revision != original.Revision+1 {
		t.Fatalf("cancel at capacity = %+v, %v", cancelled, err)
	}
	if replay, err := firstDemo.CancelBooking(memberCtx, cancelGrant); err != nil || replay != cancelled {
		t.Fatalf("retry cancellation at capacity = %+v, %v; cancelled = %+v", replay, err, cancelled)
	}
	if replay, err := firstDemo.AddBooking(memberCtx, memberGrant, attempt, day, session, purpose); err != nil || replay != cancelled {
		t.Fatalf("retry save after cancellation = %+v, %v; cancelled = %+v", replay, err, cancelled)
	}
	if _, err := secondDemo.AddSeparateBooking(otherCtx, otherGrant, rand.Text(), day, session, purpose); !errors.Is(err, ErrDemoBookingLimit) {
		t.Fatalf("new copy after cancellation = %v, want ErrDemoBookingLimit", err)
	}
	if _, err := second.AddBooking(otherCtx, otherGrant, rand.Text(), day, session, "Ordinary installation"); err != nil {
		t.Fatalf("ordinary installation shares demo limit: %v", err)
	}
}
