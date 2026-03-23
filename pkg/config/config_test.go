package config

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"kubelens/pkg/analyzerprotocol"
	"kubelens/pkg/kernel"
)

func TestRegistryFromConfigWithoutBuiltins(t *testing.T) {
	t.Parallel()

	includeBuiltins := false
	registry, err := RegistryFromConfig(context.Background(), AnalyzerConfig{
		IncludeBuiltins: &includeBuiltins,
		ExternalAnalyzers: []ExternalAnalyzerConfig{{
			Command: helperAnalyzerCommand(),
		}},
	}, t.TempDir())
	if err != nil {
		t.Fatalf("RegistryFromConfig() error = %v", err)
	}

	if got := len(registry.Analyzers()); got != 1 {
		t.Fatalf("len(Analyzers()) = %d, want 1", got)
	}
	specs := registry.HintSpecs()
	if len(specs) != 1 || specs[0].Kind != "helper.binding" {
		t.Fatalf("unexpected hint specs %#v", specs)
	}
}

func TestResolveAnalyzerCommandRelative(t *testing.T) {
	t.Parallel()

	resolved, err := resolveAnalyzerCommand("/repo", []string{"./bin/helper", "--flag"})
	if err != nil {
		t.Fatalf("resolveAnalyzerCommand() error = %v", err)
	}
	if got, want := resolved[0], filepath.Clean("/repo/bin/helper"); got != want {
		t.Fatalf("resolved[0] = %q, want %q", got, want)
	}
}

func TestRegistryFromPathRejectsSchemaVersion(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "kubelens.yaml")
	data := "schemaVersion: old\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	_, err := RegistryFromPath(context.Background(), path)
	if err == nil {
		t.Fatalf("RegistryFromPath() error = nil, want parse failure for schemaVersion")
	}
}

func helperAnalyzerCommand() []string {
	return []string{"env", "GO_WANT_HELPER_CONFIG_ANALYZER=1", os.Args[0], "-test.run=TestHelperConfigAnalyzerProcess", "--"}
}

func TestHelperConfigAnalyzerProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_CONFIG_ANALYZER") != "1" {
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
				Name:        "helper.config",
				Description: "helper config analyzer",
				HintSpecs: []analyzerprotocol.HintSpec{{
					Kind:        "helper.binding",
					Extension:   "helper.config",
					Description: "helper test hint",
				}},
			},
		})
	case analyzerprotocol.CommandRun:
		_ = json.NewEncoder(os.Stdout).Encode(analyzerprotocol.Response{
			Fragment: &analyzerprotocol.Fragment{
				Subjects: []kernel.Subject{{
					ID:   "helper.config.subject",
					Kind: "helper.subject",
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
