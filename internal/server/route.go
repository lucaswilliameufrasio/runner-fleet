package server

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"runnerfleet/internal/capacity"
	"runnerfleet/internal/discovery"
	"runnerfleet/internal/security"
)

type storedRoute struct {
	ID    string           `json:"id"`
	Name  string           `json:"name"`
	Token string           `json:"token"`
	Stops []discovery.Stop `json:"stops"`
}

type routeRequest struct {
	Name  string           `json:"name"`
	Stops []discovery.Stop `json:"stops"`
}

var routeTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func validRouteName(name string) bool {
	if len(name) < 1 || len(name) > 80 || strings.Contains(name, "${{") {
		return false
	}
	for _, r := range name {
		if r < 32 || r == 127 {
			return false
		}
	}
	return true
}

func (s *Server) routeCreate(w http.ResponseWriter, r *http.Request) {
	var body routeRequest
	if !decode(w, r, &body) {
		return
	}
	saved, ok := s.prepareRoute(w, "", body)
	if !ok {
		return
	}
	saved.ID = "route-" + security.Random(8)
	saved.Token = security.Random(32)
	if err := s.Store.Put("route", saved.ID, saved); err != nil {
		fail(w, 500, "route not saved")
		return
	}
	s.Store.Audit("admin", "route.save", saved.ID, "success")
	write(w, 201, saved)
}

func (s *Server) routeUpdate(w http.ResponseWriter, r *http.Request) {
	var existing storedRoute
	if s.Store.Read("route", r.PathValue("id"), &existing) != nil {
		fail(w, 404, "route not found")
		return
	}
	var body routeRequest
	if !decode(w, r, &body) {
		return
	}
	saved, ok := s.prepareRoute(w, existing.Token, body)
	if !ok {
		return
	}
	saved.ID = existing.ID
	if err := s.Store.Put("route", saved.ID, saved); err != nil {
		fail(w, 500, "route not saved")
		return
	}
	s.Store.Audit("admin", "route.save", saved.ID, "success")
	write(w, 200, saved)
}

func (s *Server) routeDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var existing storedRoute
	if s.Store.Read("route", id, &existing) != nil {
		fail(w, 404, "route not found")
		return
	}
	if err := s.Store.Delete("route", id); err != nil {
		fail(w, 500, "route not deleted")
		return
	}
	s.Store.Audit("admin", "route.delete", id, "success")
	write(w, 200, map[string]any{"ok": true})
}

func (s *Server) prepareRoute(w http.ResponseWriter, token string, body routeRequest) (storedRoute, bool) {
	if !validRouteName(body.Name) {
		fail(w, 400, "invalid route name")
		return storedRoute{}, false
	}
	if err := discovery.ValidateStops(body.Stops); err != nil {
		fail(w, 400, err.Error())
		return storedRoute{}, false
	}
	return storedRoute{Name: body.Name, Token: token, Stops: body.Stops}, true
}

func (s *Server) resolveRoute(w http.ResponseWriter, r *http.Request) {
	if !s.allowed("route:"+ip(r), 120) {
		fail(w, 429, "try later")
		return
	}
	token := r.PathValue("token")
	if !routeTokenPattern.MatchString(token) {
		fail(w, 404, "route not found")
		return
	}
	raw, err := s.Store.List("route")
	if err != nil {
		fail(w, 500, "route unavailable")
		return
	}
	var matched *storedRoute
	for _, item := range raw {
		var route storedRoute
		if json.Unmarshal(item, &route) != nil {
			continue
		}
		if security.Equal(route.Token, token) {
			copy := route
			matched = &copy
		}
	}
	if matched == nil {
		fail(w, 404, "route not found")
		return
	}
	if err = discovery.ValidateStops(matched.Stops); err != nil {
		fail(w, 503, "no destination available")
		return
	}
	chosen, err := discovery.Choose(matched.Stops, s.onlineMachines())
	if err != nil {
		fail(w, 503, "no destination available")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(chosen))
}

func (s *Server) onlineMachines() map[string]bool {
	now := time.Now().Unix()
	online := map[string]bool{}
	raw, err := s.Store.List("machine")
	if err != nil {
		return online
	}
	for _, item := range raw {
		var machine capacity.Machine
		if json.Unmarshal(item, &machine) != nil {
			continue
		}
		if machine.State == "online" && machine.InterruptingAt == 0 && now-machine.LastSeen <= 45 {
			online[machine.ID] = true
		}
	}
	return online
}

func (s *Server) routeURL(token string) string {
	return strings.TrimRight(s.Cfg.Origin, "/") + "/api/route/" + token
}

func (s *Server) workflowPreview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
		Job     string `json:"job"`
		Route   string `json:"route"`
	}
	if !decode(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Content) == "" {
		fail(w, 400, "workflow required")
		return
	}
	jobs, err := discovery.Analyze(body.Content)
	if err != nil {
		fail(w, 400, "invalid workflow")
		return
	}
	jobID := body.Job
	if jobID == "" {
		if len(jobs) != 1 {
			write(w, 200, map[string]any{"jobs": jobs})
			return
		}
		jobID = jobs[0].ID
	}
	if body.Route == "" {
		fail(w, 400, "route required")
		return
	}
	var route storedRoute
	if s.Store.Read("route", body.Route, &route) != nil {
		fail(w, 404, "route not found")
		return
	}
	if err = discovery.ValidateStops(route.Stops); err != nil {
		fail(w, 400, err.Error())
		return
	}
	patched, err := discovery.Attach(body.Content, jobID, s.routeURL(route.Token))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	write(w, 200, map[string]any{"jobs": jobs, "job": jobID, "after": patched})
}
