package store

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/testkit"
)

// TestReleaseData checks the meaning of booking rows left by both writers.
func TestReleaseData(t *testing.T) {
	if path := os.Getenv("KITCOMPAT_DB"); path != "" {
		step, err := strconv.Atoi(os.Getenv("KITCOMPAT_STEP"))
		if err != nil || step < 0 || step > 3 {
			t.Fatal("kitcompat needs a step from 0 to 3")
		}
		checkBookings(t, path, step)
		return
	}
	path := filepath.Join(t.TempDir(), "bookings.db")
	for step := range 4 {
		checkBookings(t, path, step)
	}
}

func checkBookings(t *testing.T, path string, step int) {
	t.Helper()
	ctx := (testkit.Identity{Email: "member@example.org", Roles: []string{"user"}}).Context(t.Context())
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	scope, err := s.Records().Visible(ctx, "bookings")
	if err != nil {
		t.Fatal(err)
	}
	days := []string{"2027-01-16", "2027-01-17", "2027-01-23"}
	sessions := []string{"Morning", "Afternoon", "Morning"}
	purposes := []string{"Training sail", "Crew practice", "Maintenance run"}
	start := time.Date(2026, 1, 14, 9, 0, 0, 0, time.UTC)
	bookings, err := s.Bookings(ctx, scope, 0, len(days)+1)
	if err != nil {
		t.Fatal(err)
	}
	if len(bookings) != step {
		t.Fatalf("open %d: got %d bookings, want %d", step, len(bookings), step)
	}
	for i, b := range bookings {
		j := step - i - 1
		wantTime := start.Add(time.Duration(j) * time.Minute)
		wantRevision, wantUpdated := 1, wantTime
		wantStatus := "active"
		if j == 0 && step > 1 {
			wantStatus = "cancelled"
			wantRevision = 2
			wantUpdated = start.Add(30 * time.Second)
		}
		if b.ID != int64(j+1) || b.Day != days[j] || b.Session != sessions[j] || b.Purpose != purposes[j] ||
			b.Status != wantStatus || b.Revision != wantRevision || !b.CreatedAt.Equal(wantTime) || !b.UpdatedAt.Equal(wantUpdated) {
			t.Fatalf("open %d: saved booking %d changed: %+v", step, j+1, b)
		}
	}
	if step == 1 {
		grant, err := s.Records().Check(ctx, "bookings", "1", ownership.Edit)
		if err != nil {
			t.Fatal(err)
		}
		s.WithClock(func() time.Time { return start.Add(30 * time.Second) })
		if b, err := s.CancelBooking(ctx, grant); err != nil || b.Status != "cancelled" || b.Revision != 2 {
			t.Fatalf("cancel booking 1: %+v, %v", b, err)
		}
	}
	if step < len(days) {
		grant, err := s.Records().Create(ctx, "bookings")
		if err != nil {
			t.Fatal(err)
		}
		s.WithClock(func() time.Time { return start.Add(time.Duration(step) * time.Minute) })
		attempt := strings.Repeat("A", 25) + string(rune('A'+step))
		if _, err := s.AddBooking(ctx, grant, attempt, days[step], sessions[step], purposes[step]); err != nil {
			t.Fatal(err)
		}
	}
}
