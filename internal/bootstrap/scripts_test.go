package bootstrap

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallScriptEmbedsHelper(t *testing.T) {
	root := filepath.Join("..", "..")
	installPath := filepath.Join(root, "scripts", "install.sh")
	helperPath := filepath.Join(root, "scripts", "service-runner.sh")
	downloadPath := filepath.Join(root, "web", "build", "downloads", "install.sh")
	install, err := os.ReadFile(installPath)
	if err != nil {
		t.Fatal(err)
	}
	helper, err := os.ReadFile(helperPath)
	if err != nil {
		t.Fatal(err)
	}
	// web/build/downloads is produced by scripts/release.sh and is gitignored.
	download, err := os.ReadFile(downloadPath)
	if err == nil && !bytes.Equal(install, download) {
		t.Fatal("published install.sh drifted from scripts/install.sh")
	}
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	marker := []byte("<<'RUNNER_FLEET_HELPER'\n")
	start := bytes.Index(install, marker)
	if start < 0 {
		t.Fatal("service helper heredoc missing")
	}
	start += len(marker)
	end := bytes.Index(install[start:], []byte("\nRUNNER_FLEET_HELPER\n"))
	if end < 0 {
		t.Fatal("service helper heredoc is not closed")
	}
	embedded := install[start : start+end+1]
	if !bytes.Equal(embedded, helper) {
		t.Fatal("embedded service helper drifted from scripts/service-runner.sh")
	}
	for _, path := range []string{installPath, helperPath, filepath.Join(root, "scripts", "uninstall.sh")} {
		if err := exec.Command("sh", "-n", path).Run(); err != nil {
			t.Fatal(path, err)
		}
	}
	text := string(install)
	codeCheck := strings.Index(text, "Falta o arquivo do código")
	packageCall := strings.LastIndex(text, "\nprepare_host_packages\n")
	ttyCheck := strings.Index(text, "[ ! -t 0 ]")
	prompt := strings.Index(text, "Cole o código e tecle Enter")
	if codeCheck < 0 || packageCall < 0 || codeCheck > packageCall {
		t.Fatal("enrollment file is checked after package installation")
	}
	if ttyCheck < 0 || prompt < 0 || ttyCheck > prompt || prompt > codeCheck {
		t.Fatal("installer reads the enrollment code before checking the terminal, or after the file check")
	}
	if !strings.Contains(text, "read -r enrollment_code") || strings.Contains(text, "--code ") {
		t.Fatal("installer does not keep the enrollment code off the command line")
	}
	existing := strings.Index(text, "if [ -f /var/lib/runner-fleet-agent/config.json ]; then")
	choice := strings.Index(text, "Digite trocar para apagar essa identidade agora")
	updated := strings.Index(text, "Agente atualizado. Ele reconecta sozinho.")
	if existing < 0 || choice < existing || updated < choice || prompt < updated {
		t.Fatal("existing agent is not an interactive choice before enrollment")
	}
	if !strings.Contains(text, `[ -t 0 ] && [ -z "${RF_CODE_FILE-}" ]`) {
		t.Fatal("identity replacement is offered to unattended installs")
	}
	ttySudo := strings.Index(text, "sudo -t env")
	plainSudo := strings.Index(text, "\n      sudo env")
	if ttySudo < 0 || plainSudo < 0 || ttySudo > plainSudo {
		t.Fatal("sudo allocates a terminal only for the interactive installer")
	}
	if strings.Index(text, "exec su -c") < 0 || !strings.Contains(text, "O sudo desta sessão não pode executar o instalador.") {
		t.Fatal("installer does not fall back to su when sudo cannot run it")
	}
	for _, needle := range []string{"amzn", "liblttng-ust0", "dnf install", "zypper --non-interactive", "curl-minimal", "libopenssl3"} {
		if !strings.Contains(text, needle) {
			t.Fatalf("installer missing %s", needle)
		}
	}
	if strings.Contains(text, "NOPASSWD") || strings.Contains(text, "sudoers") {
		t.Fatal("installer grants sudo")
	}
	helperText := string(helper)
	if strings.Contains(helperText, "RUNNER_ALLOW_RUNAS_ROOT") || strings.Contains(helperText, "--ephemeral") || strings.Contains(helperText, "eval ") {
		t.Fatal("service helper is not a locked-down persistent runner")
	}
	if !strings.Contains(helperText, "--disableupdate") || !strings.Contains(helperText, "fleet-runner") {
		t.Fatal("service helper does not configure the official runner")
	}
	if !strings.Contains(helperText, "https://dl.gitea.com/gitea-runner/") || !strings.Contains(helperText, "--token-file") {
		t.Fatal("gitea helper does not pin the download or keep the token off the command line")
	}
	if strings.Contains(helperText, "req_download") {
		t.Fatal("gitea download URL comes from the request")
	}
}
