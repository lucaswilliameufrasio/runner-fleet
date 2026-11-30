package server

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"runnerfleet/internal/capacity"
	"runnerfleet/internal/security"
	"runnerfleet/internal/store"
)

func TestPauseAndDrainDoNotUnregister(t *testing.T) {
	s := testServer(t)
	cookie, csrf := adminSession(t, s)
	machine := capacity.Machine{ID: "host-1", Name: "host-1", Arch: "amd64", State: "online", LastSeen: time.Now().Unix()}
	if err := s.Store.Put("machine", machine.ID, machine); err != nil {
		t.Fatal(err)
	}
	putInstance(t, s, "run-1", machine.ID, "idle")
	status, body, _ := request(t, s, "POST", "/api/machines/host-1/pause", map[string]any{}, cookie, csrf)
	if status != 200 || text(body["state"]) != "paused" {
		t.Fatalf("pause: %d %v", status, body)
	}
	if n := pendingDrains(t, s); n != 0 {
		t.Fatalf("pause created %d drain commands", n)
	}
	status, body, _ = request(t, s, "POST", "/api/machines/host-1/drain", map[string]any{}, cookie, csrf)
	if status != 200 || text(body["state"]) != "draining" {
		t.Fatalf("drain: %d %v", status, body)
	}
	if n := pendingDrains(t, s); n != 0 {
		t.Fatalf("drain created %d drain commands", n)
	}
	status, body, _ = request(t, s, "POST", "/api/machines/host-1/resume", map[string]any{}, cookie, csrf)
	if status != 200 || text(body["state"]) != "online" {
		t.Fatalf("resume: %d %v", status, body)
	}
	for _, state := range []string{"paused", "removing", "draining", "revoked"} {
		if !preserveMachineState(state) {
			t.Fatalf("heartbeat would clear %s", state)
		}
	}
	if preserveMachineState("online") || preserveMachineState("offline") {
		t.Fatal("heartbeat should refresh an active machine")
	}
}

func TestRemoveWaitsForTheJobThenUninstallIsSeparate(t *testing.T) {
	s := testServer(t)
	cookie, csrf := adminSession(t, s)
	elevate(t, s, cookie)
	machine := capacity.Machine{ID: "host-1", Name: "host-1", Arch: "amd64", State: "online", LastSeen: time.Now().Unix()}
	if err := s.Store.Put("machine", machine.ID, machine); err != nil {
		t.Fatal(err)
	}
	putInstance(t, s, "run-1", machine.ID, "busy")
	status, _, _ := request(t, s, "POST", "/api/machines/host-1/remove", map[string]any{}, cookie, csrf)
	if status != 409 {
		t.Fatalf("busy remove: %d", status)
	}
	if n := pendingDrains(t, s); n != 0 {
		t.Fatalf("rejected remove created %d drains", n)
	}
	putInstance(t, s, "run-1", machine.ID, "idle")
	status, body, _ := request(t, s, "POST", "/api/machines/host-1/remove", map[string]any{}, cookie, csrf)
	if status != 200 || text(body["state"]) != "removing" {
		t.Fatalf("remove: %d %v", status, body)
	}
	if n := pendingDrains(t, s); n != 1 {
		t.Fatalf("idle remove drains: %d", n)
	}
	status, _, _ = request(t, s, "POST", "/api/machines/host-1/resume", map[string]any{}, cookie, csrf)
	if status != 409 {
		t.Fatalf("resume during removal: %d", status)
	}
	status, _, _ = request(t, s, "POST", "/api/machines/host-1/uninstall-agent", map[string]any{}, cookie, csrf)
	if status != 409 {
		t.Fatalf("uninstall while the runner remains: %d", status)
	}
	putInstance(t, s, "run-1", machine.ID, "removed")
	status, body, _ = request(t, s, "POST", "/api/machines/host-1/uninstall-agent", map[string]any{}, cookie, csrf)
	if status != 200 {
		t.Fatalf("uninstall: %d %v", status, body)
	}
	command := text(body["command"])
	if !strings.Contains(command, "/downloads/uninstall.sh") || !strings.Contains(command, "RF_DRAIN_CONFIRMED=yes") || strings.Contains(command, "RF_CODE") {
		t.Fatalf("uninstall command: %s", command)
	}
	audit, err := s.Store.AuditList()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, entry := range audit {
		seen[text(entry["action"])] = true
		if strings.Contains(fmt.Sprint(entry), "RF_CODE") {
			t.Fatal("audit stored an enrollment code")
		}
	}
	if !seen["machine.remove"] || !seen["machine.agent.remove"] {
		t.Fatalf("audit actions: %v", seen)
	}
}

