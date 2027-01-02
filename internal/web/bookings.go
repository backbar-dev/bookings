package web

import (
	"crypto/rand"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/wordfilter"

	"github.com/backbar-dev/bookings/internal/config"
	"github.com/backbar-dev/bookings/internal/store"
)

type bookingDay struct {
	Value string
	Label string
}

type bookingRow struct {
	store.Booking
	DayLabel     string
	SavedReceipt bool
}

type reservationSession struct {
	Value string
	Label string
	Taken bool
}

type reservationDay struct {
	Value    string
	Label    string
	Sessions []reservationSession
}

type bookingsView struct {
	DemoGeneration        string
	Bookings              []bookingRow
	Days                  []bookingDay
	Day                   string
	Session               string
	Purpose               string
	Suggested             bool
	Error                 string
	Attempt               string
	Separate              string
	Notice                string
	ResultID              int64
	Saved                 string
	Before                int64
	Older                 int64
	SwapResult            bool
	ReservationDinghy     string
	ReservationDinghyName string
	ReservationDays       []reservationDay
	ReservationAllTaken   bool
}

// SeparateDetails keeps a checked box on a plain form from authorising
// a second copy of some other plan after an edit.
func (v bookingsView) SeparateDetails() string {
	return v.Day + "/" + v.Session + "/" + strings.TrimSpace(v.Purpose)
}

func sailingDayLabel(value string) string {
	day, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return value
	}
	return day.Format("Monday 2 January 2006")
}

const bookingPageSize = 10

func (s *Server) bookings(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err == nil && s.cfg.PublicURL == config.DemoURL && s.store.DemoGeneration() != "" {
		code := query.Get("dinghy")
		first, taken, _ := strings.Cut(r.URL.RawQuery, "&taken=")
		if clubDinghyNames[code] != "" && first == "dinghy="+code && len(query["dinghy"]) == 1 && len(query) <= 2 {
			// The link is a suggestion only. Skip loading unrelated private
			// plans and hand off to Register for the availability check.
			days := upcomingReservationDays(time.Now().In(s.zone))
			allTaken := markTakenSessions(days, taken)
			v := bookingsView{
				DemoGeneration:    s.store.DemoGeneration(),
				ReservationDinghy: code, ReservationDinghyName: clubDinghyNames[code],
				ReservationDays: days, ReservationAllTaken: allTaken,
			}
			w.Header().Set("Cache-Control", "private, no-store")
			s.render(w, r, http.StatusOK, "bookings.html", "Choose a sailing session", v)
			return
		}
	}
	if err != nil || query.Has("dinghy") {
		// Ignore the entire malformed hand-off, including any receipt or
		// pagination parameter attached to it.
		r = r.Clone(r.Context())
		r.URL.RawQuery = ""
		query = nil
	}
	if s.store.DemoGeneration() != "" && query.Get("visit") == "ended" {
		s.visitEnded(w, r, http.StatusOK)
		return
	}
	v := bookingsView{Before: bookingCursor(query.Get("before"))}
	if s.site.ClubVisit && s.site.Native && r.Header.Get("HX-Request") != "true" && len(query["saved"]) == 1 {
		v.Saved = query.Get("saved")
	}
	if s.site.ClubVisit && r.URL.RawQuery == "example=regatta" {
		v.Purpose = "Regatta practice"
		v.Suggested = true
	}
	s.showBookings(w, r, v)
}

func upcomingReservationDays(now time.Time) []reservationDay {
	location := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	lastDay := today.AddDate(0, 0, 14)
	var days []reservationDay
	for day := today; day.Before(lastDay); day = day.AddDate(0, 0, 1) {
		if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
			continue
		}
		var sessions []reservationSession
		for _, session := range []struct {
			value string
			label string
			hour  int
		}{
			{value: "Morning", label: "8 am to 12.30 pm", hour: 8},
			{value: "Afternoon", label: "1 pm to 5.30 pm", hour: 13},
		} {
			start := time.Date(day.Year(), day.Month(), day.Day(), session.hour, 0, 0, 0, location)
			if start.After(now) {
				sessions = append(sessions, reservationSession{Value: session.value, Label: session.label})
			}
		}
		if len(sessions) > 0 {
			days = append(days, reservationDay{
				Value:    day.Format(time.DateOnly),
				Label:    sailingDayLabel(day.Format(time.DateOnly)),
				Sessions: sessions,
			})
		}
	}
	return days
}

// South Bay's two training fleets use numbers 001–006 and 011–014.
var clubDinghyNames = map[string]string{
	"SBSC-DGY-001": "Single-handed training dinghy 1",
	"SBSC-DGY-002": "Single-handed training dinghy 2",
	"SBSC-DGY-003": "Single-handed training dinghy 3",
	"SBSC-DGY-004": "Single-handed training dinghy 4",
	"SBSC-DGY-005": "Single-handed training dinghy 5",
	"SBSC-DGY-006": "Single-handed training dinghy 6",
	"SBSC-DGY-011": "Two-person training dinghy 1",
	"SBSC-DGY-012": "Two-person training dinghy 2",
	"SBSC-DGY-013": "Two-person training dinghy 3",
	"SBSC-DGY-014": "Two-person training dinghy 4",
}

