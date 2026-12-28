package web

import (
	"context"
	"strconv"
	"strings"

	"github.com/backbar-dev/circuit/ownership"

	"github.com/backbar-dev/bookings/internal/config"
)

var clubMailScope = ownership.Unrestricted("bookings", "South Bay demo mail lists saved and cancelled plans for its two fictional accounts, without addresses or entered text")

func (s *Server) clubLetters(ctx context.Context) ([]clubLetter, error) {
	if s.cfg.PublicURL != config.DemoURL || s.store.DemoGeneration() == "" {
		return nil, nil
	}
	events, err := s.store.ClubLetterEvents(ctx, clubMailScope.Scope())
	if err != nil {
		return nil, err
	}

	letters := make([]clubLetter, 0, len(events))
	for _, event := range events {
		day := sailingDayLabel(event.Day)
		subject := event.Session + ", " + day + " — plan " + event.Kind
		detail := "the " + strings.ToLower(event.Session) + " of " + day
		body := "You saved a sailing plan for " + detail + ". Saving a plan does not reserve a boat."
		if event.Kind == "cancelled" {
			body = "You cancelled your sailing plan for " + detail + ". You can save a new plan for another session."
		}
		letters = append(letters, clubLetter{
			Account: event.Account, Kind: event.Kind, Record: strconv.FormatInt(event.PlanID, 10),
			At: event.At.UnixMilli(), Subject: subject, Body: body,
		})
	}
	return letters, nil
}
