package gitea

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

var (
	versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	shaPattern     = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	namePattern    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	labelPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	tokenPattern   = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]{8,512}$`)
	idPattern      = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

type Registration struct {
	ID          string   `json:"id"`
	Instance    string   `json:"instance"`
	Token       string   `json:"token"`
	Name        string   `json:"name"`
	Labels      []string `json:"labels"`
	Version     string   `json:"version"`
	SHA256AMD64 string   `json:"sha256_amd64"`
	SHA256ARM64 string   `json:"sha256_arm64"`
}

func InstanceURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return errors.New("gitea instance must be https")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" || strings.ContainsAny(raw, " \t\r\n\"'`#${}\\") {
		return errors.New("gitea instance must be https")
	}
	if parsed.Hostname() == "" || strings.Contains(parsed.Hostname(), "..") {
		return errors.New("gitea instance must be https")
	}
	return nil
}

func DownloadURL(version, arch string) (string, error) {
	if !versionPattern.MatchString(version) {
		return "", errors.New("invalid gitea runner version")
	}
	if arch != "amd64" && arch != "arm64" {
		return "", errors.New("unsupported architecture")
	}
	return "https://dl.gitea.com/gitea-runner/" + version + "/gitea-runner-" + version + "-linux-" + arch, nil
}

func HostLabels(labels []string) (string, error) {
	if len(labels) == 0 || len(labels) > 16 {
		return "", errors.New("invalid gitea labels")
	}
	out := make([]string, 0, len(labels))
	seen := map[string]bool{}
	for _, label := range labels {
		if !labelPattern.MatchString(label) || strings.Contains(label, "${{") || seen[label] {
			return "", errors.New("invalid gitea labels")
		}
		seen[label] = true
		out = append(out, label+":host")
	}
	return strings.Join(out, ","), nil
}

func Request(reg Registration, arch string) ([]byte, error) {
	if !idPattern.MatchString(reg.ID) || !namePattern.MatchString(reg.Name) || !tokenPattern.MatchString(reg.Token) {
		return nil, errors.New("invalid gitea registration")
	}
	if err := InstanceURL(reg.Instance); err != nil {
		return nil, errors.New("invalid gitea registration")
	}
	checksum := reg.SHA256AMD64
	if arch == "arm64" {
		checksum = reg.SHA256ARM64
	} else if arch != "amd64" {
		return nil, errors.New("unsupported architecture")
	}
	if !shaPattern.MatchString(reg.SHA256AMD64) || !shaPattern.MatchString(reg.SHA256ARM64) || !shaPattern.MatchString(checksum) {
		return nil, errors.New("invalid gitea checksum")
	}
	if _, err := DownloadURL(reg.Version, arch); err != nil {
		return nil, err
	}
	labels, err := HostLabels(reg.Labels)
	if err != nil {
		return nil, err
	}
	fields := []struct {
		key   string
		value string
	}{
		{key: "action", value: "gitea"},
		{key: "id", value: reg.ID},
		{key: "url", value: reg.Instance},
		{key: "token", value: reg.Token},
		{key: "name", value: reg.Name},
		{key: "labels", value: labels},
		{key: "version", value: reg.Version},
		{key: "sha256", value: checksum},
	}
	var body strings.Builder
	for _, field := range fields {
		if strings.ContainsAny(field.value, "\n\r\x00") {
			return nil, errors.New("invalid gitea registration")
		}
		body.WriteString(field.key)
		body.WriteByte('=')
		body.WriteString(field.value)
		body.WriteByte('\n')
	}
	encoded := body.String()
	if strings.Contains(encoded, "http://") || strings.Contains(encoded, "releases/download") {
		return nil, errors.New("invalid gitea registration")
	}
	return []byte(encoded), nil
}
