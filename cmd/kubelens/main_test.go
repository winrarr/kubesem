package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"kubelens/pkg/analyzerprotocol"
	"kubelens/pkg/kernel"
)

func TestRunAnalyzeText(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	err := run(context.Background(), []string{"analyze", fixturePath(t, "flux", "flux-system", "kustomizations.yaml"), "--output", "text", "--hints", fixturePath(t, "flux", "analysis-hints.json")}, &out)
	if err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if !strings.Contains(out.String(), "Root ") {
		t.Fatalf("analyze output missing root header:\n%s", out.String())
	}
}

func TestRunExplainAndImpact(t *testing.T) {
	t.Parallel()

	var explainOut bytes.Buffer
	err := run(context.Background(), []string{"explain", "subject", fixturePath(t, "flux", "flux-system", "kustomizations.yaml"), "Deployment/apps/app", "--output", "text", "--hints", fixturePath(t, "flux", "analysis-hints.json")}, &explainOut)
	if err != nil {
		t.Fatalf("run explain subject error = %v", err)
	}
	if !strings.Contains(explainOut.String(), "Subject apps/v1/Deployment/apps/app") {
		t.Fatalf("unexpected explain output:\n%s", explainOut.String())
	}
	if !strings.Contains(explainOut.String(), "Assertions") {
		t.Fatalf("subject explanation should list assertions:\n%s", explainOut.String())
	}

	var impactOut bytes.Buffer
	err = run(context.Background(), []string{"impact", fixturePath(t, "flux", "flux-system", "kustomizations.yaml"), "Namespace/apps", "--output", "text", "--hints", fixturePath(t, "flux", "analysis-hints.json")}, &impactOut)
	if err != nil {
		t.Fatalf("run impact error = %v", err)
	}
	if !strings.Contains(impactOut.String(), "Transitive Dependents") {
		t.Fatalf("unexpected impact output:\n%s", impactOut.String())
	}
}

func TestRunCommandMatrix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		mustSee string
	}{
		{
			name:    "render yaml",
			args:    []string{"render", fixturePath(t, "plain"), "--output", "yaml"},
			mustSee: "kind: Deployment",
		},
		{
			name:    "graph dot",
			args:    []string{"graph", fixturePath(t, "plain"), "--output", "dot"},
			mustSee: "digraph kubelens",
		},
		{
			name:    "graph mermaid",
			args:    []string{"graph", fixturePath(t, "flux-eso", "flux-system", "kustomizations.yaml"), "--output", "mermaid", "--hints", fixturePath(t, "flux-eso", "analysis-hints.json")},
			mustSee: "flowchart TD",
		},
		{
			name:    "plan text",
			args:    []string{"plan", fixturePath(t, "eso", "app.yaml"), "--output", "text"},
			mustSee: "Phase 1",
		},
		{
			name:    "diagnose json",
			args:    []string{"diagnose", fixturePath(t, "plain"), "--output", "json"},
			mustSee: "UnresolvedReference",
		},
		{
			name:    "explain edge text",
			args:    []string{"explain", "edge", fixturePath(t, "flux-eso", "flux-system", "kustomizations.yaml"), "external-secrets.io/v1beta1/ExternalSecret/apps/app-secret", "apps/v1/Deployment/apps/app", "--output", "text", "--hints", fixturePath(t, "flux-eso", "analysis-hints.json")},
			mustSee: "flux-managed-dependency",
		},
		{
			name:    "impact json",
			args:    []string{"impact", fixturePath(t, "eso", "app.yaml"), "Deployment/demo/app", "--output", "json"},
			mustSee: "\"transitiveDependencies\"",
		},
		{
			name:    "hints text",
			args:    []string{"hints", "--output", "text"},
			mustSee: "flux.source-binding",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			err := run(context.Background(), tt.args, &out)
			if err != nil {
				t.Fatalf("run(%v) error = %v", tt.args, err)
			}
			if !strings.Contains(out.String(), tt.mustSee) {
				t.Fatalf("output missing %q:\n%s", tt.mustSee, out.String())
			}
		})
	}
}

func TestRunAnalyzeJSONForFluxESO(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	err := run(context.Background(), []string{"analyze", fixturePath(t, "flux-eso", "flux-system", "kustomizations.yaml"), "--output", "json", "--hints", fixturePath(t, "flux-eso", "analysis-hints.json")}, &out)
	if err != nil {
		t.Fatalf("run analyze error = %v", err)
	}

	var document map[string]any
	if err := json.Unmarshal(out.Bytes(), &document); err != nil {
		t.Fatalf("json.Unmarshal error = %v", err)
	}
	summary, _ := document["summary"].(map[string]any)
	if got := int(summary["derivedObjectCount"].(float64)); got < 1 {
		t.Fatalf("derivedObjectCount = %d, want >= 1", got)
	}
}

func TestRunAnalyzeWithoutFluxHintShowsUnresolvedSource(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	err := run(context.Background(), []string{"diagnose", fixturePath(t, "flux", "flux-system", "kustomizations.yaml"), "--output", "text"}, &out)
	if err != nil {
		t.Fatalf("run diagnose error = %v", err)
	}
	if !strings.Contains(out.String(), "UnresolvedSource") {
		t.Fatalf("expected unresolved source diagnostic:\n%s", out.String())
	}
}

