package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/backbar"
	"github.com/backbar-dev/circuit/frame"
	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/testkit"

	"github.com/backbar-dev/bookings/internal/config"
	"github.com/backbar-dev/bookings/internal/store"
)

const origin = "https://starter.example.org"

func newServer(t *testing.T, site Site) http.Handler {
	t.Helper()
	return testServer(t, site).Handler()
}

func testServer(t *testing.T, site Site) *Server {
	t.Helper()
	return configuredServer(t, site, config.Config{PublicURL: origin})
}

func configuredServer(t *testing.T, site Site, cfg config.Config) *Server {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if site.Title == "" {
		site = Site{Title: "South Bay Bookings", Organisation: "Org", ContactEmail: "help@example.org", AuthURL: "https://auth.example.org", DataClass: "none"}
	}
	srv, err := New(Deps{Config: cfg, Store: st, Log: slog.New(slog.NewTextHandler(os.Stderr, nil)), Site: site})
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func TestDeclaredRoutes(t *testing.T) {
	file, err := backbar.LoadDir(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if err := backbar.CheckRouter(testServer(t, Site{}).Routes(), file); err != nil {
		t.Fatal(err)
	}
}

// Keep the headers under test and send them from the proxy that testkit
// configures for the router.
func proxyRequest(method, target string, body io.Reader) *http.Request {
	r := httptest.NewRequest(method, target, body)
	r.RemoteAddr = testkit.ProxyAddress + ":40000"
	return r
}

func get(h http.Handler, path, email, roles string) *httptest.ResponseRecorder {
	r := proxyRequest("GET", path, nil)
	if email != "" {
		r.Header.Set(gateway.HeaderEmail, email)
		r.Header.Set(gateway.HeaderRoles, roles)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestPagesRender(t *testing.T) {
	h := newServer(t, Site{})
	for _, c := range []struct {
		path, email, roles string
		status             int
		contains           string
	}{
		{"/", "", "", 200, "Open the sailing planner"},
		{"/", "ann@example.org", "user", 200, "Open the sailing planner"},
		{"/privacy", "", "", 200, "holds no personal information"},
		{"/bookings", "ann@example.org", "user", 200, "Saved plans"},
		{"/bookings", "", "", 401, "Sign-in is required"},
		{"/admin", "ann@example.org", "user", 403, "You do not have access to this page"},
		{"/admin", "ann@example.org", "user,admin", 200, "Administration"},
	} {
		w := get(h, c.path, c.email, c.roles)
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.contains) {
			t.Errorf("%s as %q: %d, want %d containing %q", c.path, c.roles, w.Code, c.status, c.contains)
		}
	}
	for _, email := range []string{"", "ann@example.org"} {
		if w := get(h, "/notes", email, "user"); w.Code != http.StatusNotFound {
			t.Errorf("retired notes route as %q answered %d, want 404", email, w.Code)
		}
	}
}

func TestAdminLinkOnlyForAdmins(t *testing.T) {
	h := newServer(t, Site{})
	if strings.Contains(get(h, "/bookings", "a@example.org", "user").Body.String(), `href="/admin"`) {
		t.Error("a user who is not in the group sees the admin link")
	}
	if !strings.Contains(get(h, "/bookings", "a@example.org", "user,admin").Body.String(), `href="/admin"`) {
		t.Error("a group member does not see the admin link")
	}
}

func TestAdminPageLinks(t *testing.T) {
	ordinary := get(newServer(t, Site{}), "/admin", "admin@example.org", "user,admin")
	if ordinary.Code != http.StatusOK || !strings.Contains(ordinary.Body.String(), `href="/bookings">Open the sailing planner`) {
		t.Fatalf("ordinary admin page is missing its planner link: status %d", ordinary.Code)
	}
	if strings.Contains(ordinary.Body.String(), "register.demo.backbar.run/reservations") {
		t.Fatal("ordinary admin page links to the club demo's Register reservations")
	}

	club := nativeSite
	club.ClubVisit = true
	shared := get(newServer(t, club), "/admin", "admin@example.org", "user,admin")
	if shared.Code != http.StatusOK || !strings.Contains(shared.Body.String(), `href="/bookings">Open the sailing planner`) ||
		!strings.Contains(shared.Body.String(), `href="https://register.demo.backbar.run/reservations" rel="noreferrer">My reservations in Register`) {
		t.Fatalf("club admin page is missing its planner or Register link: status %d", shared.Code)
	}
}

func TestClubNavigationAfterSwitchingAccounts(t *testing.T) {
	site := nativeSite
	site.ClubVisit = true
	h := newServer(t, site)
	for _, roles := range []string{"user", "user,admin"} {
		w := get(h, "/bookings", "visitor@example.org", roles)
		for _, link := range []string{">Front desk</a>", ">Bookings</a>", ">Register</a>", ">Requests</a>", "Check race times"} {
			if !strings.Contains(w.Body.String(), link) {
				t.Errorf("%s lacks %s", roles, link)
			}
		}
		if strings.Contains(w.Body.String(), `href="/admin"`) {
			t.Errorf("%s links to the setup example", roles)
		}
	}
}

func TestPlannerDemoSwitch(t *testing.T) {
	const rd = "https%3A%2F%2Fstarter.example.org%2Fbookings"
	t.Setenv(frame.EnvAncestor, "")
	t.Setenv(frame.EnvBuiltURL, "")
	t.Setenv(frame.EnvSwitchAdminRole, "")
	t.Setenv(frame.EnvSwitchURL, "https://demo.example.com/demo/switch?rd="+rd)
	cfg, err := frame.FromEnv(origin, "bookings")
	if err != nil {
		t.Fatal(err)
	}
	site := nativeSite
	site.ClubVisit = true
	demo := testServer(t, site)
	demo.demoSwitch = cfg
	disabled := newServer(t, site)
	ordinary := testServer(t, nativeSite)
	ordinary.demoSwitch = cfg
	for _, tc := range []struct{ roles, name, target, label string }{
		{"user", "Member", "admin", "Switch to administrator"},
		{"user,admin", "Administrator", "member", "Switch to member"},
	} {
		const email = "sailor@example.org"
		w := get(demo.Handler(), "/bookings?example=regatta", email, tc.roles)
		body := w.Body.String()
		if w.Code != http.StatusOK || strings.Count(body, `class="demo-switch"`) != 1 {
			t.Fatalf("%s: want one switch on planner, status %d", tc.roles, w.Code)
		}
		for _, want := range []string{
			"<strong>" + tc.name + "</strong>", ">Saved plans · " + tc.name + "</h2>",
			`href="https://demo.example.com/demo/switch?as=` + tc.target + `&amp;rd=` + rd + `">` + tc.label + `</a>`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: missing %q", tc.roles, want)
			}
		}
		for _, h := range []http.Handler{disabled, ordinary.Handler()} {
			w := get(h, "/bookings", email, tc.roles)
			if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "demo-switch") || !strings.Contains(w.Body.String(), ">Saved plans</h2>") {
				t.Errorf("unconfigured or non-club planner changed for %s", tc.roles)
			}
		}
	}
	if strings.Contains(get(demo.Handler(), "/bookings", "", "").Body.String(), "demo-switch") {
		t.Error("anonymous response included a switch")
	}
}

func TestHealthBanner(t *testing.T) {
	banner := "It is not yet approved to hold the sensitive information it is built for"
	if strings.Contains(get(newServer(t, Site{}), "/", "", "").Body.String(), banner) {
		t.Fatal("banner shown on an app that is not a health app")
	}
	h := newServer(t, Site{Title: "x", ContactEmail: "h@example.org", HealthUnattested: true})
	for _, p := range []string{"/", "/bookings"} {
		if !strings.Contains(get(h, p, "a@example.org", "user").Body.String(), banner) {
			t.Errorf("%s lacks the banner", p)
		}
	}
}

// Every URL a page refers to must be served, with the immutable cache.
func TestAssetURLsResolve(t *testing.T) {
	h := newServer(t, Site{})
	page := get(h, "/", "", "").Body.String()
	urls := regexp.MustCompile(`(?:href|src)="(/(?:static|brand)/[^"]+)"`).FindAllStringSubmatch(page, -1)
	if len(urls) < 6 {
		t.Fatalf("found only %d asset URLs", len(urls))
	}
	for _, m := range urls {
		u := strings.ReplaceAll(m[1], "&amp;", "&")
		w := get(h, u, "", "")
		body, _ := io.ReadAll(w.Body)
		if w.Code != 200 || len(body) == 0 || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s: %d, %d bytes, %q", u, w.Code, len(body), w.Header().Get("Cache-Control"))
		}
	}
}

