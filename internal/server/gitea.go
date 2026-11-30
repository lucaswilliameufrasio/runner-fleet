package server

import (
	"net/http"
	"strings"

	"runnerfleet/internal/capacity"
	"runnerfleet/internal/gitea"
	"runnerfleet/internal/security"
	"runnerfleet/internal/store"
)

type giteaRunner struct {
	ID       string   `json:"id"`
	Machine  string   `json:"machine"`
	Instance string   `json:"instance"`
	Name     string   `json:"name"`
	Labels   []string `json:"labels"`
	Version  string   `json:"version"`
	State    string   `json:"state"`
}

func (s *Server) giteaPut(w http.ResponseWriter, r *http.Request) {
	if !s.elevated(w, r) {
		return
	}
	var body struct {
		Instance string `json:"instance"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.Instance = strings.TrimRight(body.Instance, "/")
	if err := gitea.InstanceURL(body.Instance); err != nil {
		fail(w, 400, "gitea instance must be https")
		return
	}
	if err := s.Store.Set("gitea_instance", body.Instance); err != nil {
		fail(w, 500, "save failed")
		return
	}
	s.Store.Audit("admin", "gitea.configure", "gitea", "success")
	write(w, 200, map[string]any{"instance": body.Instance})
}

func (s *Server) giteaRegister(w http.ResponseWriter, r *http.Request) {
	if !s.elevated(w, r) {
		return
	}
	var body struct {
		Machine     string   `json:"machine"`
		Name        string   `json:"name"`
		Labels      []string `json:"labels"`
		Version     string   `json:"version"`
		SHA256AMD64 string   `json:"sha256_amd64"`
		SHA256ARM64 string   `json:"sha256_arm64"`
		Token       string   `json:"token"`
	}
	if !decode(w, r, &body) {
		return
	}
	var machine capacity.Machine
	if s.Store.Read("machine", body.Machine, &machine) != nil || machine.State == "revoked" || machine.State == "removing" {
		fail(w, 400, "unknown machine")
		return
	}
	instance := strings.TrimRight(s.Store.Get("gitea_instance"), "/")
	reg := gitea.Registration{
		ID:          security.Random(12),
		Instance:    instance,
		Token:       body.Token,
		Name:        body.Name,
		Labels:      body.Labels,
		Version:     body.Version,
		SHA256AMD64: body.SHA256AMD64,
		SHA256ARM64: body.SHA256ARM64,
	}
	if _, err := gitea.Request(reg, machineArch(machine.Arch)); err != nil {
		fail(w, 400, err.Error())
		return
	}
	sealed, err := security.Seal(s.Key, []byte(store.JSON(reg)))
	if err != nil {
		fail(w, 500, "save failed")
		return
	}
	record := giteaRunner{ID: reg.ID, Machine: machine.ID, Instance: instance, Name: reg.Name, Labels: reg.Labels, Version: reg.Version, State: "pending"}
	if err = s.Store.Put("gitea_runner", reg.ID, record); err != nil {
		fail(w, 500, "save failed")
		return
	}
	if _, err = capacity.Command(s.Store, machine.ID, "gitea-register", map[string]any{"encrypted": sealed}); err != nil {
		fail(w, 500, "command failed")
		return
	}
	s.Store.Audit("admin", "gitea.register", reg.ID, "success")
	write(w, 202, record)
}

func (s *Server) giteaRemove(w http.ResponseWriter, r *http.Request) {
	if !s.elevated(w, r) {
		return
	}
	var record giteaRunner
	if s.Store.Read("gitea_runner", r.PathValue("id"), &record) != nil {
		fail(w, 404, "not found")
		return
	}
	if _, err := capacity.Command(s.Store, record.Machine, "gitea-remove", map[string]any{"id": record.ID}); err != nil {
		fail(w, 500, "command failed")
		return
	}
	record.State = "removing"
	if err := s.Store.Put("gitea_runner", record.ID, record); err != nil {
		fail(w, 500, "save failed")
		return
	}
	s.Store.Audit("admin", "gitea.remove", record.ID, "success")
	write(w, 202, record)
}

func machineArch(arch string) string {
	if arch == "arm64" {
		return "arm64"
	}
	return "amd64"
}
