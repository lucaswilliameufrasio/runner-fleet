package server

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runnerfleet/internal/capacity"
	"runnerfleet/internal/security"
	"strings"
	"testing"
	"time"
)

func TestRouteChoosesMachineThenHostedLabel(t *testing.T) {
	s := testServer(t)
	cookie, csrf := adminSession(t, s)
	now := time.Now().Unix()
	machine := capacity.Machine{ID: "build-host", Name: "build-host", Arch: "amd64", State: "online", LastSeen: now}
	if err := s.Store.Put("machine", machine.ID, machine); err != nil {
		t.Fatal(err)
	}
	status, body, _ := request(t, s, "POST", "/api/routes", map[string]any{
		"name": "Ordem principal",
		"stops": []map[string]any{
			{"kind": "machine", "machine": "build-host", "labels": []string{"self-hosted", "linux"}},
			{"kind": "hosted", "run": "ubuntu-latest"},
		},
	}, cookie, csrf)
	if status != 201 {
		t.Fatal(status, body)
	}
	token := text(body["token"])
	routeID := text(body["id"])
	if token == "" || routeID == "" {
		t.Fatal("route was saved without an id")
	}
	code, raw := publicRoute(t, s, token)
	if code != 200 || raw != `["self-hosted","linux"]` {
		t.Fatalf("online: %d %s", code, raw)
	}
	machine.State = "draining"
	if err := s.Store.Put("machine", machine.ID, machine); err != nil {
		t.Fatal(err)
	}
	code, raw = publicRoute(t, s, token)
	if code != 200 || raw != `["ubuntu-latest"]` {
		t.Fatalf("draining: %d %s", code, raw)
	}
	machine.State = "online"
	machine.LastSeen = now
	machine.InterruptingAt = now
	if err := s.Store.Put("machine", machine.ID, machine); err != nil {
		t.Fatal(err)
	}
	code, raw = publicRoute(t, s, token)
	if code != 200 || raw != `["ubuntu-latest"]` {
		t.Fatalf("interrupting: %d %s", code, raw)
	}
	machine.InterruptingAt = 0
	machine.LastSeen = now - 120
	if err := s.Store.Put("machine", machine.ID, machine); err != nil {
		t.Fatal(err)
	}
	code, raw = publicRoute(t, s, token)
	if code != 200 || raw != `["ubuntu-latest"]` {
		t.Fatalf("stale: %d %s", code, raw)
	}
	status, updated, _ := request(t, s, "PUT", "/api/routes/"+routeID, map[string]any{
		"name": "Ordem revista",
		"stops": []map[string]any{
			{"kind": "machine", "machine": "build-host", "labels": []string{"self-hosted", "linux"}},
			{"kind": "hosted", "run": "ubuntu-24.04"},
		},
	}, cookie, csrf)
	if status != 200 || text(updated["token"]) != token {
		t.Fatalf("update changed the route token: %d", status)
	}
	code, raw = publicRoute(t, s, token)
	if code != 200 || raw != `["ubuntu-24.04"]` {
		t.Fatalf("updated order: %d %s", code, raw)
	}
	closedToken := "closed-route-token-0001"
	if err := s.Store.Put("route", "route-closed", map[string]any{
		"id": "route-closed", "name": "Sem plano", "token": closedToken,
		"stops": []map[string]any{{"kind": "machine", "machine": "build-host", "labels": []string{"self-hosted", "linux"}}},
	}); err != nil {
		t.Fatal(err)
	}
	code, _ = publicRoute(t, s, closedToken)
	if code != 503 {
		t.Fatalf("closed route: %d", code)
	}
	code, _ = publicRoute(t, s, "not-a-real-route-token")
	if code != 404 {
		t.Fatalf("unknown token: %d", code)
	}
	audit, err := s.Store.AuditList()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range audit {
		if strings.Contains(fmt.Sprint(entry["target"]), token) || strings.Contains(fmt.Sprint(entry["result"]), token) {
			t.Fatal("audit stored the route token")
		}
	}
	status, _, _ = request(t, s, "POST", "/api/routes", map[string]any{
		"name": "Quebrada",
		"stops": []map[string]any{
			{"kind": "hosted", "run": "ubuntu-latest"},
			{"kind": "machine", "machine": "build-host", "labels": []string{"self-hosted"}},
		},
	}, cookie, csrf)
	if status != 400 {
		t.Fatalf("hosted stop in the middle: %d", status)
	}

	content := "# keep\non: push\njobs:\n  build:\n    runs-on: ubuntu-latest # note\n    steps:\n      - run: echo ok\n"
	workflowID := "acme/build/.github/workflows/ci.yml@main"
	if err = s.Store.Put("workflow", workflowID, map[string]any{
		"id": workflowID, "repository": "acme/build", "path": ".github/workflows/ci.yml",
		"ref": "main", "sha": "abc", "content": content, "installation": int64(1),
	}); err != nil {
		t.Fatal(err)
	}
	if err = s.Store.Set("elevated:"+security.Hash(cookie.Value), fmt.Sprint(time.Now().Add(5*time.Minute).Unix())); err != nil {
		t.Fatal(err)
	}
	status, preview, _ := request(t, s, "POST", "/api/github/migration", map[string]any{
		"workflow": workflowID, "job": "build", "sha": "abc", "create_pr": false, "route": routeID,
	}, cookie, csrf)
	if status != 200 {
		t.Fatal(status, preview)
	}
	after := text(preview["after"])
	if !strings.Contains(after, "fleet:") || !strings.Contains(after, "fromJSON(needs.fleet.outputs.runner)") || !strings.Contains(after, "# keep") {
		t.Fatalf("preview missed the selector: %s", after)
	}
	if strings.Contains(after, token) && strings.Contains(text(preview["before"]), token) {
		t.Fatal("token was already in the original workflow")
	}
	status, pasted, _ := request(t, s, "POST", "/api/workflows/preview", map[string]any{
		"content": content, "route": routeID,
	}, cookie, csrf)
	if status != 200 || !strings.Contains(text(pasted["after"]), "fleet:") || text(pasted["job"]) != "build" {
		t.Fatalf("pasted workflow: %d", status)
	}
	many := "jobs:\n  lint:\n    runs-on: ubuntu-latest\n  build:\n    runs-on: ubuntu-latest\n"
	status, listed, _ := request(t, s, "POST", "/api/workflows/preview", map[string]any{
		"content": many, "route": routeID,
	}, cookie, csrf)
	if status != 200 || text(listed["after"]) != "" {
		t.Fatalf("multiple jobs were rewritten before a choice: %d", status)
	}
	status, _, _ = request(t, s, "POST", "/api/workflows/preview", map[string]any{
		"content": "jobs:\n  build:\n    runs-on: ${{ matrix.os }}\n", "job": "build", "route": routeID,
	}, cookie, csrf)
	if status != 400 {
		t.Fatalf("matrix paste accepted: %d", status)
	}
	status, _, _ = request(t, s, "POST", "/api/workflows/preview", map[string]any{"content": content, "route": routeID}, nil, "")
	if status != 401 {
		t.Fatalf("anonymous paste accepted: %d", status)
	}
}

