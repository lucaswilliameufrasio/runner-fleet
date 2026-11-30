package discovery

import (
	"strings"
	"testing"
)

func TestChooseUsesOnlineMachineThenHosted(t *testing.T) {
	stops := []Stop{
		{Kind: "machine", Machine: "build-host", Labels: []string{"self-hosted", "linux"}},
		{Kind: "hosted", Run: "ubuntu-latest"},
	}
	if err := ValidateStops(stops); err != nil {
		t.Fatal(err)
	}
	got, err := Choose(stops, map[string]bool{"build-host": true})
	if err != nil {
		t.Fatal(err)
	}
	if got != `["self-hosted","linux"]` {
		t.Fatalf("online machine: %s", got)
	}
	got, err = Choose(stops, map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	if got != `["ubuntu-latest"]` {
		t.Fatalf("hosted fallback: %s", got)
	}
	if _, err = Choose([]Stop{{Kind: "machine", Machine: "build-host", Labels: []string{"self-hosted", "linux"}}}, map[string]bool{}); err == nil || !strings.Contains(err.Error(), "no destination available") {
		t.Fatalf("expected closed choice, got %v", err)
	}
}

func TestChooseUsesTheFirstEnabledHostedLabel(t *testing.T) {
	off := false
	stops := []Stop{
		{Kind: "machine", Machine: "build-host", Labels: []string{"self-hosted", "linux"}},
		{Kind: "hosted", Run: "boat"},
		{Kind: "hosted", Run: "instabox-medium", Enabled: &off},
		{Kind: "hosted", Run: "ubuntu-latest"},
	}
	if err := ValidateStops(stops); err != nil {
		t.Fatal(err)
	}
	got, err := Choose(stops, map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	if got != `["boat"]` {
		t.Fatalf("first hosted label: %s", got)
	}
	stops[1].Enabled = &off
	got, err = Choose(stops, map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	if got != `["ubuntu-latest"]` {
		t.Fatalf("disabled label was not skipped: %s", got)
	}
	stops[3].Enabled = &off
	if _, err = Choose(stops, map[string]bool{}); err == nil || !strings.Contains(err.Error(), "no destination available") {
		t.Fatalf("expected closed choice when every hosted label is off, got %v", err)
	}
	got, err = Choose(stops, map[string]bool{"build-host": true})
	if err != nil {
		t.Fatal(err)
	}
	if got != `["self-hosted","linux"]` {
		t.Fatalf("online machine still wins: %s", got)
	}
	if err = ValidateStops([]Stop{
		{Kind: "hosted", Run: "boat"},
		{Kind: "hosted", Run: "boat"},
	}); err == nil {
		t.Fatal("duplicate hosted label accepted")
	}
}

func TestValidateStopsRejectsHostedInTheMiddle(t *testing.T) {
	stops := []Stop{
		{Kind: "machine", Machine: "build-host", Labels: []string{"self-hosted"}},
		{Kind: "hosted", Run: "ubuntu-latest"},
		{Kind: "machine", Machine: "other-host", Labels: []string{"self-hosted"}},
	}
	if err := ValidateStops(stops); err == nil {
		t.Fatal("hosted stop in the middle accepted")
	}
	if err := ValidateStops([]Stop{{Kind: "hosted", Run: "${{ vars.RUNNER }}"}}); err == nil {
		t.Fatal("expression accepted")
	}
}

func TestAttachInsertsSelectorAndPreservesTheRest(t *testing.T) {
	src := "# keep\non: push\njobs:\n  build:\n    runs-on: ubuntu-latest # note\n    steps:\n      - run: echo ok\n"
	got, err := Attach(src, "build", "https://fleet.example.test/api/route/token")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "# keep") || !strings.Contains(got, "echo ok") || !strings.Contains(got, "# note") {
		t.Fatalf("unrelated content changed: %s", got)
	}
	if !strings.Contains(got, "runs-on: ${{ fromJSON(needs.fleet.outputs.runner) }} # note") {
		t.Fatalf("missing fromJSON line: %s", got)
	}
	if !strings.Contains(got, "needs: fleet") || !strings.Contains(got, "\n  fleet:\n") {
		t.Fatalf("selector job missing: %s", got)
	}
	if !strings.Contains(got, "--proto '=https'") {
		t.Fatalf("https curl missing proto lock: %s", got)
	}
	jobs, err := Analyze(got)
	if err != nil || len(jobs) != 2 {
		t.Fatalf("analyze: %v %+v", err, jobs)
	}
	local, err := Attach(src, "build", "http://127.0.0.1:8080/api/route/token")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(local, "--proto") {
		t.Fatalf("localhost http locked to https: %s", local)
	}
}

func TestAttachRefusesMatrixNeedsAndExistingFleet(t *testing.T) {
	matrix := "jobs:\n  build:\n    strategy:\n      matrix:\n        os: [ubuntu-24.04]\n    runs-on: ${{ matrix.os }}\n"
	if _, err := Attach(matrix, "build", "https://fleet.example.test/api/route/token"); err == nil {
		t.Fatal("matrix rewritten")
	}
	needs := "jobs:\n  build:\n    needs: test\n    runs-on: ubuntu-latest\n"
	if _, err := Attach(needs, "build", "https://fleet.example.test/api/route/token"); err == nil {
		t.Fatal("job with needs rewritten")
	}
	taken := "jobs:\n  fleet:\n    runs-on: ubuntu-latest\n  build:\n    runs-on: ubuntu-latest\n"
	if _, err := Attach(taken, "build", "https://fleet.example.test/api/route/token"); err == nil {
		t.Fatal("existing fleet job rewritten")
	}
	if _, err := Attach("jobs:\n  build:\n    runs-on: ubuntu-latest\n", "build", "http://example.test/api/route/token"); err == nil {
		t.Fatal("public http URL accepted")
	}
}
