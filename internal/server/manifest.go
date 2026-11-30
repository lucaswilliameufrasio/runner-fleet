package server

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"runnerfleet/internal/github"
	"runnerfleet/internal/security"
)

var githubSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func (s *Server) manifestStart(w http.ResponseWriter, r *http.Request) {
	if !s.elevated(w, r) {
		return
	}
	cookie, err := r.Cookie("rf_session")
	if err != nil || cookie.Value == "" {
		fail(w, 401, "authentication required")
		return
	}
	origin := strings.TrimRight(s.Cfg.Origin, "/")
	if !strings.HasPrefix(origin, "https://") && !strings.HasPrefix(origin, "http://localhost") && !strings.HasPrefix(origin, "http://127.0.0.1") {
		fail(w, 400, "panel origin is not allowed")
		return
	}
	state := security.Random(32)
	expires := time.Now().Add(15 * time.Minute).Unix()
	if err = s.Store.Set("github_manifest:"+security.Hash(cookie.Value), state+" "+strconv.FormatInt(expires, 10)); err != nil {
		fail(w, 500, "save failed")
		return
	}
	manifest := map[string]any{
		"name":         "Runner Fleet",
		"url":          origin,
		"redirect_url": origin + "/api/github/manifest/complete",
		"public":       false,
		"hook_attributes": map[string]any{
			"url": origin + "/api/github/webhook",
		},
		"default_permissions": map[string]string{
			"metadata":                         "read",
			"contents":                         "read",
			"actions":                          "read",
			"administration":                   "write",
			"workflows":                        "write",
			"pull_requests":                    "write",
			"organization_self_hosted_runners": "write",
		},
		"default_events": []string{"workflow_job", "installation", "installation_repositories"},
	}
	s.Store.Audit("admin", "github.manifest.start", "app", "success")
	write(w, 200, map[string]any{"state": state, "manifest": manifest})
}

func (s *Server) manifestComplete(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("rf_session")
	if err != nil || cookie.Value == "" {
		fail(w, 401, "authentication required")
		return
	}
	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")
	key := "github_manifest:" + security.Hash(cookie.Value)
	stored := s.Store.Get(key)
	parts := strings.SplitN(stored, " ", 2)
	if len(parts) != 2 || !security.Equal(parts[0], state) {
		s.manifestRedirect(w, r, "error")
		return
	}
	expires, convErr := strconv.ParseInt(parts[1], 10, 64)
	if convErr != nil || expires < time.Now().Unix() {
		_ = s.Store.Set(key, "")
		s.manifestRedirect(w, r, "error")
		return
	}
	if err = s.Store.Set(key, ""); err != nil {
		s.manifestRedirect(w, r, "error")
		return
	}
	base := s.githubAPI
	app, err := github.ExchangeManifest(r.Context(), nil, base, code)
	if err != nil {
		s.Store.Audit("admin", "github.manifest", "app", "failed")
		s.manifestRedirect(w, r, "error")
		return
	}
	cfg := appConfig{AppID: strconv.FormatInt(app.ID, 10), PrivateKey: app.PEM, WebhookSecret: app.WebhookSecret, ClientSecret: app.ClientSecret}
	if _, err = github.New(cfg.AppID, cfg.PrivateKey).JWT(); err != nil {
		s.Store.Audit("admin", "github.manifest", "app", "failed")
		s.manifestRedirect(w, r, "error")
		return
	}
	if err = s.secretPut("github_app", cfg); err != nil {
		s.Store.Audit("admin", "github.manifest", "app", "failed")
		s.manifestRedirect(w, r, "error")
		return
	}
	s.mu.Lock()
	s.ghClient = nil
	s.mu.Unlock()
	if githubSlugPattern.MatchString(app.Slug) && len(app.Slug) <= 100 {
		_ = s.Store.Set("github_slug", app.Slug)
	}
	if refreshErr := s.refreshInstallations(r.Context()); refreshErr != nil {
		s.Store.Audit("admin", "github.manifest", "app", "saved; installations pending")
	} else {
		s.Store.Audit("admin", "github.manifest", "app", "success")
	}
	s.manifestRedirect(w, r, "connected")
}

func (s *Server) manifestRedirect(w http.ResponseWriter, r *http.Request, result string) {
	if result != "connected" {
		result = "error"
	}
	http.Redirect(w, r, "/?github="+result, http.StatusSeeOther)
}