func TestRouteSkipsPausedMachineAndDisabledHostedLabels(t *testing.T) {
	s := testServer(t)
	cookie, csrf := adminSession(t, s)
	now := time.Now().Unix()
	machine := capacity.Machine{ID: "build-host", Name: "build-host", Arch: "amd64", State: "online", LastSeen: now}
	if err := s.Store.Put("machine", machine.ID, machine); err != nil {
		t.Fatal(err)
	}
	status, body, _ := request(t, s, "POST", "/api/routes", map[string]any{
		"name": "Planos",
		"stops": []map[string]any{
			{"kind": "machine", "machine": "build-host", "labels": []string{"self-hosted", "linux"}},
			{"kind": "hosted", "run": "boat"},
			{"kind": "hosted", "run": "instabox-medium"},
			{"kind": "hosted", "run": "ubuntu-latest"},
		},
	}, cookie, csrf)
	if status != 201 {
		t.Fatal(status, body)
	}
	token := text(body["token"])
	routeID := text(body["id"])
	code, raw := publicRoute(t, s, token)
	if code != 200 || raw != `["self-hosted","linux"]` {
		t.Fatalf("online: %d %s", code, raw)
	}
	machine.State = "paused"
	if err := s.Store.Put("machine", machine.ID, machine); err != nil {
		t.Fatal(err)
	}
	code, raw = publicRoute(t, s, token)
	if code != 200 || raw != `["boat"]` {
		t.Fatalf("paused machine: %d %s", code, raw)
	}
	status, updated, _ := request(t, s, "PUT", "/api/routes/"+routeID, map[string]any{
		"name": "Planos",
		"stops": []map[string]any{
			{"kind": "machine", "machine": "build-host", "labels": []string{"self-hosted", "linux"}},
			{"kind": "hosted", "run": "boat", "enabled": false},
			{"kind": "hosted", "run": "instabox-medium"},
			{"kind": "hosted", "run": "ubuntu-latest"},
		},
	}, cookie, csrf)
	if status != 200 || text(updated["token"]) != token {
		t.Fatalf("disabling a label changed the route: %d", status)
	}
	code, raw = publicRoute(t, s, token)
	if code != 200 || raw != `["instabox-medium"]` {
		t.Fatalf("disabled boat: %d %s", code, raw)
	}
	status, _, _ = request(t, s, "POST", "/api/routes", map[string]any{
		"name": "Repetida",
		"stops": []map[string]any{
			{"kind": "hosted", "run": "boat"},
			{"kind": "hosted", "run": "boat"},
		},
	}, cookie, csrf)
	if status != 400 {
		t.Fatalf("duplicate hosted label: %d", status)
	}
}

func adminSession(t *testing.T, s *Server) (*http.Cookie, string) {
	t.Helper()
	code, err := s.SetupCode()
	if err != nil {
		t.Fatal(err)
	}
	status, _, _ := request(t, s, "POST", "/api/auth/setup", map[string]any{"code": code, "email": "route@example.com", "password": "a secure password"}, nil, "")
	if status != 201 {
		t.Fatal(status)
	}
	status, body, cookie := request(t, s, "POST", "/api/auth/login", map[string]any{"email": "route@example.com", "password": "a secure password"}, nil, "")
	if status != 200 || cookie == nil {
		t.Fatal(status, body)
	}
	return cookie, text(body["csrf"])
}

func publicRoute(t *testing.T, s *Server, token string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/route/"+token, nil)
	req.RemoteAddr = "192.0.2.10:1000"
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	body, err := io.ReadAll(rec.Result().Body)
	if err != nil {
		t.Fatal(err)
	}
	return rec.Code, string(body)
}
