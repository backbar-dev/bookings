package web

import (
	"crypto/rand"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/frame"
	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/testkit"
	"github.com/backbar-dev/circuit/wordfilter"

	"github.com/backbar-dev/bookings/internal/config"
	"github.com/backbar-dev/bookings/internal/store"
)

const (
	demoOrigin = "https://bookings.demo.backbar.run"
	visitA     = "348e3fc4806df2a233ab07d41caae1da"
	visitB     = "03ccc5233eb52f62a0f77a29ba24e052"
)

var demoMember = testkit.Identity{Email: "member@example.org", Roles: []string{"user"}}

func demoStore(t *testing.T) (*store.Store, *sql.DB) {
	t.Helper()
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	db, err := sqlitex.Open(st.Path())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return st, db
}

func prepareGeneration(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE demo_generation (id INTEGER PRIMARY KEY CHECK(id = 1), value TEXT NOT NULL, first_saturday TEXT NOT NULL DEFAULT '2027-01-16')"); err != nil {
		t.Fatal(err)
	}
}

func setGeneration(t *testing.T, db *sql.DB, generation any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), "INSERT INTO demo_generation (id,value) VALUES (1, ?) ON CONFLICT(id) DO UPDATE SET value = excluded.value", generation); err != nil {
		t.Fatal(err)
	}
}

type demoServer struct {
	app     *Server
	handler http.Handler
	signer  *testkit.Signer
}

func newDemoServer(t *testing.T, st *store.Store, publicURL string) demoServer {
	t.Helper()
	site := Site{Name: "bookings", Title: "South Bay Bookings"}
	signer := testkit.SignedIdentity(t, site.Name)
	srv, err := New(Deps{Store: st, Config: config.Config{PublicURL: publicURL}, Site: site})
	if err != nil {
		t.Fatal(err)
	}
	return demoServer{app: srv, handler: srv.Handler(), signer: signer}
}

func newDemoDataset(t *testing.T, generation string) (demoServer, *sql.DB) {
	t.Helper()
	st, db := demoStore(t)
	prepareGeneration(t, db)
	setGeneration(t, db, generation)
	return newDemoServer(t, st, demoOrigin), db
}

func (s demoServer) request(who testkit.Identity, method, path string, data url.Values, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, s.app.cfg.PublicURL+path, strings.NewReader(data.Encode()))
	r.Header.Set("Origin", s.app.cfg.PublicURL)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	who.Sign(r)
	if who.Named() || len(who.Roles) > 0 {
		s.signer.Sign(r)
	}
	for name, value := range headers {
		r.Header.Set(name, value)
	}
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	return w
}

func assertDemoResponse(t *testing.T, w *httptest.ResponseRecorder, status int, want ...string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, want %d: %s", w.Code, status, w.Body.String())
	}
	for _, value := range want {
		if !strings.Contains(w.Body.String(), value) {
			t.Errorf("response is missing %q", value)
		}
	}
}

