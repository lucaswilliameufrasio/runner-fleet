package server

import (
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/gorilla/websocket"
	"net/http"
	"runnerfleet/internal/capacity"
	"runnerfleet/internal/security"
	"runnerfleet/internal/store"
	"strings"
	"time"
)

type message struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

func (s *Server) AgentHandler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /agent", s.channel)
	return m
}
func (s *Server) channel(w http.ResponseWriter, r *http.Request) {
	id := ""
	if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
		admitted, err := s.admit(r.TLS.PeerCertificates[0])
		if err != nil {
			fail(w, 403, err.Error())
			return
		}
		id = admitted
	}
	up := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == "" }}
	conn, e := up.Upgrade(w, r, nil)
	if e != nil {
		return
	}
	conn.SetReadLimit(512 << 10)
	if id == "" {
		admitted, err := s.authenticateProxied(conn)
		if err != nil {
			conn.Close()
			return
		}
		id = admitted
	}
	kick := make(chan struct{}, 1)
	s.mu.Lock()
	if old := s.channels[id]; old != nil {
		old.Close()
	}
	s.channels[id] = conn
	s.kicks[id] = kick
	s.mu.Unlock()
	defer func() {
		conn.Close()
		s.mu.Lock()
		if s.channels[id] == conn {
			delete(s.channels, id)
		}
		if s.kicks[id] == kick {
			delete(s.kicks, id)
		}
		s.mu.Unlock()
	}()
	incoming := make(chan message, 8)
	done := make(chan struct{})
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		defer close(done)
		for {
			conn.SetReadDeadline(time.Now().Add(60 * time.Second))
			var v message
			if conn.ReadJSON(&v) != nil {
				return
			}
			select {
			case incoming <- v:
			case <-stop:
				return
			}
		}
	}()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	sent := map[string]int64{}
	var m capacity.Machine
	for {
		select {
		case <-done:
			return
		case <-kick:
			if s.sendPolicy(conn, id) != nil {
				return
			}
		case v := <-incoming:
			if s.Store.Read("machine", id, &m) != nil || m.State == "revoked" {
				return
			}
			switch v.Type {
			case "heartbeat":
				var data struct {
					Doctor         map[string]any      `json:"doctor"`
					Telemetry      map[string]any      `json:"telemetry"`
					Instances      []capacity.Instance `json:"instances"`
					Logs           map[string]string   `json:"logs"`
					InterruptingAt int64               `json:"interrupting_at"`
				}
				if json.Unmarshal(v.Data, &data) != nil {
					return
				}
				updated, err := s.updateMachine(id, func(m *capacity.Machine) error {
					if m.State == "revoked" {
						return errStopChannel
					}
					m.LastSeen = time.Now().Unix()
					m.Doctor = data.Doctor
					m.Telemetry = data.Telemetry
					idle := true
					for _, instance := range data.Instances {
						if instance.State == "busy" || instance.State == "provisioning" || instance.State == "cleaning" {
							idle = false
							break
						}
					}
					if idle {
						if m.IdleSince == 0 {
							m.IdleSince = m.LastSeen
						}
					} else {
						m.IdleSince = 0
					}
					if data.InterruptingAt > 0 {
						m.InterruptingAt = data.InterruptingAt
						m.State = "draining"
					} else if !preserveMachineState(m.State) {
						m.State = "online"
					}
					return nil
				})
				if err != nil {
					return
				}
				if data.InterruptingAt > 0 {
					s.alert("spot-interruption:"+id, "Interrupção Spot anunciada", updated.Name)
				}
				for _, v := range data.Instances {
					current, e := capacity.Get(s.Store, v.ID)
					if e != nil || current.Machine != id || !capacity.Active(current.State) || current.State == "cleaned" {
						continue
					}
					switch v.State {
					case "idle", "busy", "cleaning", "cleaned", "provisioning":
						capacity.Update(s.Store, v.ID, v.State, v.Error)
					}
				}
				if data.InterruptingAt > 0 {
					for _, instance := range data.Instances {
						if instance.State == "idle" {
							drainOnce(s.Store, id, instance.ID)
						}
					}
				}
				for instance, log := range data.Logs {
					v, e := capacity.Get(s.Store, instance)
					if e == nil && v.Machine == id {
						if len(log) > 16384 {
							log = log[len(log)-16384:]
						}
						s.Store.Put("agentlog", instance, map[string]any{"id": instance, "machine": id, "log": log, "observed_at": time.Now().Unix()})
					}
				}
				if s.sendPolicy(conn, id) != nil {
					return
				}
				retired := []string{}
				all, _ := capacity.List(s.Store)
				for _, v := range all {
					if v.Machine == id && (v.State == "removed" || v.State == "failed") {
						retired = append(retired, v.ID)
					}
				}
				if len(retired) > 0 {
					if conn.WriteJSON(map[string]any{"type": "retired", "data": retired}) != nil {
						return
					}
				}
			case "ack":
				var a struct {
					ID    string `json:"id"`
					OK    bool   `json:"ok"`
					Error string `json:"error"`
				}
				if json.Unmarshal(v.Data, &a) != nil {
					return
				}
				state := "done"
				if !a.OK {
					state = "failed"
				}
				s.Store.DB.Exec(`UPDATE commands SET state=?,result=? WHERE id=? AND machine=?`, state, a.Error, a.ID, id)
			case "rotate":
				var rotate struct{ CSR string }
				if json.Unmarshal(v.Data, &rotate) != nil {
					return
				}
				cert, serial, e := s.CA.Issue(rotate.CSR, id)
				if e != nil {
					return
				}
				if _, err := s.updateMachine(id, func(m *capacity.Machine) error {
					if m.State == "revoked" {
						return errStopChannel
					}
					m.Serials = append(m.Serials, serial)
					if len(m.Serials) > 2 {
						m.Serials = m.Serials[len(m.Serials)-2:]
					}
					return nil
				}); err != nil {
					return
				}
				if conn.WriteJSON(map[string]any{"type": "certificate", "data": map[string]any{"cert": cert}}) != nil {
					return
				}
			}
		case <-tick.C:
			if s.Store.Read("machine", id, &m) != nil || m.State == "revoked" {
				return
			}
			rows, e := s.Store.DB.Query(`SELECT id,kind,data,expires FROM commands WHERE machine=? AND state='pending' AND kind!='drain' ORDER BY expires LIMIT 100`, id)
			if e != nil {
				continue
			}
			type cmd struct {
				ID, Kind, Data string
				Expires        int64
			}
			a := []cmd{}
			for rows.Next() {
				var c cmd
				rows.Scan(&c.ID, &c.Kind, &c.Data, &c.Expires)
				a = append(a, c)
			}
			rows.Close()
			for _, c := range a {
				if time.Now().Unix()-sent[c.ID] < 15 {
					continue
				}
				if c.Expires < time.Now().Unix() {
					s.Store.DB.Exec(`UPDATE commands SET state='expired' WHERE id=?`, c.ID)
					var data map[string]any
					json.Unmarshal([]byte(c.Data), &data)
					if instance, ok := data["instance"].(string); ok {
						capacity.Command(s.Store, id, "drain", map[string]any{"instance": instance})
					}
					continue
				}
				var data any
				json.Unmarshal([]byte(c.Data), &data)
				if c.Kind == "start" || c.Kind == "gitea-register" {
					v, _ := data.(map[string]any)
					raw, e := security.Open(s.Key, text(v["encrypted"]))
					if e != nil {
						continue
					}
					json.Unmarshal(raw, &data)
				}
				conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if conn.WriteJSON(map[string]any{"type": "command", "data": map[string]any{"id": c.ID, "kind": c.Kind, "payload": data, "expires": c.Expires}}) != nil {
					return
				}
				sent[c.ID] = time.Now().Unix()
			}
		}
	}
}

