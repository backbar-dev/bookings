package web

import (
	"reflect"
	"testing"
	"time"
)

func TestRoomTimes(t *testing.T) {
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	for _, date := range []string{"2027-04-04", "2027-10-03"} {
		day, err := time.ParseInLocation(time.DateOnly, date, zone)
		if err != nil {
			t.Fatal(err)
		}
		now := day.AddDate(0, 0, -1)
		rows := availability(day, now)
		want := []string{"12:00–16:00", "13:00–17:00", "14:00–18:00"}
		if got := roomTimes(rows[2].Slots, 4); !reflect.DeepEqual(got, want) {
			t.Errorf("%s got %v", date, got)
		}
		for hours, count := range []int{11, 8, 5, 3} {
			if got := roomTimes(rows[2].Slots, hours+1); len(got) != count {
				t.Errorf("%dh got %v", hours+1, got)
			}
		}
		noon := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, zone)
		for i, clock := range []time.Time{noon, noon.Add(time.Second)} {
			if got := roomTimes(availability(day, clock)[2].Slots, 4); !reflect.DeepEqual(got, want[i:]) {
				t.Errorf("%v got %v", clock, got)
			}
		}
		if got := roomTimes(availability(day, day.AddDate(0, 0, 1))[2].Slots, 1); len(got) != 0 {
			t.Error(got)
		}
	}
}
