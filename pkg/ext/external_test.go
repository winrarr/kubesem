package ext

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"kubelens/pkg/analyzerprotocol"
	"kubelens/pkg/kernel"
)

func TestCommandAnalyzerDescribeAndRun(t *testing.T) {
	t.Parallel()

	command := []string{"env", "GO_WANT_HELPER_EXTERNAL_ANALYZER=1", "GO_HELPER_MODE=ok", os.Args[0], "-test.run=TestHelperExternalAnalyzerProcess", "--"}
	analyzer, err := NewCommandAnalyzer(context.Background(), command...)
	if err != nil {
		t.Fatalf("NewCommandAnalyzer() error = %v", err)
	}

	if got, want := analyzer.Name(), "helper.external"; got != want {
		t.Fatalf("Name() = %q, want %q", got, want)
	}
	if len(analyzer.Describe().HintSpecs) != 1 {
		t.Fatalf("HintSpecs len = %d, want 1", len(analyzer.Describe().HintSpecs))
	}

	fragment, err := analyzer.Run(context.Background(), kernel.Snapshot{
		Stage:     kernel.SnapshotStageBuildResolved,
		InputPath: "/repo",
		RepoRoot:  "/repo",
	}, AnalyzeOptions{
		HelmValuesFiles: []string{"values.yaml"},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(fragment.Subjects) != 1 {
		t.Fatalf("Subjects len = %d, want 1", len(fragment.Subjects))
	}
	if got, want := fragment.Subjects[0].ID, "helper.subject"; got != want {
		t.Fatalf("Subjects[0].ID = %q, want %q", got, want)
	}
	if len(fragment.HintUses) != 1 {
		t.Fatalf("HintUses len = %d, want 1", len(fragment.HintUses))
	}
	if len(fragment.PlanConstraints) != 1 {
		t.Fatalf("PlanConstraints len = %d, want 1", len(fragment.PlanConstraints))
	}
	if got, want := fragment.PlanConstraints[0].Kind, kernel.PlanConstraintExclude; got != want {
		t.Fatalf("PlanConstraints[0].Kind = %q, want %q", got, want)
	}
	if len(fragment.Supersessions) != 1 {
		t.Fatalf("Supersessions len = %d, want 1", len(fragment.Supersessions))
	}
	if len(fragment.Conditions) != 1 {
		t.Fatalf("Conditions len = %d, want 1", len(fragment.Conditions))
	}
	if len(fragment.GateConstraints) != 1 {
		t.Fatalf("GateConstraints len = %d, want 1", len(fragment.GateConstraints))
	}
}

func TestCommandAnalyzerReturnsProtocolError(t *testing.T) {
	t.Parallel()

	command := []string{"env", "GO_WANT_HELPER_EXTERNAL_ANALYZER=1", "GO_HELPER_MODE=error", os.Args[0], "-test.run=TestHelperExternalAnalyzerProcess", "--"}
	_, err := NewCommandAnalyzer(context.Background(), command...)
	if err == nil {
		t.Fatalf("NewCommandAnalyzer() error = nil, want protocol error")
	}
}

func TestCommandAnalyzerRejectsLegacyProtocolField(t *testing.T) {
	t.Parallel()

	command := []string{"env", "GO_WANT_HELPER_EXTERNAL_ANALYZER=1", "GO_HELPER_MODE=legacy", os.Args[0], "-test.run=TestHelperExternalAnalyzerProcess", "--"}
	_, err := NewCommandAnalyzer(context.Background(), command...)
	if err == nil {
		t.Fatalf("NewCommandAnalyzer() error = nil, want strict decode failure for legacy protocolVersion field")
	}
}

func TestHelperExternalAnalyzerProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_EXTERNAL_ANALYZER") != "1" {
		return
	}

	var request analyzerprotocol.Request
	if err := json.NewDecoder(os.Stdin).Decode(&request); err != nil {
		_ = json.NewEncoder(os.Stdout).Encode(analyzerprotocol.Response{
			Error: &analyzerprotocol.Error{Message: err.Error()},
		})
		os.Exit(0)
	}

	if os.Getenv("GO_HELPER_MODE") == "error" {
		_ = json.NewEncoder(os.Stdout).Encode(analyzerprotocol.Response{
			Error: &analyzerprotocol.Error{Message: "forced helper error"},
		})
		os.Exit(0)
	}
	if os.Getenv("GO_HELPER_MODE") == "legacy" {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
			"protocolVersion": "old",
			"descriptor": map[string]any{
				"name":        "helper.external",
				"description": "helper analyzer",
			},
		})
		os.Exit(0)
	}

	switch request.Command {
	case analyzerprotocol.CommandDescribe:
		_ = json.NewEncoder(os.Stdout).Encode(analyzerprotocol.Response{
			Descriptor: &analyzerprotocol.Descriptor{
				Name:        "helper.external",
				Description: "helper analyzer",
				HintSpecs: []analyzerprotocol.HintSpec{{
					Kind:        "helper.binding",
					Extension:   "helper.external",
					Description: "test hint",
				}},
			},
		})
	case analyzerprotocol.CommandRun:
		_ = json.NewEncoder(os.Stdout).Encode(analyzerprotocol.Response{
			Fragment: &analyzerprotocol.Fragment{
				Subjects: []kernel.Subject{{
					ID:    "helper.subject",
					Kind:  "helper.subject",
					Title: fmt.Sprintf("helper for %s (%s)", request.Run.Snapshot.InputPath, request.Run.Snapshot.Stage),
				}},
				Conditions: []kernel.ConditionClaim{{
					Subject: kernel.SubjectRef{ID: "helper.subject"},
					Name:    kernel.ConditionReady,
				}},
				Supersessions: []kernel.Supersession{{
					SubjectID:         "helper.subject",
					WinnerAssertionID: "winner",
					LoserAssertionID:  "loser",
				}},
				PlanConstraints: []kernel.PlanConstraint{{
					Kind:     kernel.PlanConstraintExclude,
					Subjects: []kernel.SubjectRef{{ID: "helper.subject"}},
				}},
				GateConstraints: []kernel.GateConstraint{{
					Subject: kernel.SubjectRef{ID: "helper.subject"},
					Requires: []kernel.ConditionRef{{
						Subject: kernel.SubjectRef{ID: "helper.subject"},
						Name:    kernel.ConditionReady,
					}},
				}},
				HintUses: []kernel.HintUse{{
					HintKey:  "helper-hint",
					Analyzer: "helper.external",
					Summary:  "helper used no-op hint",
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
