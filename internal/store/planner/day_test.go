package planner

import (
	"testing"
	"time"
)

func TestSessions(t *testing.T) {
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	for date, want := range map[string]string{"2026-04-05": "2026-04-04T22:00:00Z", "2026-10-04": "2026-10-03T21:00:00Z"} {
		day, err := time.ParseInLocation(time.DateOnly, date, zone)
		if err != nil {
			t.Fatal(err)
		}
		boat := Resources[0]
		room := Resources[2]
		slots := boat.Slots(day)
		if slots[0].Start.Format(time.RFC3339) != want || slots[0].End.Sub(slots[0].Start) != 270*time.Minute || slots[1].Start.Sub(slots[0].End) != 30*time.Minute || slots[1].End.In(zone).Format("15:04") != "17:30" {
			t.Fatal(slots)
		}
		for _, c := range []struct {
			r    Resource
			a, b string
			ok   bool
		}{
			{boat, "08:00", "12:31", false}, {boat, "12:30", "17:30", false}, {boat, "08:00", "17:30", false}, {boat, "13:00", "17:30", true},
			{room, "07:00", "09:00", false}, {room, "21:00", "22:00", true}, {room, "18:00", "22:00", true}, {room, "17:00", "22:00", false}, {room, "21:00", "23:00", false}, {room, "10:30", "11:30", false}, {room, "12:00", "12:00", false},
		} {
			if _, ok := c.r.Session(day, c.a, c.b); ok != c.ok {
				t.Errorf("session %+v", c)
			}
		}
		roomSlots := room.Slots(day)
		occupied := Window{roomSlots[2].Start, roomSlots[3].End}
		for i, s := range room.Slots(day) {
			if s.Overlaps(occupied) != (i == 2 || i == 3) {
				t.Fatal(s)
			}
		}
	}
}
