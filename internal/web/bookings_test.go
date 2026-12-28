package web

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/testkit"
	"github.com/backbar-dev/circuit/wordfilter"
)

func bookingPost(h http.Handler, path, email string, values url.Values, htmx bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", origin)
	r.Header.Set(gateway.HeaderEmail, email)
	r.Header.Set(gateway.HeaderRoles, "user")
	if htmx {
		r.Header.Set("HX-Request", "true")
	}
	r.RemoteAddr = testkit.ProxyAddress + ":40000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func bookingValues(attempt, purpose string) url.Values {
	return url.Values{"attempt": {attempt}, "day": {"2027-01-16"}, "session": {"Morning"}, "purpose": {purpose}}
}

func TestBookingJourneyAndOwnership(t *testing.T) {
	h := newServer(t, Site{})
	if w := get(h, "/bookings", "", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous list = %d", w.Code)
	}
	post := func(path, email, purpose string, htmx bool) *httptest.ResponseRecorder {
		return bookingPost(h, path, email, bookingValues(rand.Text(), purpose), htmx)
	}
	if w := post("/bookings", "ann@example.org", "Training", false); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/bookings#plan-1" {
		t.Fatalf("save = %d at %q", w.Code, w.Header().Get("Location"))
	}
	if w := get(h, "/bookings", "ann@example.org", "user"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Training") {
		t.Fatalf("owner list = %d %s", w.Code, w.Body.String())
	}
	if w := get(h, "/bookings", "bea@example.org", "user"); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "Training") {
		t.Fatalf("another member list = %d %s", w.Code, w.Body.String())
	}
	if w := post("/bookings", "bea@example.org", "", true); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "purpose") {
		t.Fatalf("invalid htmx save = %d %s", w.Code, w.Body.String())
	}
	// The first ID is deterministic because this handler uses a fresh store.
	cancel := func(email string, htmx bool) *httptest.ResponseRecorder {
		return bookingPost(h, "/bookings/1/cancel", email, nil, htmx)
	}
	if w := cancel("bea@example.org", false); w.Code != http.StatusNotFound {
		t.Fatalf("other member cancel = %d %s", w.Code, w.Body.String())
	}
	if w := cancel("ann@example.org", true); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Cancelled") {
		t.Fatalf("owner cancel = %d %s", w.Code, w.Body.String())
	}
	if w := cancel("ann@example.org", false); w.Code != http.StatusSeeOther {
		t.Fatalf("repeat cancel = %d %s", w.Code, w.Body.String())
	}
}

func TestClubNativePlainSaveReceiptWithoutScripts(t *testing.T) {
	const member = "alex@example.org"
	site := nativeSite
	site.ClubVisit = true
	site.Native = true
	h := newServer(t, site)

	saved := bookingPost(h, "/bookings", member, bookingValues(rand.Text(), "Training sail"), false)
	where := saved.Header().Get("Location")
	if saved.Code != http.StatusSeeOther || !regexp.MustCompile(`^/bookings\?saved=1\.[0-9]+#plan-1$`).MatchString(where) {
		t.Fatalf("native demo save = %d at %q", saved.Code, saved.Header().Get("Location"))
	}
	path, _, _ := strings.Cut(where, "#")
	receipt := get(h, path, member, "user")
	if receipt.Code != http.StatusOK || !strings.Contains(receipt.Body.String(), `<li id="plan-1"`) || !strings.Contains(receipt.Body.String(), `role="status">Your plan is saved.</p>`) {
		t.Fatalf("native demo receipt is missing from the server-rendered plan: %d %s", receipt.Code, receipt.Body.String())
	}
	reused := get(h, "/bookings?saved=1.1", member, "user")
	if !strings.Contains(reused.Body.String(), "That plan is no longer") || strings.Contains(reused.Body.String(), `id="plan-1"`) {
		t.Fatal("a receipt with a different creation time opened a reused plan number")
	}
	fragmentOnly := get(h, "/bookings", member, "user")
	if strings.Contains(fragmentOnly.Body.String(), `role="status">Your plan is saved.</p>`) {
		t.Fatal("an ordinary plan link showed a save receipt without the receipt marker")
	}

	htmx := bookingPost(h, "/bookings", member, bookingValues(rand.Text(), "Another sail"), true)
	if htmx.Code != http.StatusOK || htmx.Header().Get("Location") != "" || !strings.Contains(htmx.Body.String(), "Your plan is saved.") || strings.Contains(htmx.Body.String(), "saved=2") {
		t.Fatalf("htmx save response changed: %d at %q: %s", htmx.Code, htmx.Header().Get("Location"), htmx.Body.String())
	}

	cancelled := bookingPost(h, "/bookings/1/cancel", member, nil, false)
	if cancelled.Code != http.StatusSeeOther || cancelled.Header().Get("Location") != "/bookings#plan-1" {
		t.Fatalf("cancellation redirect changed: %d at %q", cancelled.Code, cancelled.Header().Get("Location"))
	}
	staleReceipt := get(h, path, member, "user")
	if strings.Contains(staleReceipt.Body.String(), `role="status">Your plan is saved.</p>`) {
		t.Fatal("a cancelled plan showed a save receipt")
	}

	ordinary := newServer(t, nativeSite)
	plain := bookingPost(ordinary, "/bookings", member, bookingValues(rand.Text(), "Training sail"), false)
	if plain.Code != http.StatusSeeOther || plain.Header().Get("Location") != "/bookings#plan-1" {
		t.Fatalf("ordinary save redirect changed: %d at %q", plain.Code, plain.Header().Get("Location"))
	}
}