func TestDemoDinghyHandoffOffersRegisterReservations(t *testing.T) {
	s, _ := newDemoDataset(t, visitA)
	location, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	s.app.zone = location
	t.Setenv(frame.EnvAncestor, "")
	t.Setenv(frame.EnvBuiltURL, "")
	t.Setenv(frame.EnvSwitchAdminRole, "")
	t.Setenv(frame.EnvSwitchURL, "https://demo.example.com/demo/switch?rd=https%3A%2F%2Fbookings.demo.backbar.run%2Fbookings")
	s.app.demoSwitch, err = frame.FromEnv(demoOrigin, "bookings")
	if err != nil {
		t.Fatal(err)
	}

	page := s.request(demoMember, http.MethodGet, "/bookings?dinghy=SBSC-DGY-011", nil, nil)
	assertDemoResponse(t, page, http.StatusOK,
		"Choose a day and session",
		`data-visit="`+visitA+`" data-account="Member" data-boat="SBSC-DGY-011"`,
		`&amp;rd=https%3A%2F%2Fbookings.demo.backbar.run%2Fbookings">`,
		`id="session-guidance" role="status"`,
		`href="https://register.demo.backbar.run/assets/SBSC-DGY-011"`,
		`href="https://register.demo.backbar.run/assets?category=dinghy&amp;status=Available">Choose another dinghy</a>`,
		`href="https://southbay.backbar.run/handbook/booking-club-boats/">Gear checklist</a>`,
		`href="https://register.demo.backbar.run/reservations"`,
		`href="/bookings"`)
	body := page.Body.String()
	if strings.Contains(body, `id="new-plan"`) || strings.Contains(body, `name="purpose"`) || strings.Contains(body, `value="Sail SBSC-DGY-011"`) {
		t.Fatal("the Register handoff rendered the editable plan form")
	}
	if !strings.Contains(body, `hx-boost="false" rel="noreferrer"`) {
		t.Fatal("the Register choices are not ordinary noreferrer links")
	}
	links := regexp.MustCompile(`href="https://register\.demo\.backbar\.run/reservations\?dinghy=SBSC-DGY-011&amp;day=([0-9]{4}-[0-9]{2}-[0-9]{2})&amp;session=(Morning|Afternoon)"`).FindAllStringSubmatch(body, -1)
	if len(links) == 0 {
		t.Fatal("the Register handoff has no day and session choices")
	}
	now := time.Now().In(location)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	lastDay := today.AddDate(0, 0, 14)
	seen := make(map[string]bool, len(links))
	for _, link := range links {
		day, err := time.ParseInLocation(time.DateOnly, link[1], location)
		if err != nil || day.Before(today) || !day.Before(lastDay) || (day.Weekday() != time.Saturday && day.Weekday() != time.Sunday) {
			t.Fatalf("handoff offered an invalid day %q", link[1])
		}
		key := link[1] + "/" + link[2]
		if seen[key] {
			t.Fatalf("duplicate handoff choice %q", key)
		}
		seen[key] = true
	}
	// The same key opens Register before and after a calendar refresh.
	assertDemoResponse(t, page, http.StatusOK, `id="session-guidance"`, `data-when="`+links[0][2]+` on `)
	// Follow the same link with its first choice now taken. Keep the
	// recheck in place and send only the three checked values to Register.
	first := links[0]
	snapshot := strings.ReplaceAll(first[1], "-", "") + first[2][:1]
	again := s.request(demoMember, http.MethodGet, "/bookings?dinghy=SBSC-DGY-011&taken="+snapshot, nil, nil)
	assertDemoResponse(t, again, http.StatusOK, "Two-person training dinghy 1", "<small>Taken · Recheck</small>", `data-hours="`, first[0], `aria-label="Taken · Recheck `+first[2])
	if strings.Contains(again.Body.String(), "taken=") {
		t.Fatal("the snapshot was sent back to Register")
	}
}

func TestDemoDinghyHandoffIgnoresUntrustedQuery(t *testing.T) {
	s, _ := newDemoDataset(t, visitA)
	for _, path := range []string{
		"/bookings?dinghy=SBSC-DGY-999",
		"/bookings?dinghy=SBSC-DGY-011&taken=20270102M&notice=foreign",
		"/bookings?dinghy=SBSC-DGY-011&dinghy=SBSC-DGY-011",
		"/bookings?dinghy=SBSC-DGY-011&day=2045-11-08",
		"/bookings?dinghy=SBSC-DGY-011&saved=foreign",
		"/bookings?dinghy=SBSC-DGY-011&notice=foreign",
		"/bookings?dinghy=SBSC-DGY-011&",
		"/bookings?dinghy=SBSC-DGY-011&example=regatta",
		"/bookings?dinghy=SBSC-DGY-011&bad=%zz",
	} {
		page := s.request(demoMember, http.MethodGet, path, nil, nil)
		if page.Code != http.StatusOK {
			t.Errorf("%s answered %d, want 200", path, page.Code)
		}
		if !strings.Contains(page.Body.String(), `id="new-plan"`) || strings.Contains(page.Body.String(), `value="Sail SBSC-DGY-011"`) || strings.Contains(page.Body.String(), "SBSC-DGY-011") || strings.Contains(page.Body.String(), "2045-11-08") || strings.Contains(page.Body.String(), "SBSC-DGY-999") || strings.Contains(page.Body.String(), "Regatta practice") {
			t.Errorf("%s did not render an ordinary plan page without reflecting or prefilling the dinghy", path)
		}
	}

	example := s.request(demoMember, http.MethodGet, "/bookings?example=regatta", nil, nil)
	assertDemoResponse(t, example, http.StatusOK, `id="new-plan"`, `value="Regatta practice"`)
}

