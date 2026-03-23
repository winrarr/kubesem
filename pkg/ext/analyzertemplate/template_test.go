package analyzertemplate

import (
	"context"
	"reflect"
	"testing"

	"kubelens/pkg/ext"
	"kubelens/pkg/kernel"
)

func TestAnalyzerTemplateIsDeterministic(t *testing.T) {
	t.Parallel()

	analyzer := New("example.analyzer")
	snapshot := kernel.Snapshot{
		Stage:     kernel.SnapshotStageBuildRaw,
		InputPath: "/repo",
		RepoRoot:  "/repo",
		Subjects: []kernel.Subject{{
			ID:   "example.subject",
			Kind: "example.subject",
		}},
	}

	first, err := analyzer.Run(context.Background(), snapshot, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	second, err := analyzer.Run(context.Background(), snapshot, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("Run() should be deterministic for the same snapshot")
	}
}

func TestAnalyzerTemplateHandlesAllStages(t *testing.T) {
	t.Parallel()

	analyzer := New("example.analyzer")
	stages := []kernel.SnapshotStage{
		kernel.SnapshotStageBuildRaw,
		kernel.SnapshotStageBuildResolved,
		kernel.SnapshotStageObserveRaw,
		kernel.SnapshotStageObserveResolved,
	}

	for _, stage := range stages {
		stage := stage
		t.Run(string(stage), func(t *testing.T) {
			t.Parallel()

			_, err := analyzer.Run(context.Background(), kernel.Snapshot{
				Stage:     stage,
				InputPath: "/repo",
				RepoRoot:  "/repo",
			}, ext.AnalyzeOptions{})
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
		})
	}
}