func TestClubNativeSaveReceiptFindsAnOlderPlan(t *testing.T) {
	const member = "alex@example.org"
	const receiptText = `role="status">Your plan is saved.</p>`
	site := nativeSite
	site.ClubVisit = true
	site.Native = true
	h := newServer(t, site)

	save := func(purpose string) string {
		t.Helper()
		w := bookingPost(h, "/bookings", member, bookingValues(rand.Text(), purpose), false)
		if w.Code != http.StatusSeeOther {
			t.Fatalf("save %q: status %d", purpose, w.Code)
		}
		return w.Header().Get("Location")
	}
	original := save("First outing")
	for i := range bookingPageSize {
		save(fmt.Sprintf("Later outing %d", i))
	}
	path, _, _ := strings.Cut(original, "#")
	marker := strings.TrimPrefix(path, "/bookings?")
	target := "/bookings?before=2&" + marker
	follow := func() *httptest.ResponseRecorder {
		t.Helper()
		w := get(h, path, member, "user")
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != target+"#plan-1" {
			t.Fatalf("older receipt: status %d, location %q", w.Code, w.Header().Get("Location"))
		}
		return get(h, target, member, "user")
	}

	view := follow()
	assertDemoResponse(t, view, http.StatusOK, `id="plan-1"`, "First outing", receiptText)
	if strings.Contains(view.Body.String(), "Later outing") {
		t.Fatal("the older receipt still showed the latest page")
	}

	for _, invalid := range []struct{ path, account string }{
		{"/bookings?saved=1.1", member},
		{path, "another-account@example.org"},
	} {
		view := get(h, invalid.path, invalid.account, "user")
		assertDemoResponse(t, view, http.StatusOK, "That plan is no longer in this account.")
		if view.Header().Get("Location") != "" || strings.Contains(view.Body.String(), "First outing") {
			t.Fatal("an unverified receipt reached the plan")
		}
	}

	cancelled := bookingPost(h, "/bookings/1/cancel", member, url.Values{"before": {"2"}}, false)
	assertDemoResponse(t, cancelled, http.StatusSeeOther)
	view = follow()
	assertDemoResponse(t, view, http.StatusOK, `id="plan-1"`, "First outing", "Cancelled plan")
	if strings.Contains(view.Body.String(), receiptText) {
		t.Fatal("an older cancelled plan showed a save receipt")
	}
}