func TestSnapshotOnlyMarksOfferedTimesInOrder(t *testing.T) {
	days := func() []reservationDay {
		return []reservationDay{
			{Value: "2027-01-02", Sessions: []reservationSession{{Value: "Morning"}, {Value: "Afternoon"}}},
			{Value: "2027-01-03", Sessions: []reservationSession{{Value: "Morning"}, {Value: "Afternoon"}}},
		}
	}
	for _, value := range []string{"", "20270230M", "20270102X", "20270102A-20270102M", "20270102M-20270102M", "20270102M-20270109A", "20270102M-", "20270102%4D", "20270102M&taken=20270102A"} {
		got := days()
		if markTakenSessions(got, value) || got[0].Sessions[0].Taken || got[0].Sessions[1].Taken {
			t.Errorf("part of an invalid snapshot disabled a time: %q", value)
		}
	}
	got := days()
	if markTakenSessions(got, "20270102M-20270102A-20270103A") ||
		!got[0].Sessions[0].Taken || !got[0].Sessions[1].Taken || got[1].Sessions[0].Taken || !got[1].Sessions[1].Taken {
		t.Fatalf("wrong sessions: %+v", got)
	}
	if !markTakenSessions(days(), "20270102M-20270102A-20270103M-20270103A") {
		t.Fatal("did not recognise a fully booked fortnight")
	}
}

func TestUpcomingReservationDaysUseMelbourneWindow(t *testing.T) {
	location, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	dayAt := func(days []reservationDay, value string) (reservationDay, bool) {
		for _, day := range days {
			if day.Value == value {
				return day, true
			}
		}
		return reservationDay{}, false
	}

	beforeMorning := upcomingReservationDays(time.Date(2027, time.January, 16, 7, 59, 0, 0, location))
	if len(beforeMorning) != 4 || beforeMorning[0].Value != "2027-01-16" || len(beforeMorning[0].Sessions) != 2 {
		t.Fatalf("before morning start, reservation days = %+v", beforeMorning)
	}
	atMorning := upcomingReservationDays(time.Date(2027, time.January, 16, 8, 0, 0, 0, location))
	first, ok := dayAt(atMorning, "2027-01-16")
	if !ok || len(first.Sessions) != 1 || first.Sessions[0].Value != "Afternoon" {
		t.Fatalf("at morning start, Saturday sessions = %+v, want afternoon only", first.Sessions)
	}
	atAfternoon := upcomingReservationDays(time.Date(2027, time.January, 16, 13, 0, 0, 0, location))
	if _, ok := dayAt(atAfternoon, "2027-01-16"); ok {
		t.Fatal("Saturday remained offered after both sessions had started")
	}
	sundayWindow := upcomingReservationDays(time.Date(2027, time.January, 17, 7, 0, 0, 0, location))
	if _, ok := dayAt(sundayWindow, "2027-01-30"); !ok {
		t.Fatal("the fourteenth calendar day was omitted")
	}
	if _, ok := dayAt(sundayWindow, "2027-01-31"); ok {
		t.Fatal("a day outside the 14-calendar-day window was offered")
	}
}

