package builtin

import (
	"context"
	"fmt"

	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

type ESOExtension struct{}

func (ESOExtension) Name() string {
	return "builtin.eso"
}

func (ESOExtension) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        "builtin.eso",
		Description: "Adds ExternalSecret-derived Secret modeling and runtime-state assessments.",
	}
}

func (ESOExtension) Run(_ context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	objects := ext.ObjectsFromSubjects(snapshot.Subjects)
	objectsByKey := make(map[string]model.Object, len(objects))
	declaredByKey := make(map[string]bool, len(snapshot.Subjects))
	for _, obj := range objects {
		objectsByKey[obj.Key()] = obj
	}
	for _, subject := range snapshot.Subjects {
		if subject.Kind != ext.SubjectKindKubernetesObject {
			continue
		}
		if model.Presence(subject.Presence) == model.PresenceDeclared {
			declaredByKey[subject.ID] = true
		}
	}

	result := kernel.Fragment{
		Subjects:        make([]kernel.Subject, 0),
		Relations:       make([]kernel.Relation, 0),
		PlanConstraints: make([]kernel.PlanConstraint, 0),
		AssessmentSeeds: make([]model.AssessmentSeed, 0),
	}

	for _, obj := range objects {
		if !model.IsExternalSecret(obj.ID) {
			continue
		}

		target, creates := externalSecretTarget(obj)
		if !creates {
			continue
		}
		if declaredByKey[target.Key()] {
			continue
		}

		metadata := map[string]any{
			"name":      target.Name,
			"namespace": target.Namespace,
		}
		raw := map[string]any{
			"apiVersion": "v1",
			"kind":       "Secret",
			"metadata":   metadata,
		}
		if secretType := externalSecretTemplateType(obj.Raw); secretType != "" {
			raw["type"] = secretType
		}

		derived := model.Object{
			Presence: model.PresenceDerived,
			ID:       target,
			Source:   obj.Source,
			Origin: model.Origin{
				Renderer:        "eso",
				RootPath:        obj.Origin.RootPath,
				PhaseHint:       obj.Origin.PhaseHint,
				SourceObjectKey: obj.Key(),
				Metadata: map[string]string{
					"controller": "external-secrets",
				},
			},
			Raw: raw,
		}

		derivedSubject := ext.MustObjectSubject(derived)
		derived.AssertionID = derivedSubject.AssertionID
		derivedAssertionKey := ext.ObjectAssertionKey(derived)
		if _, exists := objectsByKey[target.Key()]; !exists {
			result.Subjects = append(result.Subjects, derivedSubject)
			result.PlanConstraints = append(result.PlanConstraints, ext.PlanConstraintsFromObject(derived)...)
			result.Relations = append(result.Relations, kernel.Relation{
				From: kernel.SubjectRef{
					ID:          obj.Key(),
					AssertionID: obj.AssertionID,
				},
				To: kernel.SubjectRef{
					ID:          derived.Key(),
					AssertionID: derived.AssertionID,
				},
				Kind:  string(graph.ApplyBefore),
				Title: fmt.Sprintf("%s should exist before ESO can materialize %s", obj.ID.ShortRef(), derived.ID.ShortRef()),
				Body: map[string]any{
					"reasonCode":     "external-secret-target",
					"explanation":    fmt.Sprintf("%s should exist before ESO can materialize %s", obj.ID.ShortRef(), derived.ID.ShortRef()),
					"certainty":      string(model.Certain),
					"contributor":    "eso",
					"planDependency": true,
				},
				Provenance: kernel.Provenance{
					Analyzer: "eso",
					Parents:  []string{derivedAssertionKey},
				},
			})
		}
		result.AssessmentSeeds = append(result.AssessmentSeeds, model.AssessmentSeed{
			SubjectID:        derived.Key(),
			AssertionID:      derived.AssertionID,
			AssertionParents: []string{derivedAssertionKey},
			Tags:             []model.RiskTag{model.TagRuntimeState},
			Evidence: []model.Evidence{{
				Kind:          model.EvidenceExtension,
				Tag:           model.TagRuntimeState,
				FromSubjectID: obj.Key(),
				Summary:       fmt.Sprintf("ESO may create %s at runtime from %s", derived.ID.ShortRef(), obj.ID.ShortRef()),
				Details: map[string]string{
					"extension": "eso",
				},
			}},
		})
	}

	kernel.StableSortSubjects(result.Subjects)
	kernel.StableSortRelations(result.Relations)
	kernel.StableSortPlanConstraints(result.PlanConstraints)
	return result, nil
}

func externalSecretTarget(obj model.Object) (model.ObjectID, bool) {
	if !model.IsExternalSecret(obj.ID) || obj.ID.Namespace == "" {
		return model.ObjectID{}, false
	}

	spec, _ := obj.Raw["spec"].(map[string]any)
	targetRaw, _ := spec["target"].(map[string]any)
	targetName, _ := targetRaw["name"].(string)
	if targetName == "" {
		targetName = obj.ID.Name
	}

	creationPolicy, _ := targetRaw["creationPolicy"].(string)
	switch creationPolicy {
	case "", "Owner", "Orphan":
		return model.ObjectID{
			Version:   "v1",
			Kind:      "Secret",
			Namespace: obj.ID.Namespace,
			Name:      targetName,
		}, true
	default:
		return model.ObjectID{}, false
	}
}

func externalSecretTemplateType(raw map[string]any) string {
	spec, _ := raw["spec"].(map[string]any)
	targetRaw, _ := spec["target"].(map[string]any)
	templateRaw, _ := targetRaw["template"].(map[string]any)
	secretType, _ := templateRaw["type"].(string)
	return secretType
}
