package store

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/testkit"
)

func TestPrepareDemoData(t *testing.T) {
	ctx := t.Context()
	var previous string
	for range 2 {
		dir := t.TempDir()
		path := filepath.Join(dir, "demo.db")
		if err := PrepareDemoData(ctx, path); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "demo.db" {
			t.Fatalf("prepared directory entries = %v, want just demo.db", entries)
		}

		db, err := sqlitex.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		if err := sqlitex.Applied(ctx, db, Migrations()); err != nil {
			t.Fatalf("prepared database migrations: %v", err)
		}

		var count, id int
		var generation string
		if err := db.QueryRowContext(ctx, `SELECT count(*), min(id), min(value) FROM demo_generation`).Scan(&count, &id, &generation); err != nil {
			t.Fatal(err)
		}
		if count != 1 || id != 1 || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(generation) {
			t.Fatalf("generation = (%d rows, id %d, value %q), want one fresh 32-character lowercase hex value at id 1",
				count, id, generation)
		}
		if generation == previous {
			t.Fatal("separate preparations reused a generation")
		}
		previous = generation

		var bookings, jobs, leases int
		if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM bookings),
			(SELECT count(*) FROM kit_jobs), (SELECT count(*) FROM kit_leases)`).Scan(&bookings, &jobs, &leases); err != nil {
			t.Fatal(err)
		}
		if bookings != 0 || jobs != 0 || leases != 0 {
			t.Fatalf("prepared records = %d bookings, %d jobs, %d leases, want all zero", bookings, jobs, leases)
		}
	}
}

func TestPrepareDemoDataRefusesUnsafePaths(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"demo.db", dir + "//demo.db", dir + "/./demo.db",
		filepath.Join(dir, "demo?.db"), filepath.Join(dir, "demo#.db"), filepath.Join(dir, "demo%.db")} {
		if err := PrepareDemoData(t.Context(), path); err == nil || !strings.Contains(err.Error(), "clean absolute path") {
			t.Errorf("PrepareDemoData with path %q = %v, want invalid path error", path, err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("directory entries after invalid paths = %v, %v, want empty", entries, err)
	}
}

func TestPrepareDemoDataCleansStagingOnFailure(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := PrepareDemoData(ctx, filepath.Join(dir, "demo.db")); err == nil {
		t.Fatal("prepared a database with a cancelled context")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("directory entries after failure = %v, %v, want empty", entries, err)
	}
}

func TestSailingWeekendsFollowResetInMelbourne(t *testing.T) {
	ctx := testkit.Identity{Email: "member@example.org", Roles: []string{"user"}}.Context(t.Context())
	for _, test := range []struct {
		at   string
		want [4]string
	}{
		// One minute either side of Saturday midnight in Melbourne.
		{"2027-01-29T12:59:00Z", [4]string{"2027-01-30", "2027-01-31", "2027-02-06", "2027-02-07"}},
		{"2027-01-29T13:00:00Z", [4]string{"2027-02-06", "2027-02-07", "2027-02-13", "2027-02-14"}},
		// Daylight saving ends on Sunday. The clock moves back an hour.
		{"2027-04-02T03:00:00Z", [4]string{"2027-04-03", "2027-04-04", "2027-04-10", "2027-04-11"}},
		{"2027-12-31T03:00:00Z", [4]string{"2028-01-01", "2028-01-02", "2028-01-08", "2028-01-09"}},
	} {
		t.Run(test.at, func(t *testing.T) {
			at, err := time.Parse(time.RFC3339, test.at)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "app.db")
			if err := buildDemoData(ctx, path, at); err != nil {
				t.Fatal(err)
			}
			s, err := Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			demo, err := s.ForDemo(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if got := demo.BookingDays(); got != test.want {
				t.Fatalf("after reopening got %v, want %v", got, test.want)
			}
			grant, err := s.Records().Create(ctx, "bookings")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := demo.AddBooking(ctx, grant, rand.Text(), "2027-01-16", "Morning", "Earlier weekend"); !errors.Is(err, ErrBookingChoice) {
				t.Fatalf("unlisted weekend: %v", err)
			}
			b, err := demo.AddBooking(ctx, grant, rand.Text(), test.want[3], "Morning", "Crew training")
			if err != nil || b.Day != test.want[3] {
				t.Fatalf("saved day %q: %v", b.Day, err)
			}
		})
	}
}