// The purpose stays editable. Only an exact fleet reference is a link.
func (row bookingRow) DinghyCode() string {
	code, ok := strings.CutPrefix(row.Purpose, "Sail ")
	if ok && row.Status == "active" && clubDinghyNames[code] != "" {
		return code
	}
	return ""
}

func (row bookingRow) DinghyName() string { return clubDinghyNames[row.DinghyCode()] }

// Register sends a subset of this picker's eight possible sessions in
// display order. Ignore the whole hint if even one time is now outside
// the window, unknown, repeated or out of order. Never copy it to a link.
func markTakenSessions(days []reservationDay, value string) bool {
	if value == "" || len(value) > 8*10-1 {
		return false
	}
	left := strings.Split(value, "-")
	var taken []*reservationSession
	offered := 0
	for _, day := range days {
		prefix := strings.ReplaceAll(day.Value, "-", "")
		for i := range day.Sessions {
			offered++
			session := &day.Sessions[i]
			if len(left) > 0 && left[0] == prefix+session.Value[:1] {
				taken = append(taken, session)
				left = left[1:]
			}
		}
	}
	if len(left) != 0 {
		return false
	}
	for _, session := range taken {
		session.Taken = true
	}
	return len(taken) == offered
}

func bookingCursor(value string) int64 {
	if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
		return id
	}
	return 0
}

func (s *Server) addBooking(w http.ResponseWriter, r *http.Request) {
	grant, err := s.own.Create(r.Context(), "bookings")
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "The form could not be read. Check the details and try again.", http.StatusBadRequest)
		return
	}
	v := bookingDraft(r)
	save := s.store.AddBooking
	if extra := r.PostForm.Get("separate_attempt"); extra != "" && r.PostForm.Get("separate_details") == v.SeparateDetails() {
		v.Attempt = extra
		save = s.store.AddSeparateBooking
	}
	b, err := save(r.Context(), grant, v.Attempt, v.Day, v.Session, v.Purpose)
	switch {
	case errors.Is(err, store.ErrVisitEnded):
		s.visitEnded(w, r, http.StatusConflict)
		return
	case errors.Is(err, store.ErrBookingAttempt):
		v.Attempt = ""
		v.Error = "This form is out of date. Check your saved plans before trying again."
	case errors.Is(err, store.ErrBookingMatch):
		v.Separate = v.Attempt
		// An active plan matched this member, day, session and purpose. It
		// may be on an earlier page of their history.
		day, _ := time.Parse(time.DateOnly, v.Day)
		v.Error = "You already saved this plan for the " + strings.ToLower(v.Session) + " of " + day.Format("2 January") + "."
	case errors.Is(err, store.ErrBookingChanged):
		v.Separate = rand.Text()
		v.Error = "The previous details were saved. Your changes are still here."
	case errors.Is(err, store.ErrBookingChoice):
		v.Error = "Choose one of the listed dates and sessions."
	case errors.Is(err, store.ErrBookingPurpose):
		v.Error = "Enter the purpose in one line of plain text, up to 120 characters."
	case errors.Is(err, store.ErrDemoBookingLimit):
		v.Error = "The shared demo has reached its saved plan limit. You can save another plan after the next reset."
	case err != nil:
		s.fail(w, r, err)
		return
	default:
		v.ResultID = b.ID
		v.Before = 0
		v.Attempt = ""
		v.Notice = "Your plan is saved."
		if b.Status == "cancelled" {
			v.Notice = "This plan was already cancelled. It is still cancelled."
		}
		if s.site.ClubVisit && s.site.Native && !v.SwapResult && b.Status == "active" {
			v.Saved = planReceipt(b)
		}
	}
	s.showBookings(w, r, v)
}

// bookingDraft reads the body fields after the form has been parsed.
func bookingDraft(r *http.Request) bookingsView {
	return bookingsView{
		Before:     bookingCursor(r.PostForm.Get("before")),
		Attempt:    r.PostForm.Get("attempt"),
		Day:        r.PostForm.Get("day"),
		Session:    r.PostForm.Get("session"),
		Purpose:    r.PostForm.Get("purpose"),
		SwapResult: r.Header.Get("HX-Request") == "true",
	}
}

func (s *Server) wordFilterRefused(w http.ResponseWriter, r *http.Request, ref wordfilter.Refusal) {
	w.Header().Set("Cache-Control", "private, no-store")
	if !s.currentForm(w, r) {
		return
	}
	if !s.store.DemoGenerationCurrent(r.Context()) {
		s.visitEnded(w, r, http.StatusConflict)
		return
	}
	if r.Pattern == "POST /bookings" {
		// Circuit's guard has already parsed the form.
		v := bookingDraft(r)
		v.Error = ref.Message
		s.showBookings(w, r, v)
		return
	}
	// The layout swaps 422 responses. Keep a generic refusal from
	// replacing another route's target, including the cancellation history.
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Reswap", "none")
	}
	http.Error(w, ref.Message, http.StatusUnprocessableEntity)
}

