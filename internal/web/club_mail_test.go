package web

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"

	"github.com/backbar-dev/bookings/internal/config"
	"github.com/backbar-dev/bookings/internal/store"
)

func TestClubMailRoute(t *testing.T) {
	open := func(publicURL string, prepared bool) (http.Handler, error) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "demo.db")
		if prepared {
			if err := store.PrepareDemoData(t.Context(), path); err != nil {
				return nil, err
			}
		}
		st, err := store.Open(t.Context(), path)
		if err != nil {
			return nil, err
		}
		t.Cleanup(func() { _ = st.Close() })
		srv, err := New(Deps{
			Config: config.Config{PublicURL: publicURL},
			Store:  st,
			Site:   Site{Name: "bookings", Title: "South Bay Bookings"},
		})
		if err != nil {
			return nil, err
		}
		return srv.Handler(), nil
	}
	request := func(h http.Handler, method, target string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, nil)
		r.RemoteAddr = testkit.ProxyAddress + ":40000"
		if method == http.MethodPost {
			r.Header.Set("Origin", config.DemoURL)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	ordinary, err := open("https://bookings.backbar.run", true)
	if err != nil {
		t.Fatal(err)
	}
	ordinaryMail := request(ordinary, http.MethodGet, "https://bookings.backbar.run/club-mail.json")
	unknown := request(ordinary, http.MethodGet, "https://bookings.backbar.run/not-a-route")
	if ordinaryMail.Code != http.StatusNotFound || ordinaryMail.Code != unknown.Code {
		t.Fatalf("ordinary prepared store exposed club mail: /club-mail.json=%d, unknown=%d", ordinaryMail.Code, unknown.Code)
	}

	signer := testkit.SignedIdentity(t, "bookings")
	demo, err := open(config.DemoURL, true)
	if err != nil {
		t.Fatal(err)
	}
	plain := request(demo, http.MethodGet, config.DemoURL+"/club-mail.json")
	queried := request(demo, http.MethodGet, config.DemoURL+"/club-mail.json?account=member&ignored=value")
	if plain.Code != http.StatusOK || queried.Code != http.StatusOK || queried.Header().Get("Content-Type") != "application/json" || queried.Header().Get("Cache-Control") != "no-store" || queried.Body.String() != plain.Body.String() {
		t.Fatalf("public demo read with ignored query = %d, content-type %q, cache-control %q, body %q", queried.Code,
			queried.Header().Get("Content-Type"), queried.Header().Get("Cache-Control"), queried.Body.String())
	}
	if posted := request(demo, http.MethodPost, config.DemoURL+"/club-mail.json"); posted.Code != http.StatusMethodNotAllowed {
		t.Fatalf("public demo POST = %d, want %d", posted.Code, http.StatusMethodNotAllowed)
	}

	if _, err := open(config.DemoURL, false); err == nil {
		t.Fatal("the exact demo address started with an unprepared database")
	}
	for _, near := range []string{config.DemoURL + "/", config.DemoURL + ":443", strings.ToUpper(config.DemoURL)} {
		h, err := open(near, true)
		if err != nil {
			t.Fatalf("prepared store at near-match origin %q did not start: %v", near, err)
		}
		if w := request(h, http.MethodGet, config.DemoURL+"/club-mail.json"); w.Code != http.StatusNotFound {
			t.Errorf("near-match origin %q exposed club mail: %d", near, w.Code)
		}
	}

	// The public shell has no account. Only a signed visit to the app
	// itself can select one of the two fictional inboxes.
	for _, want := range []string{"", "member", "admin"} {
		r := httptest.NewRequest(http.MethodHead, config.DemoURL+"/bookings", nil)
		r.Header.Set("X-Club-Inbox", "1")
		if want != "" {
			id := testkit.Identity{Email: want + "@example.com", Roles: []string{"user"}}
			if want == "admin" {
				id.Roles = append(id.Roles, AdminRole)
			}
			id.Sign(r)
			signer.Sign(r)
		}
		response := httptest.NewRecorder()
		demo.ServeHTTP(response, r)
		if got := response.Header().Get("X-Club-Inbox"); got != want {
			t.Fatalf("selected inbox %q, want %q (status %d)", got, want, response.Code)
		}
		if want != "" && (response.Code != http.StatusNoContent || response.Header().Get("Cache-Control") != "private, no-store" || response.Body.Len() != 0) {
			t.Fatalf("expected a private, empty HEAD for %s, got %d", want, response.Code)
		}
	}
}

func checkMailReset(t *testing.T, s *Server, reset func()) {
	t.Helper()
	get := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/club-mail.json", nil)
		w := httptest.NewRecorder()
		s.clubMail(w, r)
		return w
	}
	first := get()
	if first.Code != 200 || len(first.Body.Bytes()) <= 3 {
		t.Fatal("expected a populated inbox before reset")
	}
	deadline := s.clubInbox.until
	if next := get(); next.Body.String() != first.Body.String() || s.clubInbox.until != deadline || deadline.IsZero() {
		t.Fatal("second read did not reuse the current answer")
	}
	reset()
	if stale := get(); stale.Code != http.StatusServiceUnavailable || stale.Body.String() != "[]" || stale.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("warm inbox survived reset")
	}
}