func TestBookingPurposeHints(t *testing.T) {
	site := nativeSite
	site.ClubVisit = true
	h := newServer(t, site)
	check := func(server http.Handler, query, roles, want string) {
		t.Helper()
		w := get(server, "/bookings?"+query, "alex@example.org", roles)
		if strings.Contains(w.Body.String(), "data-suggested") != (want != "") {
			t.Errorf("wrong draft marker for %q (%s)", query, roles)
		}
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `name="purpose" type="text" maxlength="120" required value="`+want+`"`) {
			t.Errorf("purpose for %q (%s), status %d, want %q", query, roles, w.Code, want)
		}
	}
	for _, id := range []string{"001", "006", "011", "014"} {
		check(h, "dinghy=SBSC-DGY-"+id, "user", "Sail SBSC-DGY-"+id)
	}
	const one = "dinghy=SBSC-DGY-001"
	const race = "example=regatta"
	check(h, race, "user", "Regatta practice")
	for _, query := range []string{"", "dinghy=SBSC-DGY-007", "dinghy=SBSC-DGY-015", "dinghy=sbsc-dgy-001", "dinghy=SBSC-TRL-001", one + "&" + one, one + "&" + race, race + "&" + race, "example=other", race + "&before=10", one + "&before=10"} {
		check(h, query, "user", "")
	}
	check(h, one, "user,admin", "Sail SBSC-DGY-001")
	check(h, race, "user,admin", "Regatta practice")
	site.ClubVisit = false
	plain := newServer(t, site)
	check(plain, one, "user", "")
	check(plain, race, "user", "")
}

func TestBookingWordFilterRefusalPreservesDraft(t *testing.T) {
	t.Setenv(wordfilter.Env, "on")
	const member = "alex@example.org"
	const purpose = `shit <b>reef & wind</b>`
	for _, mode := range []struct {
		name string
		htmx bool
	}{{"htmx", true}, {"plain", false}} {
		t.Run(mode.name, func(t *testing.T) {
			h := newServer(t, Site{})
			for _, saved := range []string{"Training sail", "Safety boat"} {
				w := bookingPost(h, "/bookings", member, bookingValues(rand.Text(), saved), false)
				if w.Code != http.StatusSeeOther {
					t.Fatalf("seed save = %d", w.Code)
				}
			}
			attempt := rand.Text()
			draft := bookingValues(attempt, purpose)
			draft.Set("day", "2027-01-24")
			draft.Set("session", "Afternoon")
			draft.Set("before", "2")
			w := bookingPost(h, "/bookings", member, draft, mode.htmx)
			body := w.Body.String()
			if w.Code != http.StatusUnprocessableEntity || w.Header().Get("Cache-Control") != "private, no-store" ||
				w.Header().Get("HX-Replace-Url") != "" {
				t.Fatalf("refusal = %d, headers %v", w.Code, w.Header())
			}
			for _, want := range []string{
				`id="booking-history"`,
				`id="booking-result"`,
				`name="before" value="2"`,
				`name="attempt" value="` + attempt + `"`,
				wordfilter.Message,
				"Training sail",
			} {
				if !strings.Contains(body, want) {
					t.Errorf("refusal is missing %q", want)
				}
			}
			if strings.Contains(body, "Safety boat") || strings.Contains(body, purpose) {
				t.Error("refusal switched history pages or exposed unescaped draft HTML")
			}
			if mode.htmx {
				if !strings.Contains(body, `id="booking-result" hx-swap-oob="outerHTML"`) || strings.Contains(body, `id="new-plan"`) {
					t.Error("refusal did not return the out-of-band result and history fragment")
				}
			} else {
				for _, want := range []string{
					`id="new-plan"`,
					`value="2027-01-24" selected`,
					`value="Afternoon" required checked`,
					`value="shit &lt;b&gt;reef &amp; wind&lt;/b&gt;"`,
				} {
					if !strings.Contains(body, want) {
						t.Errorf("plain refusal is missing %q", want)
					}
				}
			}
			history := get(h, "/bookings", member, "user")
			if history.Code != http.StatusOK || strings.Count(history.Body.String(), "Active plan") != 2 ||
				strings.Contains(history.Body.String(), `id="plan-3"`) {
				t.Fatal("refused draft changed saved plans")
			}
			draft.Set("purpose", "Reef check")
			retry := bookingPost(h, "/bookings", member, draft, mode.htmx)
			if mode.htmx {
				if retry.Code != http.StatusOK || !strings.Contains(retry.Body.String(), `id="plan-3"`) ||
					!strings.Contains(retry.Body.String(), "Reef check") {
					t.Errorf("HTMX retry with the same attempt = %d", retry.Code)
				}
			} else if retry.Code != http.StatusSeeOther || retry.Header().Get("Location") != "/bookings#plan-3" {
				t.Errorf("plain retry with the same attempt = %d, location %q", retry.Code, retry.Header().Get("Location"))
			}
		})
	}
}