func assertVisitEnded(t *testing.T, w *httptest.ResponseRecorder, discard ...string) {
	t.Helper()
	assertDemoResponse(t, w, http.StatusConflict, "Your change was not saved.", `href="/bookings">Open the current sailing planner`)
	for _, value := range append(discard, "demo_generation", `id="new-plan"`, `id="booking-history"`) {
		if strings.Contains(w.Body.String(), value) {
			t.Errorf("refusal contains %q", value)
		}
	}
	if w.Header().Get("Cache-Control") != "private, no-store" {
		t.Error("refusal can be cached")
	}
}

func generationInput(value string) string {
	return `name="demo_generation" value="` + value + `"`
}

func TestDemoNeedsPreparedDataset(t *testing.T) {
	st, db := demoStore(t)
	d := Deps{Store: st, Config: config.Config{PublicURL: demoOrigin}}
	refuseBoot := func() {
		t.Helper()
		if _, err := New(d); err == nil {
			t.Fatal("demo started without a valid SQLite text marker")
		}
	}
	refuseBoot()
	prepareGeneration(t, db)
	refuseBoot()
	for _, invalid := range []any{"", "too short", strings.ToUpper(visitA), []byte(visitA)} {
		setGeneration(t, db, invalid)
		refuseBoot()
	}
	setGeneration(t, db, visitA)
	for range 2 {
		s, err := New(d)
		if err != nil {
			t.Fatal(err)
		}
		if s.store.DemoGeneration() != visitA {
			t.Fatal("boot changed the marker in the prepared dataset")
		}
	}
	// An incorrectly prepared table must not let SQLite pick either visit.
	broken, rows := demoStore(t)
	if _, err := rows.Exec("CREATE TABLE demo_generation (id INTEGER, value TEXT, first_saturday TEXT NOT NULL DEFAULT '2027-01-16')"); err != nil {
		t.Fatal(err)
	}
	d.Store = broken
	if _, err := rows.Exec("INSERT INTO demo_generation (id,value) VALUES (1, ?), (1, ?)", visitA, visitB); err != nil {
		t.Fatal(err)
	}
	refuseBoot()
	if _, err := rows.Exec("UPDATE demo_generation SET id = 2 WHERE value = ?", visitB); err != nil {
		t.Fatal(err)
	}
	refuseBoot()
	// The old address still works as an ordinary installation, even with a
	// demo table present.
	ordinary := newDemoServer(t, st, "https://bookings.backbar.run")
	page := ordinary.request(demoMember, http.MethodGet, "/bookings?demo_generation="+visitA, nil, nil)
	assertDemoResponse(t, page, http.StatusOK, `id="new-plan"`)
	if strings.Contains(page.Body.String(), "demo_generation") || strings.Contains(page.Body.String(), "Everyone can see what you enter.") {
		t.Fatal("ordinary installation enabled demo behavior")
	}
}

