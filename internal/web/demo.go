package web

import "net/http"

// Wrap the write handler inside Circuit's origin and access checks.
func (s *Server) demoWrite(next http.HandlerFunc) http.HandlerFunc {
	if s.store.DemoGeneration() == "" {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if s.currentForm(w, r) {
			// Make the next mail read reflect this form submission immediately.
			defer s.clubInbox.clear()
			next(w, r)
		}
	}
}

func (s *Server) currentForm(w http.ResponseWriter, r *http.Request) bool {
	generation := s.store.DemoGeneration()
	if generation == "" {
		return true
	}
	if r.ParseForm() == nil {
		values := r.PostForm["demo_generation"]
		if len(values) == 1 && values[0] == generation {
			return true
		}
	}
	s.visitEnded(w, r, http.StatusConflict)
	return false
}

func (s *Server) visitEnded(w http.ResponseWriter, r *http.Request, status int) {
	if status == http.StatusConflict && r.Header.Get("HX-Request") == "true" {
		// A full navigation clears both the draft and the old history.
		w.Header().Set("HX-Redirect", "/bookings?visit=ended")
	}
	w.Header().Set("Cache-Control", "private, no-store")
	s.render(w, r, status, "visit-ended.html", "The club demo has restarted", nil)
}
