package gitea

import (
	"strings"
	"testing"
)

func TestRequestBuildsHostLabelsAndPinnedDownload(t *testing.T) {
	reg := Registration{
		ID:          "runner1",
		Instance:    "https://git.example.test",
		Token:       "registration-token-value",
		Name:        "fleet-1",
		Labels:      []string{"ubuntu-latest", "linux"},
		Version:     "6.0.1",
		SHA256AMD64: strings.Repeat("ab", 32),
		SHA256ARM64: strings.Repeat("cd", 32),
	}
	body, err := Request(reg, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "action=gitea\n") || !strings.Contains(text, "labels=ubuntu-latest:host,linux:host\n") {
		t.Fatalf("request body: %s", text)
	}
	if !strings.Contains(text, "sha256="+reg.SHA256AMD64+"\n") {
		t.Fatal("amd64 checksum was not selected")
	}
	download, err := DownloadURL("6.0.1", "amd64")
	if err != nil || download != "https://dl.gitea.com/gitea-runner/6.0.1/gitea-runner-6.0.1-linux-amd64" {
		t.Fatal(download, err)
	}
	if _, err = DownloadURL("6.0.1", "386"); err == nil {
		t.Fatal("unexpected architecture accepted")
	}
	arm, err := Request(reg, "arm64")
	if err != nil || !strings.Contains(string(arm), "sha256="+reg.SHA256ARM64+"\n") {
		t.Fatal(err)
	}
}

func TestRequestRejectsUnsafeInstanceAndTokenLeakage(t *testing.T) {
	reg := Registration{
		ID:          "runner1",
		Instance:    "https://user:secret@git.example.test/path?x=1",
		Token:       "registration-token-value",
		Name:        "fleet-1",
		Labels:      []string{"ubuntu-latest"},
		Version:     "6.0.1",
		SHA256AMD64: strings.Repeat("ab", 32),
		SHA256ARM64: strings.Repeat("cd", 32),
	}
	if _, err := Request(reg, "amd64"); err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), reg.Token) {
		t.Fatalf("unsafe instance: %v", err)
	}
	reg.Instance = "http://git.example.test"
	if err := InstanceURL(reg.Instance); err == nil {
		t.Fatal("http instance accepted")
	}
	reg.Instance = "https://git.example.test"
	reg.Labels = []string{"ubuntu-latest:docker://image"}
	if _, err := Request(reg, "amd64"); err == nil {
		t.Fatal("docker label accepted")
	}
	reg.Labels = []string{"ubuntu-latest"}
	reg.Token = "short"
	if _, err := Request(reg, "amd64"); err == nil || strings.Contains(err.Error(), "short") {
		t.Fatalf("short token: %v", err)
	}
}
