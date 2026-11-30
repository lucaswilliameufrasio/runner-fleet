package discovery

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Stop is one destination in the panel order. Machines come first and are used
// only while online. Hosted labels follow, in order. A missing Enabled means
// the hosted label stays on, so an older saved route is not turned off.
type Stop struct {
	Kind    string   `json:"kind"`
	Machine string   `json:"machine,omitempty"`
	Labels  []string `json:"labels,omitempty"`
	Run     string   `json:"run,omitempty"`
	Enabled *bool    `json:"enabled,omitempty"`
}

var (
	labelPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	machinePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// Choose returns the runs-on value as a JSON array. The first eligible stop wins.
func Choose(stops []Stop, online map[string]bool) (string, error) {
	for _, stop := range stops {
		if stop.Kind == "machine" {
			if !online[stop.Machine] || len(stop.Labels) == 0 {
				continue
			}
			if !labelsAllowed(stop.Labels) {
				return "", fmt.Errorf("label is not allowed")
			}
			encoded, err := json.Marshal(stop.Labels)
			if err != nil {
				return "", err
			}
			return string(encoded), nil
		}
		if stop.Kind == "hosted" {
			if !hostedEnabled(stop) {
				continue
			}
			if !labelPattern.MatchString(stop.Run) || strings.Contains(stop.Run, "${{") {
				return "", fmt.Errorf("hosted label is not allowed")
			}
			encoded, err := json.Marshal([]string{stop.Run})
			if err != nil {
				return "", err
			}
			return string(encoded), nil
		}
	}
	return "", fmt.Errorf("no destination available")
}

// ValidateStops requires machines first and one or more hosted labels after them.
func ValidateStops(stops []Stop) error {
	if len(stops) == 0 {
		return fmt.Errorf("at least one stop is required")
	}
	seenMachine := map[string]bool{}
	seenRun := map[string]bool{}
	hosted := 0
	for _, stop := range stops {
		if stop.Kind == "hosted" {
			hosted++
			if stop.Machine != "" || len(stop.Labels) > 0 {
				return fmt.Errorf("hosted stop only has a run label")
			}
			if !labelPattern.MatchString(stop.Run) || strings.Contains(stop.Run, "${{") {
				return fmt.Errorf("hosted label is not allowed")
			}
			if seenRun[stop.Run] {
				return fmt.Errorf("hosted label repeated")
			}
			seenRun[stop.Run] = true
			continue
		}
		if stop.Kind != "machine" {
			return fmt.Errorf("unknown stop")
		}
		if hosted > 0 {
			return fmt.Errorf("hosted stop must be last")
		}
		if !machinePattern.MatchString(stop.Machine) {
			return fmt.Errorf("machine id is not allowed")
		}
		if seenMachine[stop.Machine] {
			return fmt.Errorf("machine repeated")
		}
		seenMachine[stop.Machine] = true
		if !labelsAllowed(stop.Labels) {
			return fmt.Errorf("label is not allowed")
		}
	}
	if hosted == 0 {
		return fmt.Errorf("hosted stop must be last")
	}
	return nil
}

func hostedEnabled(stop Stop) bool {
	return stop.Enabled == nil || *stop.Enabled
}

func labelsAllowed(labels []string) bool {
	if len(labels) == 0 {
		return false
	}
	for _, label := range labels {
		if strings.Contains(label, "${{") || !labelPattern.MatchString(label) {
			return false
		}
	}
	return true
}

// ValidRouteURL allows HTTPS, and HTTP only for localhost tests.
func ValidRouteURL(raw string) error {
	if raw == "" || strings.ContainsAny(raw, " \t\r\n\"'`#${}\\") {
		return fmt.Errorf("route URL is not allowed")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("route URL is not allowed")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Hostname() == "" {
		return fmt.Errorf("route URL is not allowed")
	}
	if parsed.Scheme == "https" {
		return nil
	}
	if parsed.Scheme == "http" && (parsed.Hostname() == "localhost" || parsed.Hostname() == "127.0.0.1") {
		return nil
	}
	return fmt.Errorf("route URL is not allowed")
}

// Attach inserts the fleet selector before a static job and points runs-on at its output.
// It edits those lines only. Matrices, groups, needs, and reusable workflows are refused.
func Attach(content, jobID, routeURL string) (string, error) {
	if jobID == "" || jobID == "fleet" {
		return "", fmt.Errorf("job fleet is reserved")
	}
	if err := ValidRouteURL(routeURL); err != nil {
		return "", err
	}
	parsed, err := Analyze(content)
	if err != nil {
		return "", err
	}
	var target Job
	found := false
	for _, job := range parsed {
		if job.ID == "fleet" {
			return "", fmt.Errorf("job fleet already exists")
		}
		if job.ID == jobID {
			target = job
			found = true
		}
	}
	if !found {
		return "", fmt.Errorf("job not found")
	}
	if target.Line == 0 || target.EndLine != target.Line || target.Status == "unresolved" || target.Status == "matrix" || target.Group != "" || target.Reusable != "" {
		return "", fmt.Errorf("complex destination: manual review required")
	}
	var doc yaml.Node
	if err = yaml.Unmarshal([]byte(content), &doc); err != nil {
		return "", err
	}
	if len(doc.Content) == 0 {
		return "", fmt.Errorf("job not found")
	}
	jobs := field(doc.Content[0], "jobs")
	if jobs == nil {
		return "", fmt.Errorf("job not found")
	}
	var keyNode, valueNode *yaml.Node
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		if jobs.Content[i].Value == jobID {
			keyNode = jobs.Content[i]
			valueNode = jobs.Content[i+1]
		}
	}
	if keyNode == nil || valueNode == nil {
		return "", fmt.Errorf("job not found")
	}
	if field(valueNode, "needs") != nil || field(valueNode, "uses") != nil {
		return "", fmt.Errorf("complex destination: manual review required")
	}
	runNode := field(valueNode, "runs-on")
	if runNode == nil || runNode.Kind != yaml.ScalarNode || runNode.Line != target.Line {
		return "", fmt.Errorf("complex destination: manual review required")
	}
	lines := strings.Split(content, "\n")
	keyIdx := keyNode.Line - 1
	runIdx := runNode.Line - 1
	if keyIdx < 0 || runIdx <= keyIdx || runIdx >= len(lines) || keyIdx >= len(lines) {
		return "", fmt.Errorf("complex destination: manual review required")
	}
	if !strings.Contains(lines[keyIdx], jobID) {
		return "", fmt.Errorf("job key line mismatch")
	}
	old := lines[runIdx]
	indent := old[:len(old)-len(strings.TrimLeft(old, " \t"))]
	comment := ""
	if mark := strings.Index(old, " #"); mark >= 0 {
		comment = old[mark:]
	}
	lines[runIdx] = indent + "runs-on: ${{ fromJSON(needs.fleet.outputs.runner) }}" + comment
	lines = insertLines(lines, runIdx, []string{indent + "needs: fleet"})
	keyIndent := lines[keyIdx][:len(lines[keyIdx])-len(strings.TrimLeft(lines[keyIdx], " \t"))]
	https := strings.HasPrefix(routeURL, "https://")
	lines = insertLines(lines, keyIdx, fleetLines(keyIndent, strconv.Quote(routeURL), https))
	result := strings.Join(lines, "\n")
	checked, err := Analyze(result)
	if err != nil {
		return "", fmt.Errorf("selector rewrite would invalidate YAML: %w", err)
	}
	hasFleet := false
	hasTarget := false
	for _, job := range checked {
		if job.ID == "fleet" {
			hasFleet = true
		}
		if job.ID == jobID && strings.Contains(job.Source, "fromJSON(needs.fleet.outputs.runner)") {
			hasTarget = true
		}
	}
	if !hasFleet || !hasTarget {
		return "", fmt.Errorf("selector rewrite did not attach")
	}
	return result, nil
}

func insertLines(lines []string, at int, extra []string) []string {
	out := make([]string, 0, len(lines)+len(extra))
	out = append(out, lines[:at]...)
	out = append(out, extra...)
	out = append(out, lines[at:]...)
	return out
}

func fleetLines(indent, quotedURL string, https bool) []string {
	proto := ""
	if https {
		proto = " --proto '=https'"
	}
	curl := "runner=$(curl -fsS" + proto + " --retry 3 --retry-delay 2 \"$RF_ROUTE\")"
	i1 := indent + "  "
	i2 := indent + "    "
	i3 := indent + "      "
	i4 := indent + "        "
	return []string{
		indent + "fleet:",
		i1 + "runs-on: ubuntu-latest",
		i1 + "outputs:",
		i2 + "runner: ${{ steps.choose.outputs.runner }}",
		i1 + "steps:",
		i2 + "- id: choose",
		i3 + "env:",
		i4 + "RF_ROUTE: " + quotedURL,
		i3 + "run: |",
		i4 + curl,
		i4 + "echo \"runner=$runner\" >> \"$GITHUB_OUTPUT\"",
	}
}
