package server

import (
	"net/http"
	"strconv"
	"strings"

	"runnerfleet/internal/capacity"
)

func preserveMachineState(state string) bool {
	switch state {
	case "draining", "paused", "removing", "revoked", "terminated", "terminating":
		return true
	default:
		return false
	}
}

func jobInProgress(state string) bool {
	switch state {
	case "busy", "provisioning", "reserved", "cleaning", "running":
		return true
	default:
		return false
	}
}

func (s *Server) machineRemove(w http.ResponseWriter, r *http.Request) {
	if !s.elevated(w, r) {
		return
	}
	var m capacity.Machine
	if s.Store.Read("machine", r.PathValue("id"), &m) != nil {
		fail(w, 404, "not found")
		return
	}
	instances, err := capacity.List(s.Store)
	if err != nil {
		fail(w, 500, "instances unavailable")
		return
	}
	for _, instance := range instances {
		if instance.Machine == m.ID && jobInProgress(instance.State) {
			fail(w, 409, "active job must finish before removal")
			return
		}
	}
	for _, instance := range instances {
		if instance.Machine != m.ID || instance.State != "idle" {
			continue
		}
		if _, err = capacity.Command(s.Store, m.ID, "drain", map[string]any{"instance": instance.ID}); err != nil {
			fail(w, 500, "command failed")
			return
		}
	}
	saved, err := s.updateMachine(m.ID, func(current *capacity.Machine) error {
		current.State = "removing"
		return nil
	})
	if err != nil {
		fail(w, 500, "save failed")
		return
	}
	s.kickPolicy(saved.ID)
	s.Store.Audit("admin", "machine.remove", saved.ID, "success")
	write(w, 200, saved)
}

func (s *Server) machineUninstallAgent(w http.ResponseWriter, r *http.Request) {
	if !s.elevated(w, r) {
		return
	}
	var m capacity.Machine
	if s.Store.Read("machine", r.PathValue("id"), &m) != nil {
		fail(w, 404, "not found")
		return
	}
	instances, err := capacity.List(s.Store)
	if err != nil {
		fail(w, 500, "instances unavailable")
		return
	}
	for _, instance := range instances {
		if instance.Machine == m.ID && capacity.Active(instance.State) {
			fail(w, 409, "runners must be removed before the agent")
			return
		}
	}
	command := uninstallCommand(s.Cfg.Origin)
	if command == "" {
		fail(w, 500, "origin is not allowed")
		return
	}
	s.Store.Audit("admin", "machine.agent.remove", m.ID, "command shown")
	write(w, 200, map[string]any{"command": command})
}

func uninstallCommand(origin string) string {
	if origin == "" || strings.ContainsAny(origin, "'\\\n\r\t ") || strings.Contains(origin, "${{") {
		return ""
	}
	if !strings.HasPrefix(origin, "https://") && !strings.HasPrefix(origin, "http://127.0.0.1") && !strings.HasPrefix(origin, "http://localhost") {
		return ""
	}
	proto := ""
	if strings.HasPrefix(origin, "https://") {
		proto = " --proto '=https'"
	}
	lines := []string{
		"curl -fsS" + proto + " " + strconv.Quote(origin+"/downloads/uninstall.sh") + " -o /root/runner-fleet-uninstall.sh",
		"sudo env RF_DRAIN_CONFIRMED=yes sh /root/runner-fleet-uninstall.sh",
		"sudo rm -f /root/runner-fleet-uninstall.sh",
	}
	return strings.Join(lines, "\n")
}
