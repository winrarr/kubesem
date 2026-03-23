package analyzertemplate

import (
	"context"

	"kubelens/pkg/ext"
	"kubelens/pkg/kernel"
)

// Analyzer is a copyable skeleton for new analyzers.
//
// It is not registered by default and is not used by the CLI directly.
// Copy this package or its shape when starting a new analyzer.
type Analyzer struct {
	name string
}

func New(name string) Analyzer {
	if name == "" {
		name = "example.analyzer"
	}
	return Analyzer{name: name}
}

func (a Analyzer) Name() string {
	return a.name
}

func (a Analyzer) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        a.Name(),
		Description: "Analyzer template. Replace this with real semantics.",
		HintSpecs: []ext.HintSpec{{
			Kind:        "example.hint",
			Extension:   a.Name(),
			Description: "Example hint. Replace or delete this.",
			PayloadFields: []ext.HintField{
				{Name: "value", Type: "string", Required: false, Description: "Example payload field."},
			},
		}},
	}
}

func (a Analyzer) Run(_ context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	switch snapshot.Stage {
	case kernel.SnapshotStageBuildRaw:
		return a.buildRaw(snapshot), nil
	case kernel.SnapshotStageBuildResolved:
		return a.buildResolved(snapshot), nil
	case kernel.SnapshotStageObserveRaw:
		return a.observeRaw(snapshot), nil
	case kernel.SnapshotStageObserveResolved:
		return a.observeResolved(snapshot), nil
	default:
		return kernel.Fragment{}, nil
	}
}

func (a Analyzer) buildRaw(snapshot kernel.Snapshot) kernel.Fragment {
	_ = snapshot
	return kernel.Fragment{}
}

func (a Analyzer) buildResolved(snapshot kernel.Snapshot) kernel.Fragment {
	_ = snapshot
	return kernel.Fragment{}
}

func (a Analyzer) observeRaw(snapshot kernel.Snapshot) kernel.Fragment {
	_ = snapshot
	return kernel.Fragment{}
}

func (a Analyzer) observeResolved(snapshot kernel.Snapshot) kernel.Fragment {
	_ = snapshot
	return kernel.Fragment{}
}