// The kit's router caps every request body at 64 KiB before anything parses
// it; an oversized post is refused and saves nothing.
func TestOversizedBodyRefused(t *testing.T) {
	h := newServer(t, Site{})
	big := strings.Repeat("x", 70<<10)
	r := proxyRequest("POST", "/bookings", strings.NewReader(url.Values{"attempt": {"AAAAAAAAAAAAAAAAAAAAAAAAAA"}, "day": {"2027-01-16"}, "session": {"Morning"}, "purpose": {big}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", origin)
	r.Header.Set("HX-Request", "true")
	r.Header.Set(gateway.HeaderEmail, "ann@example.org")
	r.Header.Set(gateway.HeaderRoles, "user")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code == http.StatusOK {
		t.Fatalf("an oversized post was accepted")
	}
	if strings.Contains(get(h, "/bookings", "ann@example.org", "user").Body.String(), "xxxxxxxxxx") {
		t.Fatal("an oversized booking was saved")
	}
}

func TestBackbarSignOut(t *testing.T) {
	const action = origin + "/_backbar/sign-out"
	submit := regexp.MustCompile(`<form method="post" action="` + regexp.QuoteMeta(action) + `">\s*<button type="submit"`)
	for _, supplied := range []string{"", action} {
		cfg := config.Config{PublicURL: origin, SignOutURL: supplied}
		for _, native := range []bool{false, true} {
			site := nativeSite
			site.Native = native
			h := configuredServer(t, site, cfg).Handler()
			body := get(h, "/bookings", "ann@example.org", "user").Body.String()
			want := 1
			if native {
				want++ // Account sheet as well as the main menu.
			}
			if len(submit.FindAllString(body, -1)) != want || strings.Count(body, ">Sign out</button>") != want ||
				strings.Contains(body, "/logout") {
				t.Errorf("native=%t: want %d same-origin sign-out forms and no legacy link", native, want)
			}
			if strings.Contains(get(h, "/", "", "").Body.String(), action) {
				t.Errorf("native=%t: a visitor was offered sign-out", native)
			}
		}
	}
}

// Standalone providers keep the return link.
func TestSignOutReturnsHere(t *testing.T) {
	h := configuredServer(t, Site{}, config.Config{PublicURL: origin, StandaloneAuthelia: true}).Handler()
	want := `href="https://auth.example.org/logout?rd=` + url.QueryEscape(origin+"/") + `"`
	if body := get(h, "/bookings", "a@example.org", "user").Body.String(); !strings.Contains(body, want) {
		t.Errorf("the sign-out link does not carry the app's address; want %s", want)
	}
}

// The menu says who is signed in, by the name the gateway gives or, without
// one, the email address, and says nothing to a visitor.
func TestSignedInAs(t *testing.T) {
	h := newServer(t, Site{})
	label := `<span class="menu-who-label">You are signed in as:</span>`
	r := proxyRequest("GET", "/bookings", nil)
	r.Header.Set(gateway.HeaderEmail, "silver.heron@example.org")
	r.Header.Set(gateway.HeaderUser, "Silver Heron")
	r.Header.Set(gateway.HeaderRoles, "user")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	body := w.Body.String()
	if !strings.Contains(body, label+` <span class="menu-who-name">Silver Heron</span>`) {
		t.Errorf("the menu does not show the display name under the label:\n%s", body)
	}
	if strings.Index(body, label) > strings.Index(body, ">Sign out<") {
		t.Error("the label comes after Sign out")
	}
	if !strings.Contains(get(h, "/bookings", "ann@example.org", "user").Body.String(), `<span class="menu-who-name">ann@example.org</span>`) {
		t.Error("without a display name the menu does not show the email address")
	}
	if strings.Contains(get(h, "/", "", "").Body.String(), "You are signed in as:") {
		t.Error("a visitor who is not signed in sees the label")
	}
}

func TestClubContact(t *testing.T) {
	testkit.SkipInMutationRun(t)
	site := nativeSite
	site.ContactEmail = "help@example.org"
	site.ClubVisit = true
	h := newServer(t, site)
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/", 200}, {"/privacy", 200}, {"/admin", 403},
	} {
		w := get(h, tc.path, "member@example.org", "user")
		html := w.Body.String()
		if w.Code != tc.want || strings.Contains(html, site.ContactEmail) || !strings.Contains(html, `href="https://southbay.backbar.run/handbook/"`) {
			t.Errorf("%s returned %d, want %d with a Front desk link and no sample contact", tc.path, w.Code, tc.want)
		}
	}
	guest := get(h, "/bookings", "", "")
	if guest.Code != http.StatusUnauthorized || !strings.Contains(guest.Body.String(), "On the home page, choose “Open the sailing planner” to try again.") {
		t.Errorf("club visitor got %d without the planner recovery instruction", guest.Code)
	}
	missing := bookingPost(h, "/bookings/unknown/cancel", "member@example.org", nil, false)
	if missing.Code != http.StatusNotFound || !strings.Contains(missing.Body.String(), `href="/bookings">Return to sailing plans`) {
		t.Errorf("missing plan returned %d without the planner return", missing.Code)
	}
	site.ClubVisit = false
	page := get(newServer(t, site), "/privacy", "", "")
	if page.Code != 200 || !strings.Contains(page.Body.String(), "mailto:"+site.ContactEmail) {
		t.Error("ordinary privacy page lost the site's contact")
	}
	if html := get(newServer(t, site), "/admin", "member@example.org", "user").Body.String(); !strings.Contains(html, `href="/">Return to the home page`) {
		t.Error("ordinary signed-in user error page does not return home")
	}
}