func TestBookingWordFilterRefusalDoesNotSwapCancellation(t *testing.T) {
	t.Setenv(wordfilter.Env, "on")
	h := newServer(t, Site{})
	const member = "alex@example.org"
	if w := bookingPost(h, "/bookings", member, bookingValues(rand.Text(), "Training sail"), false); w.Code != http.StatusSeeOther {
		t.Fatalf("seed save = %d", w.Code)
	}
	w := bookingPost(h, "/bookings/1/cancel", member, url.Values{"purpose": {"shit"}}, true)
	if w.Code != http.StatusUnprocessableEntity || w.Header().Get("Cache-Control") != "private, no-store" ||
		w.Header().Get("HX-Reswap") != "none" || !strings.Contains(w.Body.String(), wordfilter.Message) ||
		strings.Contains(w.Body.String(), `id="booking-result"`) {
		t.Fatalf("cancellation refusal = %d, headers %v", w.Code, w.Header())
	}
	if w := get(h, "/bookings", member, "user"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Active plan") ||
		strings.Contains(w.Body.String(), "Cancelled plan") {
		t.Fatal("refused cancellation changed the plan")
	}
}

func TestBookingsRenderInHarbourGlassShell(t *testing.T) {
	site := nativeSite
	site.Title = "South Bay Bookings"
	site.Pack = "harbour-glass"
	site.Native = true
	site.Material = "glass"
	site.Navigation = "sidebar"
	site.Texture = "none"
	site.States = "symbols"
	site.Units = "plain"
	site.Masthead = "plain"
	h := newServer(t, site)
	w := get(h, "/bookings", "member@example.org", "user")
	for _, want := range []string{
		"class=\"layout layout--pack native\"",
		"<p class=\"bar-title\" aria-hidden=\"true\">Bookings</p>",
		"Your <span class=\"hl\">sailing plans</span>",
		"does not reserve a boat",
		"Save this plan",
	} {
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), want) {
			t.Errorf("Harbour Glass booking page does not show %q (status %d)", want, w.Code)
		}
	}
}