func (s *Server) sendPolicy(conn *websocket.Conn, id string) error {
	var current capacity.Machine
	if err := s.Store.Read("machine", id, &current); err != nil {
		return err
	}
	if current.State == "revoked" {
		return errStopChannel
	}
	conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return conn.WriteJSON(map[string]any{"type": "policy", "data": current})
}

func (s *Server) admit(cert *x509.Certificate) (string, error) {
	id := cert.Subject.CommonName
	var m capacity.Machine
	if s.Store.Read("machine", id, &m) != nil || m.State == "revoked" {
		return "", errors.New("machine revoked or unknown")
	}
	allowed := false
	for _, serial := range m.Serials {
		if serial == cert.SerialNumber.String() {
			allowed = true
		}
	}
	if !allowed {
		return "", errors.New("certificate not registered")
	}
	return id, nil
}

func (s *Server) authenticateProxied(conn *websocket.Conn) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	nonce := base64.RawURLEncoding.EncodeToString(buf)
	conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := conn.WriteJSON(map[string]any{"type": "challenge", "data": map[string]any{"nonce": nonce}}); err != nil {
		return "", err
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		conn.SetReadDeadline(deadline)
		var v message
		if err := conn.ReadJSON(&v); err != nil {
			return "", err
		}
		if v.Type != "auth" {
			continue
		}
		var body struct {
			Cert      string `json:"cert"`
			Signature string `json:"signature"`
		}
		if json.Unmarshal(v.Data, &body) != nil {
			return "", errors.New("invalid proof")
		}
		cert, err := security.ParseAgentCert(s.CA.Cert, body.Cert)
		if err != nil {
			return "", err
		}
		if err = security.VerifyAgentAuth(cert, nonce, body.Signature); err != nil {
			return "", err
		}
		return s.admit(cert)
	}
}

var _ = strings.Contains
var _ = store.JSON