func TestDemoGuardsEveryWriteRoute(t *testing.T) {
	testkit.SkipInMutationRun(t)
	t.Setenv(wordfilter.Env, "on")
	s, _ := newDemoDataset(t, visitB)

	const oldDraft = "Fictional plan from an earlier visit"
	stale := bookingValues(rand.Text(), oldDraft)
	stale.Set("demo_generation", visitA)
	writes := 0
	for _, route := range s.app.Routes().Routes() {
		switch route.Method {
		case "GET", "HEAD", "OPTIONS":
			continue
		}
		writes++
		member := demoMember
		member.Roles = []string{route.Level.RoleName()}
		path := strings.ReplaceAll(route.Path, "{id}", "1")
		t.Run(route.Pattern, func(t *testing.T) {
			w := s.request(member, route.Method, path, stale, nil)
			assertVisitEnded(t, w, oldDraft, stale.Get("attempt"), visitB)
		})
	}
	if writes != 2 {
		t.Fatalf("check the new set of %d write routes", writes)
	}
	foreign := map[string]string{"Origin": "https://other.example.org"}
	assertDemoResponse(t, s.request(demoMember, http.MethodPost, "/bookings", stale, foreign), http.StatusForbidden)
	assertDemoResponse(t, s.request(testkit.Identity{}, http.MethodPost, "/bookings", stale, nil), http.StatusUnauthorized)
	// Circuit's user access level admits any named identity.
	admin := testkit.Identity{Email: demoMember.Email, Roles: []string{AdminRole}}
	assertVisitEnded(t, s.request(admin, http.MethodPost, "/bookings", stale, nil), oldDraft)

	const blockedDraft = "shit from an earlier visit"
	hx := map[string]string{"HX-Request": "true"}
	for _, values := range [][]string{nil, {visitB, visitB}, {visitA}} {
		draft := bookingValues(rand.Text(), blockedDraft)
		draft["demo_generation"] = values
		w := s.request(demoMember, http.MethodPost, "/bookings?demo_generation="+visitB, draft, hx)
		assertVisitEnded(t, w, blockedDraft, draft.Get("attempt"), visitB)
		if w.Header().Get("HX-Redirect") != "/bookings?visit=ended" {
			t.Fatal("HTMX refusal did not navigate away from the old form")
		}
	}
	landing := s.request(demoMember, http.MethodGet, "/bookings?visit=ended", nil, nil)
	assertDemoResponse(t, landing, http.StatusOK, "Your change was not saved.", `href="/bookings">Open the current sailing planner`)
	if strings.Contains(landing.Body.String(), `id="new-plan"`) {
		t.Fatal("the reset notice redisplayed a booking form")
	}

	// An ordinary rejection of a current draft still renders the form
	// result and cancellation forms with the marker.
	setup := bookingValues(rand.Text(), "Safety boat practice")
	setup.Set("demo_generation", visitB)
	assertDemoResponse(t, s.request(demoMember, http.MethodPost, "/bookings", setup, nil), http.StatusSeeOther)
	current := bookingValues(rand.Text(), blockedDraft)
	current.Set("demo_generation", visitB)
	w := s.request(demoMember, http.MethodPost, "/bookings?demo_generation="+visitA, current, hx)
	assertDemoResponse(t, w, http.StatusUnprocessableEntity, wordfilter.Message, `id="booking-result" hx-swap-oob="outerHTML"`, `action="/bookings/1/cancel"`)
	if strings.Count(w.Body.String(), generationInput(visitB)) != 2 {
		t.Fatal("current refusal did not retain the generation in both forms")
	}
}

