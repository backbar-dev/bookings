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
	if r.URL.Query().Get("view") == "week" {
		s.render(w, r, 200, "week.html", "Weekly planner", weekFor(day, now))
		return
	}
	v := dayPage{Date: date, Heading: day.Format("Monday 2 January 2006"), Previous: day.AddDate(0, 0, -1).Format(time.DateOnly), Next: day.AddDate(0, 0, 1).Format(time.DateOnly)}
	v.Rows = availability(day, now)
	s.render(w, r, 200, "planner.html", "Daily planner", v)
}

// Daily and weekly views classify each slot against the same Melbourne clock.
func availability(day, now time.Time) []dailyRow {
	zone := day.Location()
	local := now.In(zone)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone)
	var rows []dailyRow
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
			row.Slots = append(row.Slots, daySlot{slot.Start.In(zone).Format("15:04"), slot.End.In(zone).Format("15:04"), state})
		}
		rows = append(rows, row)
	}

	return rows
}

type freeHours struct {
	Name   string
	Ranges []string
	Status string
}
type weekDay struct {
	Date, Label string
	Resources   []freeHours
}
type weekPage struct {
	Heading, Previous, Next, Date string
	Days                          []weekDay
}

func weekFor(day, now time.Time) weekPage {
	monday := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	v := weekPage{
		Heading:  monday.Format("2 January 2006") + " – " + monday.AddDate(0, 0, 6).Format("2 January 2006"),
		Date:     day.Format(time.DateOnly),
		Previous: day.AddDate(0, 0, -7).Format(time.DateOnly),
		Next:     day.AddDate(0, 0, 7).Format(time.DateOnly),
	}
	for i := 0; i < 7; i++ {
		d := monday.AddDate(0, 0, i)
		summary := weekDay{Date: d.Format(time.DateOnly), Label: d.Format("Mon 2 Jan")}
		for _, row := range availability(d, now) {
			summary.Resources = append(summary.Resources, summarise(row))
		}
		v.Days = append(v.Days, summary)
	}
	return v
}

func summarise(row dailyRow) freeHours {
	result := freeHours{Name: row.Name, Status: "No free slots"}
	var start, end string
	for _, slot := range row.Slots {
		if slot.State == "Too early" {
			result.Status = "Too early"
		}
		if slot.State != "Available" {
			continue
		}
		if slot.Start != end {
			if start != "" {
				result.Ranges = append(result.Ranges, start+"–"+end)
			}
			start = slot.Start
		}
		end = slot.End
	}
	if start != "" {
		result.Ranges = append(result.Ranges, start+"–"+end)
	}
	return result
}
