package agent

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"runnerfleet/internal/gitea"
)

func TestGiteaRegisterWritesRequestWithoutEchoingToken(t *testing.T) {
	dir, _ := useServiceDirs(t)
	token := "registration-token-value"
	reg := gitea.Registration{
		ID:          "runner1",
		Instance:    "https://git.example.test",
		Token:       token,
		Name:        "fleet-1",
		Labels:      []string{"ubuntu-latest"},
		Version:     "6.0.1",
		SHA256AMD64: strings.Repeat("ab", 32),
		SHA256ARM64: strings.Repeat("cd", 32),
	}
	body, err := json.Marshal(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err = (&Agent{}).registerGitea(body); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(dir + "/runner1.request")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(written), "action=gitea\n") || !strings.Contains(string(written), "token="+token+"\n") {
		t.Fatal("service request was not written")
	}
	if err = (&Agent{}).registerGitea([]byte(`{"token":"` + token + `"}`)); err == nil || strings.Contains(err.Error(), token) {
		t.Fatalf("invalid registration leaked or passed: %v", err)
	}
}
