package builtin

import (
	"context"
	"fmt"

	"kubelens/pkg/ext"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

type KubernetesObjectResolution struct{}

func (KubernetesObjectResolution) Name() string {
	return "builtin.k8s-resolution"
}

func (KubernetesObjectResolution) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        "builtin.k8s-resolution",
		Description: "Emits explicit supersession facts between competing Kubernetes object assertions.",
	}
}

func (KubernetesObjectResolution) Run(_ context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	grouped := map[string][]kernel.Subject{}
	for _, subject := range snapshot.Subjects {
		if subject.Kind != ext.SubjectKindKubernetesObject {
			continue
		}
		grouped[subject.ID] = append(grouped[subject.ID], subject)
	}

	fragment := kernel.Fragment{
		Supersessions: make([]kernel.Supersession, 0),
	}
	for subjectID, subjects := range grouped {
		declared := make([]kernel.Subject, 0)
		derived := make([]kernel.Subject, 0)
		for _, subject := range subjects {
			switch model.Presence(subject.Presence) {
			case model.PresenceDeclared:
				declared = append(declared, subject)
			case model.PresenceDerived:
				derived = append(derived, subject)
			}
		}
		if len(declared) == 0 || len(derived) == 0 {
			continue
		}
		kernel.StableSortSubjects(declared)
		for _, winner := range declared {
			for _, loser := range derived {
				fragment.Supersessions = append(fragment.Supersessions, kernel.Supersession{
					SubjectID:         subjectID,
					WinnerAssertionID: kernel.SubjectAssertionID(winner),
					LoserAssertionID:  kernel.SubjectAssertionID(loser),
					ReasonCode:        "declared-supersedes-derived",
					Title:             fmt.Sprintf("declared assertion for %s supersedes derived assertion", subjectID),
					Provenance: kernel.Provenance{
						Analyzer: "builtin.k8s-resolution",
					},
				})
			}
		}
	}

	kernel.StableSortSupersessions(fragment.Supersessions)
	return fragment, nil
}