func TestBookingClubVisitHandoff(t *testing.T) {
	const member = "alex@example.org"
	const registerLink = `href="https://register.demo.backbar.run/assets?q=trolley" rel="noreferrer">Find a trolley`
	const checklistLink = `href="https://southbay.backbar.run/handbook/booking-club-boats/" rel="noreferrer">Pack for the day <small>Front desk</small>`
	const boat = `href="https://register.demo.backbar.run/assets/`
	const ask = `href="https://requests.demo.backbar.run/requests/new?example=outing`
	const morning = ask + `&amp;day=2027-01-16&amp;session=Morning" rel="noreferrer">Ask about this plan`
	const afternoon = ask + `&amp;day=2027-01-16&amp;session=Afternoon" rel="noreferrer">Ask about this plan`
	site := nativeSite
	site.Pack = "harbour-glass"
	site.Native = true
	check := func(w *httptest.ResponseRecorder, am, pm int) {
		t.Helper()
		if w.Code != http.StatusOK {
			t.Fatalf("booking page returned %d", w.Code)
		}
		shared := 0
		if am+pm > 0 {
			shared = 1
		}
		for link, want := range map[string]int{
			registerLink: shared, checklistLink: shared, `aria-label="For this outing"`: shared,
			ask: am + pm, morning: am, afternoon: pm,
			boat: am + pm, boat + `SBSC-DGY-001"`: am, boat + `SBSC-DGY-014"`: pm,
		} {
			if got := strings.Count(w.Body.String(), link); got != want {
				t.Errorf("found %d links matching %q, want %d", got, link, want)
			}
		}
	}
	save := func(h http.Handler, purpose, session string) *httptest.ResponseRecorder {
		values := bookingValues(rand.Text(), purpose)
		values.Set("session", session)
		return bookingPost(h, "/bookings", member, values, true)
	}

	check(get(newServer(t, site), "/bookings", member, "user"), 0, 0)
	site.ClubVisit = true
	h := newServer(t, site)
	page := get(h, "/bookings", member, "user")
	check(page, 0, 0)
	if !strings.Contains(page.Body.String(), "Everyone can see what you enter. Use fictional details only. The demo resets every 12 hours.") || strings.Contains(page.Body.String(), "Only you can see this plan") {
		t.Fatal("the shared sailing planner must explain who can see the plan")
	}
	if strings.Contains(page.Body.String(), "Personal record") || !strings.Contains(page.Body.String(), "Anyone using this demo account can see and cancel these plans.") {
		t.Error("saved plans must make shared cancellation clear")
	}
	check(get(h, "/bookings", member, "user,admin"), 0, 0)
	check(save(h, "Sail SBSC-DGY-001", "Morning"), 1, 0)
	check(save(h, "Sail SBSC-DGY-014", "Afternoon"), 1, 1)
	check(get(h, "/bookings", member, "user"), 1, 1)
	check(get(h, "/bookings", member, "user,admin"), 1, 1)
	check(bookingPost(h, "/bookings/2/cancel", member, nil, true), 1, 0)
	check(bookingPost(h, "/bookings/1/cancel", member, nil, true), 0, 0)
	check(get(h, "/bookings", member, "user"), 0, 0)

	for _, purpose := range []string{"Sail SBSC-DGY-001 now", "Sail SBSC-DGY-015"} {
		result := save(h, purpose, "Morning")
		if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), purpose) || strings.Contains(result.Body.String(), boat) {
			t.Errorf("expected %q as plain text", purpose)
		}
	}

	standardSite := site
	standardSite.ClubVisit = false
	standard := newServer(t, standardSite)
	check(save(standard, "Sail SBSC-DGY-001", "Morning"), 0, 0)
	check(get(standard, "/bookings", member, "user"), 0, 0)
}

func TestBookingLostReplyAndDifferentDraft(t *testing.T) {
	h := newServer(t, Site{})
	const member = "alex@example.org"
	key := func(r *httptest.ResponseRecorder, name string) string {
		t.Helper()
		values := regexp.MustCompile(`name="` + name + `" value="([A-Z2-7]+)"`).FindStringSubmatch(r.Body.String())
		if len(values) != 2 {
			t.Fatalf("missing %s in response %d", name, r.Code)
		}
		return values[1]
	}
	post := func(v url.Values) *httptest.ResponseRecorder { return bookingPost(h, "/bookings", member, v, true) }
	attempt := key(get(h, "/bookings", member, "user"), "attempt")
	v := bookingValues(attempt, "Safety boat")
	for range 2 {
		w := post(v)
		if w.Code != http.StatusOK || key(w, "attempt") == attempt || strings.Count(w.Body.String(), "Safety boat") != 1 {
			t.Fatalf("ambiguous save on replay, status %d", w.Code)
		}
	}
	v.Set("purpose", "Junior coaching")
	w := bookingPost(h, "/bookings", member, v, false)
	if w.Code != 422 || !strings.Contains(w.Body.String(), `value="Junior coaching"`) || key(w, "attempt") != attempt {
		t.Fatal("a plain conflict must retain the changed draft")
	}
	v.Set("separate_attempt", key(w, "separate_attempt"))
	v.Set("separate_details", "2027-01-16/Morning/Junior coaching")
	for range 2 {
		w = post(v)
		if w.Code != http.StatusOK || strings.Count(w.Body.String(), "Junior coaching") != 1 || strings.Count(w.Body.String(), "Safety boat") != 1 {
			t.Fatalf("separate save not replayable, status %d", w.Code)
		}
	}
}