func TestDisablingPoolDoesNotDrainRunners(t *testing.T) {
	s := testServer(t)
	cookie, csrf := adminSession(t, s)
	machine := capacity.Machine{ID: "host-1", Name: "host-1", Arch: "amd64", State: "online", LastSeen: time.Now().Unix()}
	if err := s.Store.Put("machine", machine.ID, machine); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("ab", 32)
	pool := map[string]any{
		"name": "Builds", "installation": 1, "scope": "org", "target": "acme", "group": "fleet",
		"labels": []string{"self-hosted", "linux"}, "arch": "amd64", "execution": "service",
		"runner_version": "2.321.0", "runner_sha256_amd64": sha, "runner_sha256_arm64": strings.Repeat("cd", 32),
		"machines": []string{machine.ID}, "min": 0, "max": 2, "weight": 1, "cpu": 1,
		"memory_mb": 2048, "disk_mb": 4096, "enabled": true, "trusted": true,
	}
	status, created, _ := request(t, s, "POST", "/api/pools", pool, cookie, csrf)
	if status != 200 {
		t.Fatal(status, created)
	}
	putInstance(t, s, "run-1", machine.ID, "idle")
	pool["enabled"] = false
	pool["id"] = created["id"]
	status, _, _ = request(t, s, "PUT", "/api/pools/"+text(created["id"]), pool, cookie, csrf)
	if status != 200 {
		t.Fatalf("disable pool: %d", status)
	}
	if n := pendingDrains(t, s); n != 0 {
		t.Fatalf("paused pool created %d drain commands", n)
	}
}

