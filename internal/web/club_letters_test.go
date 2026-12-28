package web

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"

	"github.com/backbar-dev/bookings/internal/store"
)

func TestClubLettersProjectsFixedDemoAccounts(t *testing.T) {
	club, db := newDemoDataset(t, visitA)
	member := testkit.Identity{Email: "member@example.com", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "admin@example.com", Roles: []string{"user", AdminRole}}
	other := testkit.Identity{Email: "other@example.com", Roles: []string{"user"}}
	melbourne := time.FixedZone("AEDT", 11*60*60)
	at := time.Date(2027, 1, 16, 8, 55, 0, 0, melbourne)
	adminSavedAt := at
	club.app.store.WithClock(func() time.Time { return at })

	read := func() []clubLetter {
		t.Helper()
		letters, err := club.app.clubLetters(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return letters
	}
	if got := read(); len(got) != 0 {
		t.Fatalf("empty demo returned %d letters", len(got))
	}

	save := func(who testkit.Identity, session, text string) {
		t.Helper()
		form := bookingValues(rand.Text(), text)
		form.Set("session", session)
		form.Set("demo_generation", visitA)
		assertDemoResponse(t, club.request(who, http.MethodPost, "/bookings", form, nil), http.StatusSeeOther)
	}
	save(admin, "Afternoon", "Private draft from administrator")
	for n := range 22 {
		if n != 21 {
			at = at.Add(time.Second)
		}
		save(member, "Morning", fmt.Sprintf("Private draft %d", n))
	}
	lastSave := at
	at = at.Add(250 * time.Millisecond)
	cancelledAt := at
	form := url.Values{"demo_generation": {visitA}}
	for range 2 {
		assertDemoResponse(t, club.request(member, http.MethodPost, "/bookings/23/cancel", form, nil), http.StatusSeeOther)
		at = at.Add(time.Second)
	}
	save(other, "Afternoon", "Private draft from another account")

	letters := read()
	if len(letters) != 20 {
		t.Fatalf("got %d letters, want 20", len(letters))
	}
	cancelled := letters[0]
	if cancelled.Account != "member" || cancelled.Kind != "cancelled" || cancelled.Record != "23" ||
		cancelled.At != cancelledAt.UnixMilli() || cancelled.Subject != "Morning, Saturday 16 January 2027 — plan cancelled" {
		t.Fatalf("unexpected latest event: %+v", cancelled)
	}
	if letters[1].Kind != "saved" || letters[1].At != lastSave.UnixMilli() ||
		letters[2].At != lastSave.UnixMilli() || letters[1].Record != "23" || letters[2].Record != "22" {
		t.Errorf("incorrect save time or timestamp tie order: %+v", letters[1:3])
	}
	last := letters[len(letters)-1]
	if last.Account != "admin" || last.Record != "1" || last.Kind != "saved" || last.At != adminSavedAt.UnixMilli() ||
		last.Subject != "Afternoon, Saturday 16 January 2027 — plan saved" {
		t.Errorf("expected one letter for the older admin plan: %+v", last)
	}
	for i, letter := range letters {
		if letter.Sample || letter.Comment != "" || strings.Contains(letter.Body, "Private") ||
			strings.Contains(letter.Subject, "@") || strings.Contains(letter.Body, "@") || letter.Record == "24" {
			t.Errorf("unexpected message data: %+v", letter)
		}
		if i > 0 && (letters[i-1].At < letter.At || letter.Kind != "saved") {
			t.Errorf("incorrect order or repeated cancellation: %+v", letter)
		}
	}
	for _, ms := range []int64{cancelled.At, letters[1].At, cancelled.At - 1} {
		url := fmt.Sprintf("/bookings?before=24&notice=%d", ms)
		res := club.request(member, http.MethodGet, url, nil, nil)
		gone := ms == cancelled.At-1
		if res.Code != http.StatusOK || strings.Contains(res.Body.String(), `id="plan-23"`) == gone ||
			strings.Contains(res.Body.String(), "That plan is no longer") != gone {
			t.Errorf("notice at %d opened the wrong plan or missed its row (status %d)", ms, res.Code)
		}
	}
	if !slices.Equal(letters, read()) {
		t.Fatal("repeated read changed the letters")
	}

	ordinary := newDemoServer(t, club.app.store, "https://bookings.backbar.run")
	if got, err := ordinary.app.clubLetters(t.Context()); len(got) != 0 || err != nil {
		t.Fatalf("ordinary installation returned %d letters and error %v", len(got), err)
	}

	checkMailReset(t, club.app, func() {
		setGeneration(t, db, visitB)
	})
	if got, err := club.app.clubLetters(t.Context()); len(got) != 0 || !errors.Is(err, store.ErrVisitEnded) {
		t.Fatalf("stale demo returned %d letters and error %v", len(got), err)
	}
}
