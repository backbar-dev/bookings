//go:build kittest

package web_test

import (
	"github.com/uppertoe/vps-app-kit/testkit"
	"github.com/uppertoe/vps-app-template/internal/config"
	"github.com/uppertoe/vps-app-template/internal/store/planner"
	"github.com/uppertoe/vps-app-template/internal/web"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDailyPlanner(t *testing.T) {
	signer := testkit.SignedIdentity(t, "bookings")
	// The trial manifest is in internal/store/planner, outside the signer’s parent search.
	t.Setenv("GATEWAY_SENDS_TEAM", "true")
	st, err := planner.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := web.New(web.Deps{Config: config.Config{PublicURL: "https://bookings.example.invalid", Zone: zone}, Site: web.Site{Name: "bookings", Planner: true}})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()
	for _, c := range []struct {
		team, path string
		status     int
		want       string
	}{
		{"", "/?view=week", 401, "Sign-in"},
		{"trial-a", "/?day=2099-01-01&hours=4", 200, "12:00–16:00"},
		{"trial-b", "/?day=2099-01-01&hours=4&view=week", 200, "14:00–18:00"},
		{"trial-a", "/?day=2020-01-01&hours=2", 200, "No times match this duration."},
		{"trial-a", "/?hours=0", 422, "Choose a room duration"},
		{"trial-a", "/?hours=5", 422, "Choose a room duration"},
		{"trial-a", "/?hours=2&hours=3", 422, "Choose a room duration"},
		{"trial-a", "/?hours=1.5&view=week", 422, "Choose a room duration"},
		{"trial-a", "/?day=2027-01-01&view=week", 200, "28 December 2026 – 3 January 2027"},
		{"", "/", 401, "Sign-in"}, {"trial-a", "/?day=2026-04-05", 200, "Sunday 5 April 2026"}, {"trial-b", "/?day=2026-10-04", 200, "Sunday 4 October 2026"}, {"trial-a", "/?day=2026-02-29", 422, "valid calendar date"},
	} {
		req := httptest.NewRequest("GET", c.path, nil)
		if c.team != "" {
			id := testkit.Identity{Email: "jamie@demo.example.invalid", Team: c.team, Roles: []string{"user"}}
			id.Sign(req)
			signer.Sign(req)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		html := w.Body.String()
		if w.Code != c.status || !strings.Contains(html, c.want) {
			t.Errorf("%s: got %d, wanted %d containing %s", c.path, w.Code, c.status, c.want)
		}
		if c.status == 200 && strings.Count(html, `id="hours"`) != 1 {
			t.Error("missing room duration control")
		}
		if c.status == 200 && strings.Contains(c.path, "view=week") {
			if !strings.Contains(html, `name="view" value="week"`) {
				t.Error("duration form loses weekly view")
			}
			returnLink := `href="/?day=2027-01-01"`
			if strings.Contains(c.path, "hours=4") {
				returnLink = `href="/?day=2099-01-01&amp;hours=4"`
			}
			if strings.Count(html, `<h3 class="week-day">`) != 7 || strings.Count(html, "week-item week-item--muted") != 28 || !strings.Contains(html, returnLink) {
				t.Error("missing weekly grid or return link")
			}
			continue
		}
		if c.status == 200 {
			for _, part := range []string{"08:00–12:30", "13:00–17:30", "21:00–22:00", "Clubroom", "Occupied", "synthetic"} {
				if !strings.Contains(html, part) {
					t.Errorf("missing %s", part)
				}
			}
			if strings.Contains(html, "/notes") || strings.Contains(html, "owner_email") {
				t.Error("unexpected private fields or notes")
			}
		}
	}
}

func TestPlannerBuildJournal(t *testing.T) {
	signer := testkit.SignedIdentity(t, "bookings")
	const destination = "https://journal.example.invalid/bookings?format=html&source=demo"
	const link = `<p><a href="https://journal.example.invalid/bookings?format=html&amp;source=demo">How this was built</a></p>`
	for _, builtURL := range []string{"", destination} {
		for _, path := range []string{"/", "/?view=week"} {
			name := "unset"
			if builtURL != "" {
				name = "configured"
			}
			t.Run(name+path, func(t *testing.T) {
				srv, err := web.New(web.Deps{
					Config:          config.Config{PublicURL: "http://127.0.0.1:8186"},
					Site:            web.Site{Name: "bookings", Planner: true},
					PlannerBuiltURL: builtURL,
				})
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest("GET", path, nil)
				testkit.Identity{Email: "jamie@demo.example.invalid", Roles: []string{"user"}}.Sign(req)
				signer.Sign(req)
				w := httptest.NewRecorder()
				srv.Handler().ServeHTTP(w, req)
				if w.Code != 200 {
					t.Fatalf("status = %d, want 200", w.Code)
				}
				_, footer, found := strings.Cut(w.Body.String(), `<footer class="footer">`)
				footer, _, closed := strings.Cut(footer, "</footer>")
				if !found || !closed || !strings.Contains(footer, "This trial saves no bookings.") {
					t.Fatal("missing synthetic planner footer")
				}
				if builtURL == "" {
					if strings.Contains(footer, "How this was built") {
						t.Fatal("unexpected link without a configured destination")
					}
				} else if strings.Count(footer, link) != 1 {
					t.Fatal("expected one build journal link in the footer")
				}
				if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
					t.Fatal("expected framing to remain disabled")
				}
			})
		}
	}
}

func TestPlannerBuildJournalInvalidConfiguration(t *testing.T) {
	for _, url := range []string{"/journal", "http://journal.example.invalid/", "https://user@journal.example.invalid/"} {
		t.Run(url, func(t *testing.T) {
			_, err := web.New(web.Deps{
				Config:          config.Config{PublicURL: "http://127.0.0.1:8186"},
				Site:            web.Site{Name: "bookings", Planner: true},
				PlannerBuiltURL: url,
			})
			if err == nil || !strings.Contains(err.Error(), "BUILT_URL") {
				t.Fatalf("expected BUILT_URL configuration error, got %v", err)
			}
		})
	}
}
