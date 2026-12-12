package web

import (
	"reflect"
	"testing"
	"time"
)

func TestWeeklyAvailability(t *testing.T) {
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	parse := func(s string) time.Time {
		d, err := time.ParseInLocation(time.DateOnly, s, zone)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, c := range []struct{ selected, monday, sunday, next string }{
		{"2026-04-05", "2026-03-30", "2026-04-05", "2026-04-12"},
		{"2026-10-04", "2026-09-28", "2026-10-04", "2026-10-11"},
		{"2027-01-01", "2026-12-28", "2027-01-03", "2027-01-08"},
	} {
		day := parse(c.selected)
		now := day.AddDate(0, 0, -7)
		v := weekFor(day, now, 0)
		if len(v.Days) != 7 || v.Date != c.selected || v.Days[0].Date != c.monday || v.Days[6].Date != c.sunday || v.Next != c.next {
			t.Fatalf("wrong week %s", v.Heading)
		}
		if next := weekFor(parse(v.Next), now, 0); next.Previous != c.selected || next.Days[0].Date != parse(c.sunday).AddDate(0, 0, 1).Format(time.DateOnly) {
			t.Fatal(next.Heading)
		}
		for _, d := range v.Days {
			if len(d.Resources) != 4 {
				t.Fatalf("missing resource: %s", d.Date)
			}
			for i, want := range map[int][]string{1: {"08:00–12:30", "13:00–17:30"}, 2: {"08:00–10:00", "12:00–18:00", "19:00–22:00"}, 3: {"08:00–13:00", "14:00–22:00"}} {
				if got := d.Resources[i].Ranges; !reflect.DeepEqual(got, want) {
					t.Errorf("%s: %v, want %v", d.Date, got, want)
				}
			}
		}
	}
}

func TestWeeklyBoatLimit(t *testing.T) {
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	for _, month := range []time.Month{time.March, time.September} {
		now := time.Date(2026, month, 25, 23, 30, 0, 0, zone)
		day := now.AddDate(0, 0, 14)
		day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zone)
		v := weekFor(day, now.UTC(), 0)
		for _, d := range v.Days {
			boat := d.Resources[1]
			if d.Date <= day.Format(time.DateOnly) {
				if len(boat.Ranges) != 2 {
					t.Error(d.Date, boat)
				}
			} else if len(boat.Ranges) != 0 || boat.Status != "Too early" {
				t.Error(d.Date, boat)
			}
			if len(d.Resources[2].Ranges) != 3 {
				t.Error("room limit", d.Date)
			}
		}
	}
}

func TestWeekOccupiedTimesUseSelectedDay(t *testing.T) {
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.December, 12, 7, 0, 0, 0, zone)
	sunday := now.AddDate(0, 0, 1)
	want := []occupiedRow{
		{Name: "Training dinghy 001", Ranges: []string{"13:00–17:30"}},
		{Name: "Clubroom", Ranges: []string{"10:00–12:00", "18:00–19:00"}},
		{Name: "Training room", Ranges: []string{"13:00–14:00"}},
	}
	for _, hours := range []int{0, 3} {
		week := weekFor(sunday, now, hours)
		if week.DayHeading != "Sunday 13 December 2026" || !reflect.DeepEqual(week.Occupied, want) {
			t.Fatalf("week coverage at duration %d = %s, %+v, want Sunday and %+v", hours, week.DayHeading, week.Occupied, want)
		}
	}
}
