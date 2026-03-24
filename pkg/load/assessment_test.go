package load

import (
	"testing"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
	"kubelens/pkg/plan"
)

func TestBuildAssessmentsPropagatesRuntimeState(t *testing.T) {
	t.Parallel()

	secret := assessmentObject("", "v1", "Secret", "demo", "app-secret")
	secret.Origin.RuntimeDependent = true
	deployment := assessmentObject("apps", "v1", "Deployment", "demo", "app")

	world := worldForAssessments(secret, deployment)
	world.Relations = append(world.Relations, ext.MustRelation(graph.Edge{
		From:       secret.Key(),
		To:         deployment.Key(),
		Kind:       graph.References,
		ReasonCode: "object-reference",
		Certainty:  model.Certain,
	}))

	assessments := BuildAssessments(world, plan.Plan{}, nil, nil)
	byObject := assessmentsBySubjectID(assessments)

	secretAssessment := byObject[secret.Key()]
	if !hasTag(secretAssessment.LocalTags, model.TagRuntimeState) {
		t.Fatalf("expected local runtime-state tag on secret, got %#v", secretAssessment)
	}

	deploymentAssessment := byObject[deployment.Key()]
	if !hasTag(deploymentAssessment.EffectiveTags, model.TagRuntimeState) {
		t.Fatalf("expected propagated runtime-state tag on deployment, got %#v", deploymentAssessment)
	}
	if deploymentAssessment.Certainty != model.RuntimeDependent {
		t.Fatalf("deployment certainty = %s, want %s", deploymentAssessment.Certainty, model.RuntimeDependent)
	}
	if len(deploymentAssessment.Propagations) == 0 {
		t.Fatalf("expected propagation records on deployment assessment")
	}
}

func TestBuildAssessmentsMarksUncertainDependenciesAmbiguous(t *testing.T) {
	t.Parallel()

	generated := assessmentObject("", "v1", "Secret", "demo", "generated-secret")
	generated.Origin.RuntimeDependent = true
	deployment := assessmentObject("apps", "v1", "Deployment", "demo", "app")

	world := worldForAssessments(generated, deployment)
	world.Relations = append(world.Relations, ext.MustRelation(graph.Edge{
		From:            generated.Key(),
		To:              deployment.Key(),
		Kind:            graph.UncertainDependency,
		ReasonCode:      "generated-name-ambiguity",
		SourceFieldPath: "spec.template.spec.volumes.secret.secretName",
		Certainty:       model.Unknown,
	}))

	assessments := BuildAssessments(world, plan.Plan{}, []diag.Diagnostic{{
		Code:       diag.CodeGeneratedNameAmbiguity,
		Severity:   diag.Warning,
		Message:    "ambiguous generated secret reference",
		SubjectIDs: []string{deployment.Key(), generated.Key()},
	}}, nil)
	byObject := assessmentsBySubjectID(assessments)

	deploymentAssessment := byObject[deployment.Key()]
	if !hasTag(deploymentAssessment.EffectiveTags, model.TagAmbiguousReference) {
		t.Fatalf("expected ambiguous-reference tag on deployment, got %#v", deploymentAssessment)
	}
	if hasTag(deploymentAssessment.EffectiveTags, model.TagRuntimeState) {
		t.Fatalf("did not expect runtime-state to propagate across uncertain edge, got %#v", deploymentAssessment)
	}
	if deploymentAssessment.Certainty != model.Unknown {
		t.Fatalf("deployment certainty = %s, want %s", deploymentAssessment.Certainty, model.Unknown)
	}
}

func TestBuildAssessmentsPropagatesUnsatisfiedPrerequisites(t *testing.T) {
	t.Parallel()

	secret := assessmentObject("", "v1", "Secret", "demo", "app-secret")
	deployment := assessmentObject("apps", "v1", "Deployment", "demo", "app")

	world := worldForAssessments(secret, deployment)
	world.Relations = append(world.Relations, ext.MustRelation(graph.Edge{
		From:       secret.Key(),
		To:         deployment.Key(),
		Kind:       graph.References,
		ReasonCode: "object-reference",
		Certainty:  model.Certain,
	}))

	assessments := BuildAssessments(world, plan.Plan{}, []diag.Diagnostic{{
		Code:       diag.CodeMissingNamespace,
		Severity:   diag.Warning,
		Message:    "Secret demo/app-secret has no namespace manifest",
		SubjectIDs: []string{secret.Key()},
	}}, nil)
	byObject := assessmentsBySubjectID(assessments)

	secretAssessment := byObject[secret.Key()]
	if !hasTag(secretAssessment.LocalTags, model.TagMissingNamespace) || !hasTag(secretAssessment.LocalTags, model.TagUnsatisfiedPrerequisite) {
		t.Fatalf("expected missing namespace and unsatisfied prerequisite tags on secret, got %#v", secretAssessment)
	}

	deploymentAssessment := byObject[deployment.Key()]
	if !hasTag(deploymentAssessment.EffectiveTags, model.TagUnsatisfiedPrerequisite) {
		t.Fatalf("expected unsatisfied prerequisite to propagate, got %#v", deploymentAssessment)
	}
}