func TestDemoCancellationAcrossReset(t *testing.T) {
	testkit.SkipInMutationRun(t)
	visit := func(generation, purpose string) (demoServer, *sql.DB, url.Values) {
		t.Helper()
		s, db := newDemoDataset(t, generation)
		for _, name := range []string{purpose, "A later plan"} {
			form := bookingValues(rand.Text(), name)
			form.Set("demo_generation", generation)
			assertDemoResponse(t, s.request(demoMember, http.MethodPost, "/bookings", form, nil), http.StatusSeeOther)
		}
		page := s.request(demoMember, http.MethodGet, "/bookings?before=2", nil, nil)
		assertDemoResponse(t, page, http.StatusOK, purpose)
		cancel := regexp.MustCompile(`(?s)<form[^>]*action="/bookings/1/cancel"[^>]*>(.*?)</form>`).FindStringSubmatch(page.Body.String())
		if len(cancel) != 2 || !strings.Contains(cancel[1], generationInput(generation)) ||
			!strings.Contains(cancel[1], `name="before" value="2"`) || strings.Contains(cancel[1], `name="attempt"`) ||
			strings.Count(page.Body.String(), generationInput(generation)) != 2 {
			t.Fatal("expected the create form and cancellation with the generation and history cursor")
		}
		return s, db, url.Values{"demo_generation": {generation}, "before": {"2"}}
	}

	const cancelPath = "/bookings/1/cancel"
	_, _, held := visit(visitA, "Plan before the reset")
	fresh, db, current := visit(visitB, "Plan after the reset")
	hx := map[string]string{"HX-Request": "true"}
	stale := fresh.request(demoMember, http.MethodPost, cancelPath+"?demo_generation="+visitB, held, hx)
	assertVisitEnded(t, stale, "Plan before the reset", "Plan after the reset")
	if stale.Header().Get("HX-Redirect") != "/bookings?visit=ended" {
		t.Fatal("stale HTMX cancellation did not leave the old planner")
	}
	history := fresh.request(demoMember, http.MethodGet, "/bookings?before=2", nil, hx)
	assertDemoResponse(t, history, http.StatusOK, "Active plan", generationInput(visitB))
	if strings.Contains(history.Body.String(), `id="booking-result"`) {
		t.Fatal("a history page turn could replace the generation of an open draft")
	}
	for range 2 {
		page := fresh.request(demoMember, http.MethodPost, cancelPath+"?demo_generation="+visitA, current, hx)
		assertDemoResponse(t, page, http.StatusOK, "Cancelled plan", "Plan after the reset", `name="before" value="2"`)
	}
	checkRecord := func(id int, wantStatus string, wantRevision int) {
		t.Helper()
		var status string
		var revision int
		if err := db.QueryRowContext(t.Context(), "SELECT status, revision FROM bookings WHERE id = ?", id).Scan(&status, &revision); err != nil {
			t.Fatal(err)
		}
		if status != wantStatus || revision != wantRevision {
			t.Errorf("plan %d became %s at revision %d, want %s at revision %d", id, status, revision, wantStatus, wantRevision)
		}
	}
	checkRecord(1, "cancelled", 2)

	// A serving copy left running must also stop writing if the marker has
	// changed since startup, even when the posted marker matches its forms.
	setGeneration(t, db, visitA)
	assertVisitEnded(t, fresh.request(demoMember, http.MethodPost, "/bookings/2/cancel", current, hx))
	const obsolete = "Draft from the obsolete process"
	add := bookingValues(rand.Text(), obsolete)
	add.Set("demo_generation", visitB)
	assertVisitEnded(t, fresh.request(demoMember, http.MethodPost, "/bookings", add, hx), obsolete)
	checkRecord(2, "active", 1)
	page := fresh.request(demoMember, http.MethodGet, "/bookings", nil, nil)
	if strings.Contains(page.Body.String(), obsolete) {
		t.Fatal("an obsolete serving copy saved a plan")
	}
}

func TestDemoRefusesNewPlansWhenFull(t *testing.T) {
	s, db := newDemoDataset(t, visitA)
	if _, err := db.ExecContext(t.Context(), `
		WITH RECURSIVE rows(n) AS (VALUES (1) UNION ALL SELECT n+1 FROM rows WHERE n < 1000)
		INSERT INTO bookings(owner_email, day, session, purpose, status, revision, created_at, updated_at)
		SELECT 'past@example.org', '2027-01-16', 'Morning', 'Earlier plan', 'cancelled', 2,
			'2026-12-27T00:00:00Z', '2026-12-27T00:00:00Z' FROM rows`); err != nil {
		t.Fatal(err)
	}
	const purpose = "Training with the sailing coach"
	form := bookingValues(rand.Text(), purpose)
	form.Set("demo_generation", visitA)
	const notice = "The shared demo has reached its saved plan limit. You can save another plan after the next reset."
	plain := s.request(demoMember, http.MethodPost, "/bookings", form, nil)
	assertDemoResponse(t, plain, http.StatusUnprocessableEntity, notice, `value="`+purpose+`"`, generationInput(visitA))
	hx := s.request(demoMember, http.MethodPost, "/bookings", form, map[string]string{"HX-Request": "true"})
	assertDemoResponse(t, hx, http.StatusUnprocessableEntity, notice, `id="booking-result" hx-swap-oob="outerHTML"`, generationInput(visitA))
}
