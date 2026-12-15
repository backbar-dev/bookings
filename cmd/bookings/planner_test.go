package main

import (
	"testing"

	"github.com/uppertoe/vps-app-template/internal/config"
	"github.com/uppertoe/vps-app-template/internal/web"
)

// The imported package excludes its own test fixtures, even with kittest.
func TestNoPlannerWithoutProvider(t *testing.T) {
	s, err := web.New(web.Deps{Config: config.Config{PublicURL: "https://bookings.example.invalid"}, Site: web.Site{Name: "bookings", Planner: true}})
	if err == nil || err.Error() != "bookings is unavailable without an availability provider" || s != nil {
		t.Fatalf("expected missing provider refusal, got server present=%t, error=%v", s != nil, err)
	}
}