func TestBuildAssessmentsTreatsMissingReferenceKeyAsUnsatisfiedPrerequisite(t *testing.T) {
	t.Parallel()

	secret := assessmentObject("", "v1", "Secret", "demo", "app-secret")
	deployment := assessmentObject("apps", "v1", "Deployment", "demo", "app")

	world := worldForAssessments(secret, deployment)
	world.Relations = append(world.Relations, ext.MustRelation(graph.Edge{
		From:       secret.Key(),
		To:         deployment.Key(),
		Kind:       graph.References,
		ReasonCode: "object-reference",
		Certainty:  model.Certain,
	}))

	assessments := BuildAssessments(world, plan.Plan{}, []diag.Diagnostic{{
		Code:       diag.CodeMissingReferenceKey,
		Severity:   diag.Warning,
		Message:    "Deployment demo/app references Secret demo/app-secret but required key token is not present",
		SubjectIDs: []string{secret.Key(), deployment.Key()},
		Details: map[string]string{
			"consumer": deployment.Key(),
		},
	}}, nil)
	byObject := assessmentsBySubjectID(assessments)

	if !hasTag(byObject[deployment.Key()].LocalTags, model.TagUnresolvedReference) {
		t.Fatalf("expected unresolved-reference tag on deployment, got %#v", byObject[deployment.Key()])
	}
	if !hasTag(byObject[deployment.Key()].LocalTags, model.TagUnsatisfiedPrerequisite) {
		t.Fatalf("expected unsatisfied prerequisite tag on deployment, got %#v", byObject[deployment.Key()])
	}
	if hasTag(byObject[secret.Key()].LocalTags, model.TagUnresolvedReference) {
		t.Fatalf("did not expect unresolved-reference tag on referenced secret, got %#v", byObject[secret.Key()])
	}
}

func TestBuildAssessmentsIgnoresSeedForInactiveAssertion(t *testing.T) {
	t.Parallel()

	secret := assessmentObject("", "v1", "Secret", "demo", "app-secret")
	world := worldForAssessments(secret)
	activeAssertionID := kernel.SubjectAssertionID(world.Subjects[0])

	assessments := BuildAssessments(world, plan.Plan{}, nil, []model.AssessmentSeed{{
		SubjectID:   secret.Key(),
		AssertionID: "inactive-assertion",
		Tags:        []model.RiskTag{model.TagRuntimeState},
	}})
	bySubject := assessmentsBySubjectID(assessments)

	if hasTag(bySubject[secret.Key()].EffectiveTags, model.TagRuntimeState) {
		t.Fatalf("did not expect runtime-state from inactive assertion seed")
	}

	assessments = BuildAssessments(world, plan.Plan{}, nil, []model.AssessmentSeed{{
		SubjectID:   secret.Key(),
		AssertionID: activeAssertionID,
		Tags:        []model.RiskTag{model.TagRuntimeState},
	}})
	bySubject = assessmentsBySubjectID(assessments)

	if !hasTag(bySubject[secret.Key()].EffectiveTags, model.TagRuntimeState) {
		t.Fatalf("expected runtime-state from active assertion seed")
	}
}

func assessmentsBySubjectID(items []model.Assessment) map[string]model.Assessment {
	byObject := make(map[string]model.Assessment, len(items))
	for _, item := range items {
		byObject[item.SubjectID] = item
	}
	return byObject
}

func worldForAssessments(objects ...model.Object) kernel.World {
	subjects := make([]kernel.Subject, 0, len(objects))
	for _, obj := range objects {
		subjects = append(subjects, ext.MustObjectSubject(obj))
	}
	kernel.StableSortSubjects(subjects)
	return kernel.World{Subjects: subjects}
}

func hasTag(tags []model.RiskTag, target model.RiskTag) bool {
	for _, tag := range tags {
		if tag == target {
			return true
		}
	}
	return false
}

func assessmentObject(group, version, kind, namespace, name string) model.Object {
	return model.Object{
		ID: model.ObjectID{
			Group:     group,
			Version:   version,
			Kind:      kind,
			Namespace: namespace,
			Name:      name,
		},
		Origin: model.Origin{
			Renderer:  "test",
			RootPath:  "/tmp",
			PhaseHint: 1,
		},
		Raw: map[string]any{
			"apiVersion": version,
			"kind":       kind,
			"metadata": map[string]any{
				"name": name,
			},
		},
	}
}