func TestRunHintsWithAnalyzerConfig(t *testing.T) {
	t.Parallel()

	configPath := writeAnalyzerConfig(t)

	var out bytes.Buffer
	err := run(context.Background(), []string{"hints", "--output", "text", "--config", configPath}, &out)
	if err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if !strings.Contains(out.String(), "helper.binding") {
		t.Fatalf("expected helper hint spec in output:\n%s", out.String())
	}
}

func TestRunAnalyzeWithAnalyzerConfig(t *testing.T) {
	t.Parallel()

	configPath := writeAnalyzerConfig(t)

	var out bytes.Buffer
	err := run(context.Background(), []string{"analyze", fixturePath(t, "plain"), "--output", "json", "--config", configPath}, &out)
	if err != nil {
		t.Fatalf("run() error = %v", err)
	}

	var document map[string]any
	if err := json.Unmarshal(out.Bytes(), &document); err != nil {
		t.Fatalf("json.Unmarshal error = %v", err)
	}
	subjects, _ := document["subjects"].([]any)
	found := false
	for _, item := range subjects {
		subject, _ := item.(map[string]any)
		if subject["id"] == "helper.cli.subject" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected helper.cli.subject in subjects: %#v", subjects)
	}
}

func TestReadHintsSupportsGenericPayload(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "hints.json")
	data := `{"hints":[{"kind":"flux.source-binding","payload":{"sourceKey":"source.toolkit.fluxcd.io/v1/GitRepository/flux-system/platform","artifactRoot":"."}}]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	hints, err := readHints(path)
	if err != nil {
		t.Fatalf("readHints() error = %v", err)
	}
	if len(hints) != 1 {
		t.Fatalf("len(hints) = %d, want 1", len(hints))
	}
	if got, want := hints[0].Payload["artifactRoot"], dir; got != want {
		t.Fatalf("artifactRoot = %#v, want %#v", got, want)
	}
}

func TestReadHintsRejectsLegacyValues(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "hints.json")
	data := `{"hints":[{"kind":"flux.source-binding","values":{"sourceKey":"source.toolkit.fluxcd.io/v1/GitRepository/flux-system/platform","artifactRoot":"."}}]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	_, err := readHints(path)
	if err == nil {
		t.Fatalf("readHints() error = nil, want parse failure for legacy values")
	}
}

func TestReadHintsRejectsHintVersion(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "hints.json")
	data := `{"hints":[{"kind":"flux.source-binding","version":"old","payload":{"sourceKey":"source.toolkit.fluxcd.io/v1/GitRepository/flux-system/platform","artifactRoot":"."}}]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	_, err := readHints(path)
	if err == nil {
		t.Fatalf("readHints() error = nil, want parse failure for hint version field")
	}
}

func fixturePath(t *testing.T, parts ...string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	all := append([]string{filepath.Dir(file), "..", "..", "fixtures"}, parts...)
	return filepath.Join(all...)
}

func writeAnalyzerConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kubelens.yaml")
	data := strings.Join([]string{
		"externalAnalyzers:",
		"  - command:",
		"      - env",
		"      - GO_WANT_HELPER_CLI_EXTERNAL_ANALYZER=1",
		"      - " + os.Args[0],
		"      - -test.run=TestHelperCLIExternalAnalyzerProcess",
		"      - --",
		"",
	}, "\n")
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return path
}

func TestHelperCLIExternalAnalyzerProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_CLI_EXTERNAL_ANALYZER") != "1" {
		return
	}

	var request analyzerprotocol.Request
	if err := json.NewDecoder(os.Stdin).Decode(&request); err != nil {
		_ = json.NewEncoder(os.Stdout).Encode(analyzerprotocol.Response{
			Error: &analyzerprotocol.Error{Message: err.Error()},
		})
		os.Exit(0)
	}

	switch request.Command {
	case analyzerprotocol.CommandDescribe:
		_ = json.NewEncoder(os.Stdout).Encode(analyzerprotocol.Response{
			Descriptor: &analyzerprotocol.Descriptor{
				Name:        "helper.cli",
				Description: "helper cli analyzer",
				HintSpecs: []analyzerprotocol.HintSpec{{
					Kind:        "helper.binding",
					Extension:   "helper.cli",
					Description: "helper cli hint",
				}},
			},
		})
	case analyzerprotocol.CommandRun:
		_ = json.NewEncoder(os.Stdout).Encode(analyzerprotocol.Response{
			Fragment: &analyzerprotocol.Fragment{
				Subjects: []kernel.Subject{{
					ID:    "helper.cli.subject",
					Kind:  "helper.subject",
					Title: "helper cli subject",
				}},
			},
		})
	default:
		_ = json.NewEncoder(os.Stdout).Encode(analyzerprotocol.Response{
			Error: &analyzerprotocol.Error{Message: "unsupported command"},
		})
	}
	os.Exit(0)
}