func TestManifestStoresTheAppWithoutShowingTheKey(t *testing.T) {
	s := testServer(t)
	cookie, csrf := adminSession(t, s)
	elevate(t, s, cookie)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pemText := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw}))
	const (
		code          = "0123456789abcdef01234567"
		webhookSecret = "manifest-webhook-secret-value-0123456789"
		clientSecret  = "manifest-client-secret-value-0123456789"
	)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/app-manifests/"+code+"/conversions":
			if r.Header.Get("Authorization") != "" {
				t.Error("manifest exchange sent a bearer token")
			}
			fmt.Fprintf(w, `{"id":77,"slug":"runner-fleet","pem":%q,"webhook_secret":%q,"client_id":"client","client_secret":%q}`, pemText, webhookSecret, clientSecret)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/app/installations"):
			fmt.Fprint(w, `[{"id":42,"account":{"login":"acme","type":"Organization"}}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()
	s.githubAPI = fake.URL
	status, started, _ := request(t, s, "POST", "/api/github/manifest/start", map[string]any{}, cookie, csrf)
	if status != 200 {
		t.Fatal(status, started)
	}
	state := text(started["state"])
	encoded, _ := json.Marshal(started)
	if strings.Contains(string(encoded), "PRIVATE KEY") || strings.Contains(string(encoded), webhookSecret) {
		t.Fatal("manifest start returned a secret")
	}
	manifest, _ := started["manifest"].(map[string]any)
	if text(manifest["redirect_url"]) != "http://localhost:8080/api/github/manifest/complete" {
		t.Fatalf("redirect: %v", manifest["redirect_url"])
	}
	rec := completeManifest(t, s, cookie, "wrong-state-value", code)
	if rec.Code != 303 || rec.Header().Get("Location") != "/?github=error" {
		t.Fatalf("wrong state: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	rec = completeManifest(t, s, cookie, state, code)
	if rec.Code != 303 || rec.Header().Get("Location") != "/?github=connected" {
		t.Fatalf("complete: %d %s %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if strings.Contains(rec.Header().Get("Location"), code) || strings.Contains(rec.Body.String(), "PRIVATE KEY") {
		t.Fatal("callback exposed the code or the key")
	}
	rec = completeManifest(t, s, cookie, state, code)
	if rec.Code != 303 || rec.Header().Get("Location") != "/?github=error" {
		t.Fatalf("replay: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	status, settings, _ := request(t, s, "GET", "/api/settings", nil, cookie, "")
	if status != 200 || settings["github_configured"] != true || text(settings["github_slug"]) != "runner-fleet" || text(settings["github_app_id"]) != "77" {
		t.Fatalf("settings: %d %v", status, settings)
	}
	settingsRaw, _ := json.Marshal(settings)
	if strings.Contains(string(settingsRaw), "PRIVATE KEY") || strings.Contains(string(settingsRaw), webhookSecret) || strings.Contains(string(settingsRaw), clientSecret) || strings.Contains(string(settingsRaw), pemText) {
		t.Fatal("settings returned the GitHub App secret")
	}
	if !strings.Contains(text(settings["github_install_url"]), "https://github.com/apps/runner-fleet/installations/new") {
		t.Fatalf("install url: %v", settings["github_install_url"])
	}
	status, snapshot, _ := request(t, s, "GET", "/api/state", nil, cookie, "")
	if status != 200 || !strings.Contains(fmt.Sprint(snapshot["installation"]), "acme") {
		t.Fatalf("installations: %d", status)
	}
	audit, err := s.Store.AuditList()
	if err != nil {
		t.Fatal(err)
	}
	blob := fmt.Sprint(audit)
	if strings.Contains(blob, "PRIVATE KEY") || strings.Contains(blob, webhookSecret) || strings.Contains(blob, clientSecret) || strings.Contains(blob, code) {
		t.Fatal("audit stored the manifest secret or code")
	}
}

func TestGiteaRegistrationDoesNotEchoTheToken(t *testing.T) {
	s := testServer(t)
	cookie, csrf := adminSession(t, s)
	elevate(t, s, cookie)
	machine := capacity.Machine{ID: "host-1", Name: "host-1", Arch: "amd64", State: "online"}
	if err := s.Store.Put("machine", machine.ID, machine); err != nil {
		t.Fatal(err)
	}
	status, _, _ := request(t, s, "PUT", "/api/gitea", map[string]any{"instance": "http://git.example.test"}, cookie, csrf)
	if status != 400 {
		t.Fatalf("http instance: %d", status)
	}
	status, saved, _ := request(t, s, "PUT", "/api/gitea", map[string]any{"instance": "https://user:secret@git.example.test"}, cookie, csrf)
	if status != 400 || strings.Contains(fmt.Sprint(saved), "secret") {
		t.Fatalf("userinfo: %d %v", status, saved)
	}
	status, _, _ = request(t, s, "PUT", "/api/gitea", map[string]any{"instance": "https://git.example.test"}, cookie, csrf)
	if status != 200 {
		t.Fatalf("save instance: %d", status)
	}
	token := "gitea-registration-token-not-for-logs"
	status, created, _ := request(t, s, "POST", "/api/gitea/runners", map[string]any{
		"machine": machine.ID, "name": "fleet-1", "labels": []string{"ubuntu-latest", "linux"},
		"version": "6.0.1", "sha256_amd64": strings.Repeat("ab", 32), "sha256_arm64": strings.Repeat("cd", 32),
		"token": token,
	}, cookie, csrf)
	if status != 202 {
		t.Fatalf("register: %d %v", status, created)
	}
	if strings.Contains(fmt.Sprint(created), token) || text(created["state"]) != "pending" {
		t.Fatalf("response echoed the token: %v", created)
	}
	var commandData string
	if err := s.Store.DB.QueryRow(`SELECT data FROM commands WHERE kind='gitea-register'`).Scan(&commandData); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(commandData, token) {
		t.Fatal("command row stored the registration token in clear text")
	}
	status, snapshot, _ := request(t, s, "GET", "/api/state", nil, cookie, "")
	if status != 200 || strings.Contains(fmt.Sprint(snapshot), token) {
		t.Fatal("state echoed the registration token")
	}
	status, _, _ = request(t, s, "POST", "/api/gitea/runners/"+text(created["id"])+"/remove", map[string]any{}, cookie, csrf)
	if status != 202 {
		t.Fatalf("remove: %d", status)
	}
	audit, err := s.Store.AuditList()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fmt.Sprint(audit), token) {
		t.Fatal("audit stored the registration token")
	}
}

func elevate(t *testing.T, s *Server, cookie *http.Cookie) {
	t.Helper()
	if err := s.Store.Set("elevated:"+security.Hash(cookie.Value), fmt.Sprint(time.Now().Add(5*time.Minute).Unix())); err != nil {
		t.Fatal(err)
	}
}

func putInstance(t *testing.T, s *Server, id, machine, state string) {
	t.Helper()
	instance := capacity.Instance{ID: id, Name: "rf-" + id, Pool: "pool-1", Machine: machine, State: state}
	_, err := s.Store.DB.Exec(`INSERT INTO instances(id,pool,machine,state,data,updated) VALUES(?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET state=excluded.state,data=excluded.data,updated=excluded.updated`,
		id, instance.Pool, machine, state, store.JSON(instance), time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
}

func pendingDrains(t *testing.T, s *Server) int {
	t.Helper()
	var n int
	if err := s.Store.DB.QueryRow(`SELECT COUNT(*) FROM commands WHERE kind='drain' AND state='pending'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func completeManifest(t *testing.T, s *Server, cookie *http.Cookie, state, code string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/github/manifest/complete?code="+code+"&state="+state, nil)
	req.RemoteAddr = "127.0.0.1:1000"
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	io.Copy(io.Discard, rec.Result().Body)
	return rec
}
