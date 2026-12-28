package web

import (
	"context"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/seed"
	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/testkit"

	app "github.com/backbar-dev/bookings"
	"github.com/backbar-dev/bookings/internal/config"
	"github.com/backbar-dev/bookings/internal/store"
)

// planBookings is the size of the dataset the query plans are read on.
const planBookings = 10000

const bookingPurposeWords = 4

// seedPlanData writes the same deterministic, fictional booking distribution
// as cmd/seed's bulk path. The query-plan pass then opens /bookings as an owner
// with seeded records, so the actual growing list query is measured.
func seedPlanData(ctx context.Context, path string, plan seed.Plan) error {
	m, err := app.Manifest()
	if err != nil {
		return err
	}
	if _, ok := m.RecordFor("bookings"); !ok {
		return errors.New("backbar.yaml declares no bookings table for the query-plan dataset")
	}
	db, err := sqlitex.Open(path)
	if err != nil {
		return err
	}
	cols := []string{"owner_email", "attempt", "day", "session", "purpose", "status", "revision", "created_at", "updated_at"}
	err = seed.Bulk(ctx, db, plan, "bookings", cols, func(i int) []any {
		day, session := bookingChoice(i)
		at := plan.Time(i).UTC().Format(time.RFC3339Nano)
		return []any{plan.Owner(i), bookingAttemptKey(i), day, session, plan.Text(i, bookingPurposeWords), "active", 1, at, at}
	})
	return errors.Join(err, db.Close())
}

// TestQueryPlans reads SQLite's plan for every query the app's pages run,
// on 10,000 seeded bookings, and fails on a page that reads every row of a
// growing table (docs/PERFORMANCE.md, "Query plans"). It writes the
// findings, declared scans included, to perf/out/query-plans.json. It takes
// a few seconds, so it runs with PERF_HARNESS=1, as make ci and CI set.
func TestQueryPlans(t *testing.T) {
	if os.Getenv("PERF_HARNESS") != "1" {
		t.Skip("set PERF_HARNESS=1 to run the query-plan check on 10,000 seeded bookings")
	}
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "plans.db")
	m, err := app.Manifest()
	if err != nil {
		t.Fatal(err)
	}

	// The schema, through the store, then the seeded data in bulk.
	st0, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := st0.Close(); err != nil {
		t.Fatal(err)
	}
	plan := seed.DefaultPlan(planBookings)
	if err := seedPlanData(ctx, dbPath, plan); err != nil {
		t.Fatal(err)
	}

	plans := new(testkit.Plans)
	st, err := store.OpenWith(ctx, dbPath, plans.Wrap)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv, err := New(Deps{Config: config.Config{PublicURL: origin}, Store: st,
		Log:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Site: Site{Name: m.Name, Title: "South Bay Bookings", Organisation: "Org", ContactEmail: "help@example.org", DataClass: "none"}})
	if err != nil {
		t.Fatal(err)
	}
	plans.Reset()

	// Every page a signed-in administrator can open, as the first and
	// busiest of the seeded people.
	who := testkit.Identity{Email: plan.Owner(0), Roles: []string{"user", AdminRole}}
	h := srv.Handler()
	bookingListSeen := false
	for _, rt := range srv.Routes().Routes() {
		// "/{$}" is the exact path "/"; a path ending "/" is a whole
		// subtree, such as static files, and a path with another "{" needs
		// a record's id.
		requestPath := strings.TrimSuffix(rt.Path, "{$}")
		if (rt.Method != "" && rt.Method != http.MethodGet) || strings.Contains(requestPath, "{") || (strings.HasSuffix(rt.Path, "/") && rt.Path != "/") {
			continue
		}
		if !rt.Level.Anonymous() && !rt.Level.Allows(who.Gateway()) {
			continue
		}
		r := httptest.NewRequest(http.MethodGet, origin+requestPath, nil)
		who.Sign(r)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Errorf("GET %s answered %d", rt.Path, w.Code)
		}
		if requestPath == "/bookings" {
			bookingListSeen = strings.Contains(w.Body.String(), `class="booking-record-purpose"`)
		}
	}
	if !bookingListSeen {
		t.Fatal("GET /bookings did not show any seeded plans")
	}
	if plans.Statements() == 0 {
		t.Fatal("the pages ran no queries, so there is no plan to check")
	}

	sqlDB, err := sqlitex.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	findings, err := testkit.CheckPlans(ctx, sqlDB, plans, testkit.PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		Level  string `json:"level"`
		Table  string `json:"table"`
		Rows   int64  `json:"rows"`
		SQL    string `json:"sql"`
		Detail string `json:"detail"`
		Reason string `json:"reason"`
	}
	report := struct {
		Schema   string `json:"schema"`
		Dataset  any    `json:"dataset"`
		Findings []row  `json:"findings"`
	}{Schema: "backbar.query-plans/1", Dataset: map[string]any{"name": "10k", "size": planBookings, "seed": plan.Seed}, Findings: []row{}}
	for _, f := range findings {
		var n int64
		if err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM "`+f.Table+`"`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		report.Findings = append(report.Findings, row{f.Level, f.Table, n, f.SQL, f.Detail, f.Reason})
		switch f.Level {
		case "fail":
			t.Errorf("query plan: %s (%s)", f.Reason, f.SQL)
		case "declared":
			t.Logf("query plan: %s (%s)", f.Reason, f.SQL)
		default:
			t.Logf("query plan: %s: %s (%s)", f.Level, f.Reason, f.SQL)
		}
	}
	out := filepath.Join("..", "..", "perf", "out", "query-plans.json")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func bookingAttemptKey(i int) string {
	var raw [16]byte
	binary.BigEndian.PutUint64(raw[8:], uint64(i+1))
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw[:])
}

func bookingChoice(i int) (string, string) {
	days := [...]string{"2027-01-16", "2027-01-17", "2027-01-23", "2027-01-24"}
	sessions := [...]string{"Morning", "Afternoon"}
	return days[i%len(days)], sessions[(i/len(days))%len(sessions)]
}
