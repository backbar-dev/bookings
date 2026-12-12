package web

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestCompanionFixture(t *testing.T) {
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.December, 12, 7, 0, 0, 0, zone)
	day := time.Date(2026, time.December, 12, 0, 0, 0, 0, zone)
	monday := day.AddDate(0, 0, -5)
	type dayFixture struct {
		Date string     `json:"date"`
		Rows []dailyRow `json:"rows"`
	}
	fixture := struct {
		Days []dayFixture `json:"days"`
		Week weekPage     `json:"week"`
	}{
		Week: weekFor(day, now, 0),
	}
	for i := 0; i < 7; i++ {
		date := monday.AddDate(0, 0, i)
		fixture.Days = append(fixture.Days, dayFixture{
			Date: date.Format(time.DateOnly),
			Rows: availability(date, now),
		})
	}
	body, err := json.MarshalIndent(fixture, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	script := "window.plannerFixture = " + string(body) + ";\n"
	got, err := os.ReadFile("../../docs/examples/companion/fixture.js")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, []byte(script)) {
		t.Fatal("The companion example no longer matches the planner for 7–13 December 2026. Check the daily slots, week summaries and booking message before updating the fixture.")
	}
}
