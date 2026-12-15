package web

import (
	"net/http"
	"time"

	"github.com/uppertoe/vps-app-template/internal/store/planner"
)

type daySlot struct{ Start, End, State string }
type dailyRow struct {
	Name    string
	Room    bool
	Matches []string
	Slots   []daySlot
}
type occupiedRow struct {
	Name   string
	Ranges []string
}

type dayPage struct {
	Hours                                int
	Date, Heading, Previous, Next, Error string
	Rows                                 []dailyRow
	Occupied                             []occupiedRow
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
	var hours int
	if raw := r.URL.Query()["hours"]; len(raw) > 0 {
		if len(raw) != 1 || (raw[0] != "" && (len(raw[0]) != 1 || raw[0] < "1" || raw[0] > "4")) {
			s.render(w, r, 422, "planner.html", "Daily planner", dayPage{Date: date, Error: "Choose a room duration between one and four hours."})
			return
		}
		if raw[0] != "" {
			hours = int(raw[0][0] - '0')
		}
	}
	if r.URL.Query().Get("view") == "week" {
		s.render(w, r, 200, "week.html", "Weekly planner", weekFor(day, now, hours))
		return
	}
	v := dayPage{Hours: hours, Date: date, Heading: day.Format("Monday 2 January 2006"), Previous: day.AddDate(0, 0, -1).Format(time.DateOnly), Next: day.AddDate(0, 0, 1).Format(time.DateOnly)}
	v.Rows = availability(day, now)
	v.Occupied = occupiedTimes(v.Rows)
	for i, row := range v.Rows {
		if hours > 0 && row.Room {
			v.Rows[i].Matches = roomTimes(row.Slots, hours)
		}
	}
	s.render(w, r, 200, "planner.html", "Daily planner", v)
}

// Daily and weekly views classify each slot against the same Melbourne clock.
func availability(day, now time.Time) []dailyRow {
	zone := day.Location()
	local := now.In(zone)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone)
	var rows []dailyRow
	for _, resource := range planner.Resources {
		row := dailyRow{Name: resource.Name, Room: !resource.Boat}
		busy := syntheticBusy(resource, day)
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
type plannerWeekDay struct {
	Date, Label string
	Resources   []freeHours
}
type weekPage struct {
	Hours                         int
	Heading, Previous, Next, Date string
	Days                          []plannerWeekDay
	DayHeading                    string        `json:"-"`
	Occupied                      []occupiedRow `json:"-"`
}

func weekFor(day, now time.Time, hours int) weekPage {
	monday := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	v := weekPage{Hours: hours,
		Heading:    monday.Format("2 January 2006") + " – " + monday.AddDate(0, 0, 6).Format("2 January 2006"),
		Date:       day.Format(time.DateOnly),
		DayHeading: day.Format("Monday 2 January 2006"),
		Previous:   day.AddDate(0, 0, -7).Format(time.DateOnly),
		Next:       day.AddDate(0, 0, 7).Format(time.DateOnly),
	}
	for i := 0; i < 7; i++ {
		d := monday.AddDate(0, 0, i)
		summary := plannerWeekDay{Date: d.Format(time.DateOnly), Label: d.Format("Mon 2 Jan")}
		rows := availability(d, now)
		if summary.Date == v.Date {
			v.Occupied = occupiedTimes(rows)
		}
		for _, row := range rows {
			if row.Room && hours > 0 {
				summary.Resources = append(summary.Resources, freeHours{Name: row.Name, Ranges: roomTimes(row.Slots, hours), Status: "No matching times"})
			} else {
				summary.Resources = append(summary.Resources, summarise(row))
			}
		}
		v.Days = append(v.Days, summary)
	}
	return v
}

func summarise(row dailyRow) freeHours {
	result := freeHours{Name: row.Name, Status: "No free slots"}
	for _, slot := range row.Slots {
		if slot.State == "Too early" {
			result.Status = "Too early"
			break
		}
	}
	result.Ranges = slotRanges(row.Slots, "Available")
	return result
}

func occupiedTimes(rows []dailyRow) []occupiedRow {
	var occupied []occupiedRow
	for _, row := range rows {
		if ranges := slotRanges(row.Slots, "Occupied"); len(ranges) > 0 {
			occupied = append(occupied, occupiedRow{Name: row.Name, Ranges: ranges})
		}
	}
	return occupied
}

func slotRanges(slots []daySlot, state string) []string {
	var ranges []string
	var start, end string
	for _, slot := range slots {
		if slot.State != state {
			continue
		}
		if slot.Start != end {
			if start != "" {
				ranges = append(ranges, start+"–"+end)
			}
			start = slot.Start
		}
		end = slot.End
	}
	if start != "" {
		ranges = append(ranges, start+"–"+end)
	}
	return ranges
}

// Each room slot spans one hour. Keep overlapping starts within each free run.
func roomTimes(slots []daySlot, hours int) []string {
	var matches []string
	run := 0
	for i, slot := range slots {
		if slot.State != "Available" {
			run = 0
			continue
		}
		if i > 0 && slots[i-1].End != slot.Start {
			run = 0
		}
		run++
		if run >= hours {
			matches = append(matches, slots[i+1-hours].Start+"–"+slot.End)
		}
	}
	return matches
}

func init() { testPlanner = (*Server).planner }

func syntheticBusy(r planner.Resource, day time.Time) []planner.Window {
	slots := r.Slots(day)
	switch r.Name {
	case "Training dinghy 001":
		return []planner.Window{slots[day.YearDay()%2]}
	case "Clubroom":
		return []planner.Window{{Start: slots[2].Start, End: slots[3].End}, slots[10]}
	case "Training room":
		return []planner.Window{slots[5]}
	}
	return nil
}