func TestBookingAcrossForms(t *testing.T) {
	h := newServer(t, Site{})
	const member = "alex@example.org"
	post := func(v url.Values) *httptest.ResponseRecorder { return bookingPost(h, "/bookings", member, v, true) }
	for _, purpose := range []string{"Training", "Coaching"} {
		if w := post(bookingValues(rand.Text(), purpose)); w.Code != http.StatusOK {
			t.Fatalf("first save = %d", w.Code)
		}
	}
	v := bookingValues(rand.Text(), " Training ")
	w := post(v)
	if w.Code != 422 || !strings.Contains(w.Body.String(), `name="separate_attempt"`) {
		t.Fatalf("no prompt for matching details, status %d", w.Code)
	}
	v.Set("separate_attempt", v.Get("attempt"))
	v.Set("separate_details", "2027-01-16/Morning/Training")
	v.Set("purpose", "Coaching")
	if w := post(v); w.Code != 422 {
		t.Fatalf("consent applied to different details, status %d", w.Code)
	}
	v.Set("purpose", "Training")
	for range 2 {
		if w := post(v); w.Code != http.StatusOK || strings.Count(w.Body.String(), "Active plan") != 3 {
			t.Fatalf("explicit second save or replay = %d", w.Code)
		}
	}
}

func TestBookingCanCancelAnOlderPlan(t *testing.T) {
	h := newServer(t, Site{})
	const member = "alex@example.org"
	var original url.Values
	for i := range bookingPageSize + 1 {
		v := bookingValues(rand.Text(), fmt.Sprintf("Sail %02d", i))
		if i == 0 {
			original = v
		}
		if w := bookingPost(h, "/bookings", member, v, false); w.Code != http.StatusSeeOther {
			t.Fatalf("save %d = %d", i, w.Code)
		}
	}
	next := "/bookings?before=2"
	first := get(h, "/bookings", member, "user").Body.String()
	if strings.Contains(first, "Sail 00") || !strings.Contains(first, `href="`+next+`#booking-history"`) {
		t.Fatal("expected a bounded first page and a link to earlier plans")
	}
	w := get(h, next, member, "user")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "/bookings/1/cancel") {
		t.Fatal("oldest active plan cannot be reached")
	}
	// A delayed retry may refer to a plan that has left the latest page.
	retry := bookingPost(h, "/bookings", member, original, false)
	if retry.Code != http.StatusSeeOther || retry.Header().Get("Location") != next+"#plan-1" {
		t.Errorf("retried save points to %q, want the page containing plan 1", retry.Header().Get("Location"))
	}
	refresh := bookingPost(h, "/bookings", member, original, true)
	if refresh.Code != http.StatusOK || !strings.Contains(refresh.Body.String(), `id="plan-1"`) ||
		refresh.Header().Get("HX-Replace-Url") != next {
		t.Error("retried save did not return its plan and history page")
	}
	// An error must not switch to the newest ten records underneath the draft.
	draft := bookingValues(rand.Text(), "   ")
	draft.Set("before", "2")
	for _, enhanced := range []bool{false, true} {
		failed := bookingPost(h, "/bookings", member, draft, enhanced)
		if failed.Code != http.StatusUnprocessableEntity || !strings.Contains(failed.Body.String(), "Sail 00") ||
			strings.Contains(failed.Body.String(), "Sail 01") || failed.Header().Get("HX-Replace-Url") != "" {
			t.Fatalf("invalid save left the older page (HTMX %v)", enhanced)
		}
	}
	v := url.Values{"before": {"2"}}
	w = bookingPost(h, "/bookings/1/cancel", member, v, true)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Sail 00") || !strings.Contains(w.Body.String(), "Cancelled") ||
		strings.Contains(w.Body.String(), "booking-picker") || strings.Contains(w.Body.String(), "Sail 01") {
		t.Fatal("cancel should only refresh the current history page")
	}
	w = bookingPost(h, "/bookings/1/cancel", member, v, false)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != next+"#plan-1" {
		t.Fatal("plain cancellation retry lost its place")
	}
	draft.Set("purpose", "Next outing")
	saved := bookingPost(h, "/bookings", member, draft, true)
	if saved.Code != http.StatusOK || !strings.Contains(saved.Body.String(), "Next outing") ||
		strings.Contains(saved.Body.String(), "Sail 00") || saved.Header().Get("HX-Replace-Url") != "/bookings" {
		t.Fatal("successful save must show the new plan and reset the history URL")
	}
}
