package web

import (
	"net/http"
	"time"

	"github.com/uppertoe/vps-app-template/internal/store/planner"
)

type daySlot struct{ Start, End, State string }
type dailyRow struct {
	Name  string
	Slots []daySlot
}
type dayPage struct {
	Date, Heading, Previous, Next, Error string
	Rows                                 []dailyRow
}

func (s *Server) planner(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	now := time.Now().In(s.zone)
	date := r.URL.Query().Get("day")
	if date == "" {
		date = now.Format(time.DateOnly)
	}
	day, err := time.ParseInLocation(time.DateOnly, date, s.zone)
	if err != nil || day.Year() < 1 || day.Year() > 9998 {
		s.render(w, r, 422, "planner.html", "Daily planner", dayPage{Error: "Choose a valid calendar date."})
		return
	}
	today, _ := time.ParseInLocation(time.DateOnly, now.Format(time.DateOnly), s.zone)
	v := dayPage{Date: date, Heading: day.Format("Monday 2 January 2006"), Previous: day.AddDate(0, 0, -1).Format(time.DateOnly), Next: day.AddDate(0, 0, 1).Format(time.DateOnly)}
	for _, resource := range planner.Resources {
		row := dailyRow{Name: resource.Name}
		busy := resource.SyntheticBusy(day)
		for _, slot := range resource.Slots(day) {
			state := "Available"
			if slot.Start.Before(now) {
				state = "Closed"
			} else if resource.Boat && day.After(today.AddDate(0, 0, 14)) {
				state = "Too early"
			}
			for _, blocked := range busy {
				if slot.Overlaps(blocked) {
					state = "Occupied"
					break
				}
			}
			row.Slots = append(row.Slots, daySlot{slot.Start.In(s.zone).Format("15:04"), slot.End.In(s.zone).Format("15:04"), state})
		}
		v.Rows = append(v.Rows, row)
	}
	s.render(w, r, 200, "planner.html", "Daily planner", v)
}
