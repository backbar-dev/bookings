package web

import (
	"errors"
	"net/http"

	"github.com/backbar-dev/circuit/ownership"
)

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	// The layout already names the app. Keep the original title for v1 pages.
	title := s.site.Title
	if s.site.Native {
		title = ""
	}
	s.render(w, r, http.StatusOK, "home.html", title, nil)
}

func (s *Server) privacy(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "privacy.html", "Privacy", nil)
}

type adminView struct {
	Role string
}

func (s *Server) admin(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "admin.html", "Administration", adminView{Role: "Administrator"})
}

// refuse answers an error from the ownership checks. A record that does not
// exist and one the person may not reach both answer the same 404 page, so
// the answer never says which it was.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ownership.ErrNotFound) {
		s.notFound(w, r)
		return
	}
	s.fail(w, r, err)
}