func (s *Server) cancelBooking(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		s.notFound(w, r)
		return
	}
	grant, err := s.own.Check(r.Context(), "bookings", r.PathValue("id"), ownership.Edit)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	if _, err = s.store.CancelBooking(r.Context(), grant); errors.Is(err, store.ErrVisitEnded) {
		s.visitEnded(w, r, http.StatusConflict)
		return
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	before := bookingCursor(r.PostFormValue("before"))
	s.showBookings(w, r, bookingsView{Before: before, ResultID: id, Notice: "Your plan has been cancelled."})
}

func bookingPage(before int64) string {
	if before > 0 {
		return "/bookings?before=" + strconv.FormatInt(before, 10)
	}
	return "/bookings"
}

func planReceipt(b store.Booking) string {
	return strconv.FormatInt(b.ID, 10) + "." + strconv.FormatInt(b.CreatedAt.UnixMilli(), 10)
}

func matchesPlanNotice(list []store.Booking, id int64, at string) bool {
	if len(list) == 0 || list[0].ID != id {
		return false
	}
	b := list[0]
	return at == strconv.FormatInt(b.CreatedAt.UnixMilli(), 10) ||
		(b.Status == "cancelled" && at == strconv.FormatInt(b.UpdatedAt.UnixMilli(), 10))
}

func (s *Server) showBookings(w http.ResponseWriter, r *http.Request, v bookingsView) {
	scope, err := s.own.Visible(r.Context(), "bookings")
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	list, err := s.store.Bookings(r.Context(), scope, v.Before, bookingPageSize+1)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if v.ResultID > 0 {
		// A retry can arrive after newer plans pushed its result off the page.
		displaced := len(list) > bookingPageSize && v.ResultID < list[bookingPageSize-1].ID
		if displaced {
			v.Before = v.ResultID + 1
		}
		page := bookingPage(v.Before)
		if r.Header.Get("HX-Request") != "true" {
			if v.Saved != "" {
				separator := "?"
				if strings.Contains(page, "?") {
					separator = "&"
				}
				page += separator + "saved=" + v.Saved
			}
			http.Redirect(w, r, page+"#plan-"+strconv.FormatInt(v.ResultID, 10), http.StatusSeeOther)
			return
		}
		if displaced {
			list, err = s.store.Bookings(r.Context(), scope, v.Before, bookingPageSize+1)
			if err != nil {
				s.fail(w, r, err)
				return
			}
		}
		if v.SwapResult || displaced {
			w.Header().Set("HX-Replace-Url", page)
		}
	}
	if len(list) > bookingPageSize {
		list = list[:bookingPageSize]
		v.Older = list[len(list)-1].ID
	}
	v.DemoGeneration = s.store.DemoGeneration()
	for _, day := range s.store.BookingDays() {
		v.Days = append(v.Days, bookingDay{Value: day, Label: sailingDayLabel(day)})
	}
	if v.Attempt == "" {
		v.Attempt = rand.Text()
	}
	foundReceipt := false
	for _, b := range list {
		match := v.Saved != "" && v.Saved == planReceipt(b)
		foundReceipt = foundReceipt || match
		v.Bookings = append(v.Bookings, bookingRow{
			Booking: b, DayLabel: sailingDayLabel(b.Day),
			SavedReceipt: match && b.Status == "active",
		})
	}
	// A fresh demo can reuse a plan number. Neither a native receipt nor a
	// mail notice should lead to someone else's replacement plan.
	if s.site.ClubVisit && r.Method == http.MethodGet {
		q := r.URL.Query()
		if v.Saved != "" && !foundReceipt && !q.Has("notice") {
			// Recheck an older receipt in the same account before changing pages.
			rawID, _, receipt := strings.Cut(v.Saved, ".")
			id := bookingCursor(rawID)
			if receipt && id > 0 && id < math.MaxInt64 && v.Before != id+1 {
				older, err := s.store.Bookings(r.Context(), scope, id+1, 1)
				if err != nil {
					s.fail(w, r, err)
					return
				}
				if len(older) == 1 && v.Saved == planReceipt(older[0]) {
					w.Header().Set("Cache-Control", "private, no-store")
					http.Redirect(w, r, bookingPage(id+1)+"&saved="+v.Saved+"#plan-"+rawID, http.StatusSeeOther)
					return
				}
			}
		}
		if (v.Saved != "" && !foundReceipt) || (q.Has("notice") && !matchesPlanNotice(list, v.Before-1, q.Get("notice"))) {
			w.Header().Set("Cache-Control", "private, no-store")
			s.render(w, r, http.StatusOK, "visit-ended.html", "Plan unavailable", "That plan is no longer in this account.")
			return
		}
	}
	status := http.StatusOK
	if v.Error != "" {
		status = http.StatusUnprocessableEntity
	}
	if r.Header.Get("HX-Request") == "true" {
		s.renderPartial(w, r, status, "booking-update", v)
		return
	}
	s.render(w, r, status, "bookings.html", "Bookings", v)
}
