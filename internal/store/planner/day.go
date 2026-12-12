package planner

import "time"

// Window contains only the UTC endpoints of an interval.
type Window struct{ Start, End time.Time }

func (w Window) Overlaps(other Window) bool {
	return w.Start.Before(other.End) && other.Start.Before(w.End)
}

type Resource struct {
	Name string
	Boat bool
}

var Resources = []Resource{{"Training dinghy 001", true}, {"Southerly", true}, {"Clubroom", false}, {"Training room", false}}

// Session accepts a single half-day or a provisional one to four room hours.
// Build each endpoint from civil time, as midnight may have a different offset.
func (r Resource) Session(day time.Time, start, end string) (Window, bool) {
	parse := func(clock string) (time.Time, error) {
		return time.ParseInLocation("2006-01-02 15:04", day.Format(time.DateOnly)+" "+clock, day.Location())
	}
	a, e1 := parse(start)
	b, e2 := parse(end)
	if e1 != nil || e2 != nil || a.Format("15:04") != start || b.Format("15:04") != end {
		return Window{}, false
	}
	ok := a.Minute() == 0 && b.Minute() == 0 && a.Hour() >= 8 && b.Hour() <= 22 && b.After(a) && b.Sub(a) <= 4*time.Hour
	if r.Boat {
		ok = start == "08:00" && end == "12:30" || start == "13:00" && end == "17:30"
	}
	return Window{a.UTC(), b.UTC()}, ok
}

func (r Resource) Slots(day time.Time) []Window {
	if r.Boat {
		am, _ := r.Session(day, "08:00", "12:30")
		pm, _ := r.Session(day, "13:00", "17:30")
		return []Window{am, pm}
	}
	var slots []Window
	for hour := 8; hour < 22; hour++ {
		a := time.Date(day.Year(), day.Month(), day.Day(), hour, 0, 0, 0, day.Location())
		slots = append(slots, Window{a.UTC(), a.Add(time.Hour).UTC()})
	}
	return slots
}

// SyntheticBusy repeats a fictional timetable. No member data is read.
func (r Resource) SyntheticBusy(day time.Time) []Window {
	slots := r.Slots(day)
	switch r.Name {
	case "Training dinghy 001":
		return []Window{slots[day.YearDay()%2]}
	case "Clubroom":
		return []Window{{slots[2].Start, slots[3].End}, slots[10]}
	case "Training room":
		return []Window{slots[5]}
	}
	return nil
}
